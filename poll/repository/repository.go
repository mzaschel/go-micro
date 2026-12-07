package repository

import (
	"context"
	"time"
	"errors"

	"github.com/mzaschel/go-micro/poll/model"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"github.com/google/uuid"
)

type Repository struct {
	collection *mongo.Collection
}

func NewRepository(collection *mongo.Collection) *Repository {
	return &Repository{collection: collection,}
}

var ErrPollNotFound = errors.New("poll not found")

func (r *Repository) Create(ctx context.Context, poll *model.Poll) error {
	now := time.Now()
	poll.CreatedAt, poll.UpdatedAt = now, now
	poll.PollUUID = uuid.NewString()
	poll.VoteKey = uuid.NewString()

	res, err := r.collection.InsertOne(ctx, poll)
	if err != nil {
		return err
	}
	poll.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *Repository) GetByKey(ctx context.Context, key string) (*model.Poll, error) {
	filter := bson.M{"$or": []bson.M{
		{"poll_uuid": key},
		{"vote_key": key},
	}}
	var poll model.Poll
	err := r.collection.FindOne(ctx, filter).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrPollNotFound
	}
	if err != nil {
		return nil, err
	}
	return &poll, nil
}

func (r *Repository) Update(ctx context.Context, pollUUID string, poll *model.Poll) error {
	update := bson.M{"$set": bson.M{
		"title": poll.Title,
		"question": poll.Question,
		"description": poll.Description,
		"options": poll.Options,
		"show_results_before_closed": poll.ShowResultsBeforeClosed,
		"allow_multiple": poll.AllowMultiple,
		"open_until": poll.OpenUntil,
		"updated_at": time.Now(),
	}}
	res, err := r.collection.UpdateOne(ctx, bson.M{"poll_uuid": pollUUID}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrPollNotFound
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, pollUUID string) error {
	res, err := r.collection.DeleteOne(ctx, bson.M{"poll_uuid": pollUUID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrPollNotFound
	}
	return nil
}
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/mzaschel/go-micro/poll/model"
)

// ErrPollNotFound is returned when no poll matches the given key.
var ErrPollNotFound = errors.New("poll not found")

type Repository struct {
	collection *mongo.Collection
}

func NewRepository(collection *mongo.Collection) *Repository {
	return &Repository{collection: collection}
}

// EnsureIndexes creates the unique indexes on poll_uuid and vote_key.
func (r *Repository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "poll_uuid", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "vote_key", Value: 1}}, Options: options.Index().SetUnique(true)},
	})
	return err
}

// Create stores a new poll. Identifiers and timestamps are always generated
// here, values supplied by the client are overwritten.
func (r *Repository) Create(ctx context.Context, poll *model.Poll) error {
	now := time.Now().UTC()
	poll.ID = bson.NilObjectID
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

// GetByKey finds a poll by its poll_uuid or its vote_key.
func (r *Repository) GetByKey(ctx context.Context, key string) (*model.Poll, error) {
	return r.findOne(ctx, bson.M{"$or": []bson.M{
		{"poll_uuid": key},
		{"vote_key": key},
	}})
}

// GetByVoteKey finds a poll by its vote_key only.
func (r *Repository) GetByVoteKey(ctx context.Context, voteKey string) (*model.Poll, error) {
	return r.findOne(ctx, bson.M{"vote_key": voteKey})
}

func (r *Repository) findOne(ctx context.Context, filter bson.M) (*model.Poll, error) {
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

// Update replaces the editable fields of the poll and returns the updated poll.
func (r *Repository) Update(ctx context.Context, pollUUID string, poll *model.Poll) (*model.Poll, error) {
	update := bson.M{"$set": bson.M{
		"title":                      poll.Title,
		"question":                   poll.Question,
		"description":                poll.Description,
		"options":                    poll.Options,
		"show_results_before_closed": poll.ShowResultsBeforeClosed,
		"allow_multiple":             poll.AllowMultiple,
		"open_until":                 poll.OpenUntil,
		"updated_at":                 time.Now().UTC(),
	}}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var updated model.Poll
	err := r.collection.FindOneAndUpdate(ctx, bson.M{"poll_uuid": pollUUID}, update, opts).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrPollNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// Delete removes the poll with the given poll_uuid.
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

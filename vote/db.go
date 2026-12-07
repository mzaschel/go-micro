package main

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var (
	ErrNotFound  = errors.New("vote not found")
	ErrInvalidID = errors.New("invalid id")
)

type VoteRepository struct {
	collection *mongo.Collection
}

func NewVoteRepository(db *mongo.Database, collectionName string) *VoteRepository {
	return &VoteRepository{
		collection: db.Collection(collectionName),
	}
}

// EnsureIndexes creates indexes for fast lookups by vote_uuid (unique) and vote_key.
func (r *VoteRepository) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "vote_uuid", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "vote_key", Value: 1}},
		},
	}

	if _, err := r.collection.Indexes().CreateMany(ctx, indexes); err != nil {
		return fmt.Errorf("creating vote indexes: %w", err)
	}
	return nil
}

func (r *VoteRepository) Create(ctx context.Context, vote VoteModel) (VoteModel, error) {
	res, err := r.collection.InsertOne(ctx, vote)
	if err != nil {
		return VoteModel{}, fmt.Errorf("inserting vote: %w", err)
	}

	if oid, ok := res.InsertedID.(bson.ObjectID); ok {
		vote.ID = oid
	}
	return vote, nil
}

func (r *VoteRepository) FindByUUID(ctx context.Context, voteUUID string) (VoteModel, error) {
	if voteUUID == "" {
		return VoteModel{}, ErrInvalidID
	}

	var vote VoteModel
	err := r.collection.FindOne(ctx, bson.M{"vote_uuid": voteUUID}).Decode(&vote)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return VoteModel{}, ErrNotFound
	}
	if err != nil {
		return VoteModel{}, fmt.Errorf("finding vote by uuid: %w", err)
	}
	return vote, nil
}

func (r *VoteRepository) FindByVoteKey(ctx context.Context, voteKey string) ([]VoteModel, error) {
	if voteKey == "" {
		return nil, ErrInvalidID
	}

	cursor, err := r.collection.Find(ctx, bson.M{"vote_key": voteKey})
	if err != nil {
		return nil, fmt.Errorf("finding votes by vote_key: %w", err)
	}
	defer cursor.Close(ctx)

	votes := []VoteModel{}
	if err := cursor.All(ctx, &votes); err != nil {
		return nil, fmt.Errorf("decoding votes: %w", err)
	}
	return votes, nil
}

func (r *VoteRepository) UpdateOptionsByUUID(ctx context.Context, voteUUID string, optionIDs []int) error {
	if voteUUID == "" {
		return ErrInvalidID
	}

	res, err := r.collection.UpdateOne(
		ctx,
		bson.M{"vote_uuid": voteUUID},
		bson.M{"$set": bson.M{"option_ids": optionIDs}},
	)
	if err != nil {
		return fmt.Errorf("updating vote options: %w", err)
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *VoteRepository) DeleteByUUID(ctx context.Context, voteUUID string) error {
	if voteUUID == "" {
		return ErrInvalidID
	}

	res, err := r.collection.DeleteOne(ctx, bson.M{"vote_uuid": voteUUID})
	if err != nil {
		return fmt.Errorf("deleting vote: %w", err)
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

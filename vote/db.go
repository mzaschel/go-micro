package main

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Standardisierte Fehler, damit die Business-Logik nicht vom Mongo-Treiber abhängt
var (
	ErrNotFound  = errors.New("entry not found")
	ErrInvalidID = errors.New("id invalid")
)

// Repository ist ein generischer Wrapper für eine beliebige MongoDB-Collection
type Repository[T any] struct {
	collection *mongo.Collection
}

// NewRepository erstellt ein neues generisches Repository für eine Collection
func NewRepository[T any](db *mongo.Database, collectionName string) *Repository[T] {
	return &Repository[T]{
		collection: db.Collection(collectionName),
	}
}

// Create fügt ein neues Dokument ein und gibt die generierte Hex-ID zurück
func (r *Repository[T]) Create(ctx context.Context, item T) (T, error) {
	var zero T
	res, err := r.collection.InsertOne(ctx, item)
	if err != nil {
		return zero, fmt.Errorf("fehler beim einfügen: %w", err)
	}
	var created T
	err = r.collection.FindOne(ctx, bson.M{"_id": res.InsertedID}).Decode(&created)
	if err != nil {
		return zero, fmt.Errorf("error creating the dataset: %w", err)
	}
	return created, nil
}

// FindByID sucht ein einzelnes Dokument anhand seiner Hex-ID
func (r *Repository[T]) FindByID(ctx context.Context, id string) (*T, error) {
	objID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, ErrInvalidID
	}

	var result T
	err = r.collection.FindOne(ctx, bson.M{"_id": objID}).Decode(&result)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fehler beim lesen: %w", err)
	}

	return &result, nil
}

// FindAll gibt alle Dokumente zurück, die auf den Filter passen (bson.M{} für alle)
func (r *Repository[T]) FindAll(ctx context.Context, filter bson.M, opts ...*options.FindOptions) ([]T, error) {
	if filter == nil {
		filter = bson.M{}
	}

	cursor, err := r.collection.Find(ctx, filter, opts...)
	if err != nil {
		return nil, fmt.Errorf("fehler bei der suche: %w", err)
	}
	defer cursor.Close(ctx)

	var results []T
	if err := cursor.All(ctx, &results); err != nil {
		return nil, fmt.Errorf("fehler beim dekodieren: %w", err)
	}

	// Leeres Slice statt nil zurückgeben (sauberer für JSON-APIs)
	if results == nil {
		results = []T{}
	}

	return results, nil
}

// Update aktualisiert Felder eines Dokuments anhand seiner Hex-ID
func (r *Repository[T]) Update(ctx context.Context, id string, updateData any) error {
	objID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return ErrInvalidID
	}

	res, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objID},
		bson.M{"$set": updateData},
	)
	if err != nil {
		return fmt.Errorf("fehler beim aktualisieren: %w", err)
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}

	return nil
}

// Delete löscht ein Dokument anhand seiner Hex-ID
func (r *Repository[T]) Delete(ctx context.Context, voteUuid string) error {
	if voteUuid == "" {
		return ErrInvalidID
	}

	res, err := r.collection.DeleteOne(ctx, bson.M{"vote_uuid": voteUuid})
	if err != nil {
		return fmt.Errorf("fehler beim löschen: %w", err)
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}

	return nil
}

// Collection gibt bei Bedarf die rohe MongoDB-Collection für komplexe Aggregationen zurück
func (r *Repository[T]) Collection() *mongo.Collection {
	return r.collection
}

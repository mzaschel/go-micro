package main

import (
	"context"
	"errors"
	"log"
	"os"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	mongoUrl := os.Getenv("MONGO_URL")
	internalSecret := os.Getenv("INTERNAL_SECRET")
	internalSecretHeader := os.Getenv("INTERNAL_SECRET_HEADER")
	internalUrl := os.Getenv("INTERNAL_URL")
	port := os.Getenv("PORT")

	if mongoUrl == "" || internalSecret == "" || internalSecretHeader == "" || internalUrl == "" || port == "" {
		log.Fatal(errors.New("environment variables missing"))
	}

	ctx := context.Background()
	dbClient, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoUrl))
	if err != nil {
		log.Fatal(err)
	}
	database := dbClient.Database("votes")
	voteRepo := NewRepository[VoteModel](database, "votes")
	pollClient := PollClient{internalSecret: internalSecret, internalSecretHeader: internalSecretHeader, internalUrl: internalUrl}
	logic := Logic{repo: *voteRepo, pollClient: pollClient}
	server := VoteServer{logic: logic, internalSecret: internalSecret, internalSecretHeader: internalSecretHeader, port: port}

	server.initialize()

}

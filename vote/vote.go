package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func main() {
	mongoURL := os.Getenv("MONGO_URL")
	internalSecret := os.Getenv("INTERNAL_SECRET")
	internalSecretHeader := os.Getenv("INTERNAL_SECRET_HEADER")
	internalURL := os.Getenv("INTERNAL_URL")
	port := os.Getenv("PORT")
	allowedCORSOrigins := os.Getenv("ALLOWED_CORS_ORIGINS")

	if mongoURL == "" || internalSecret == "" || internalSecretHeader == "" || internalURL == "" || port == "" {
		log.Fatal("required environment variables missing (MONGO_URL, INTERNAL_SECRET, INTERNAL_SECRET_HEADER, INTERNAL_URL, PORT)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbClient, err := mongo.Connect(options.Client().ApplyURI(mongoURL))
	if err != nil {
		log.Fatalf("connecting to mongodb: %v", err)
	}
	defer func() {
		disconnectCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := dbClient.Disconnect(disconnectCtx); err != nil {
			log.Printf("disconnecting mongodb: %v", err)
		}
	}()

	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := dbClient.Ping(initCtx, nil); err != nil {
		log.Fatalf("pinging mongodb: %v", err)
	}

	database := dbClient.Database("votes")
	voteRepo := NewVoteRepository(database, "votes")
	if err := voteRepo.EnsureIndexes(initCtx); err != nil {
		log.Fatalf("ensuring mongodb indexes: %v", err)
	}

	pollClient := NewPollClient(internalURL, internalSecretHeader, internalSecret)
	logic := NewLogic(voteRepo, pollClient)
	server := NewVoteServer(logic, internalSecret, internalSecretHeader, port, allowedCORSOrigins)

	if err := server.Run(ctx); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

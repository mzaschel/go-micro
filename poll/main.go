package main

import (
	"context"
	"log"
	"os"
	"net/http"

	"github.com/mzaschel/go-micro/poll/client"
	"github.com/mzaschel/go-micro/poll/db"
	"github.com/mzaschel/go-micro/poll/handler"
	"github.com/mzaschel/go-micro/poll/repository"
)

func main() {
	uri := os.Getenv("MONGO_URI")
	internalSecret := os.Getenv("INTERNAL_SECRET")
	internalSecretHeader := os.Getenv("INTERNAL_SECRET_HEADER")
	internalURL := os.Getenv("INTERNAL_URL")
	port := os.Getenv("PORT")

	if uri == "" || internalSecret == "" || internalSecretHeader == "" || internalURL == "" || port == "" {
		log.Fatal("required environment variables missing (MONGO_URI, INTERNAL_SECRET, INTERNAL_SECRET_HEADER, INTERNAL_URL, PORT)")
	}

	mongoClient, err := db.Connect(uri)
	if err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer mongoClient.Disconnect(context.Background())
	log.Println("Connected to MongoDB")

	collection := mongoClient.Database("PollDB").Collection("polls")
	repo := repository.NewRepository(collection)
	voteClient := client.NewVoteClient(internalURL, internalSecret, internalSecretHeader)
	handler := handler.NewHandler(repo, voteClient, internalSecret, internalSecretHeader)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /polls", handler.CreatePoll)
	mux.HandleFunc("GET /polls/{vote_key}", handler.GetPoll)
	mux.HandleFunc("GET /polls/{poll_uuid}", handler.GetPoll)
	mux.HandleFunc("PUT /polls/{poll_uuid}", handler.UpdatePoll)
	mux.HandleFunc("DELETE /polls/{poll_uuid}", handler.DeletePoll)
	mux.HandleFunc("GET /internal/polls/{vote_key}", handler.InternalGetPoll)

	http.ListenAndServe(":" + port, mux)
}

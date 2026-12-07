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

	mongoClient, err := db.Connect(uri)
	if err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer mongoClient.Disconnect(context.Background())
	log.Println("Connected to MongoDB")

	collection := mongoClient.Database("PollDB").Collection("polls")
	repo := repository.NewRepository(collection)
	voteClient := client.NewVoteClient(os.Getenv("VOTE_SERVICE_URL"))
	handler := handler.NewHandler(repo, voteClient)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /polls", handler.CreatePoll)
	mux.HandleFunc("GET /polls/{vote_key}", handler.GetPoll)
	mux.HandleFunc("GET /polls/{poll_uuid}", handler.GetPoll)
	mux.HandleFunc("PUT /polls/{poll_uuid}", handler.UpdatePoll)
	mux.HandleFunc("DELETE /polls/{poll_uuid}", handler.DeletePoll)
	mux.HandleFunc("GET /internal/polls", handler.InternalGetPoll)

	http.ListenAndServe(os.Getenv("PORT"), mux)
}

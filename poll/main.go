package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mzaschel/go-micro/poll/client"
	"github.com/mzaschel/go-micro/poll/db"
	"github.com/mzaschel/go-micro/poll/handler"
	"github.com/mzaschel/go-micro/poll/repository"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	uri := os.Getenv("MONGO_URI")
	internalSecret := os.Getenv("INTERNAL_SECRET")
	internalSecretHeader := os.Getenv("INTERNAL_SECRET_HEADER")
	internalURL := os.Getenv("INTERNAL_URL") // base URL of the vote service
	port := os.Getenv("PORT")
	allowedCORSOrigins := os.Getenv("ALLOWED_CORS_ORIGINS")

	if uri == "" || internalSecret == "" || internalSecretHeader == "" || internalURL == "" || port == "" {
		return errors.New("required environment variables missing (MONGO_URI, INTERNAL_SECRET, INTERNAL_SECRET_HEADER, INTERNAL_URL, PORT)")
	}

	mongoClient, err := db.Connect(uri)
	if err != nil {
		return fmt.Errorf("connecting to MongoDB: %w", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := mongoClient.Disconnect(ctx); err != nil {
			log.Printf("disconnecting from MongoDB: %v", err)
		}
	}()
	log.Println("Connected to MongoDB")

	repo := repository.NewRepository(mongoClient.Database("PollDB").Collection("polls"))

	indexCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = repo.EnsureIndexes(indexCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("creating indexes: %w", err)
	}

	voteClient := client.NewVoteClient(internalURL, internalSecret, internalSecretHeader)
	h := handler.NewHandler(repo, voteClient, internalSecret, internalSecretHeader)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler.WithCORS(h.Routes(), allowedCORSOrigins),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("Poll service listening on :%s", port)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		log.Println("Shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

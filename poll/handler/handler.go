package handler

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mzaschel/go-micro/poll/model"
	"github.com/mzaschel/go-micro/poll/repository"
)

// maxBodyBytes limits the size of request bodies.
const maxBodyBytes = 1 << 20 // 1 MiB

// PollStore is the persistence the handler needs.
type PollStore interface {
	Create(ctx context.Context, poll *model.Poll) error
	GetByKey(ctx context.Context, key string) (*model.Poll, error)
	GetByVoteKey(ctx context.Context, voteKey string) (*model.Poll, error)
	Update(ctx context.Context, pollUUID string, poll *model.Poll) (*model.Poll, error)
	Delete(ctx context.Context, pollUUID string) error
}

// VoteFetcher loads the ballots of a poll from the vote service.
type VoteFetcher interface {
	GetVotes(ctx context.Context, voteKey string) ([][]int, error)
}

type Handler struct {
	store                PollStore
	votes                VoteFetcher
	internalSecret       string
	internalSecretHeader string
	now                  func() time.Time
}

func NewHandler(store PollStore, votes VoteFetcher, internalSecret, internalSecretHeader string) *Handler {
	return &Handler{
		store:                store,
		votes:                votes,
		internalSecret:       internalSecret,
		internalSecretHeader: internalSecretHeader,
		now:                  time.Now,
	}
}

// Routes returns the HTTP routes of the poll service.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /polls", h.CreatePoll)
	// {key} is either the poll_uuid (owner access) or the vote_key (public access).
	mux.HandleFunc("GET /polls/{key}", h.GetPoll)
	mux.HandleFunc("PUT /polls/{poll_uuid}", h.UpdatePoll)
	mux.HandleFunc("DELETE /polls/{poll_uuid}", h.DeletePoll)
	mux.HandleFunc("GET /internal/polls/{vote_key}", h.requireInternal(h.InternalGetPoll))
	return mux
}

// pollResponse is the poll with the optional results attached on the same level.
type pollResponse struct {
	*model.Poll
	// Votes uses omitzero so that an empty, non-nil slice (no votes yet) is still rendered.
	Votes   [][]int        `json:"votes,omitzero"`
	Results *model.Results `json:"results,omitempty"`
}

func (h *Handler) CreatePoll(w http.ResponseWriter, r *http.Request) {
	poll, ok := decodePoll(w, r)
	if !ok {
		return
	}
	if err := h.store.Create(r.Context(), poll); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, poll)
}

func (h *Handler) GetPoll(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	poll, err := h.store.GetByKey(r.Context(), key)
	if err != nil {
		writeError(w, err)
		return
	}

	// The poll_uuid grants owner access, the vote_key only public access.
	isOwner := key == poll.PollUUID
	resp := pollResponse{Poll: poll}

	if isOwner || poll.ShowResultsBeforeClosed || poll.IsClosed(h.now()) {
		votes, err := h.votes.GetVotes(r.Context(), poll.VoteKey)
		if err != nil {
			log.Printf("fetching votes for poll %s: %v", poll.ID.Hex(), err)
			http.Error(w, "Failed to retrieve votes", http.StatusBadGateway)
			return
		}
		results := model.Aggregate(poll, votes)
		resp.Votes = votes
		resp.Results = &results
	}

	if !isOwner {
		// Identifiers are only shown to the owner.
		poll.ID = bson.NilObjectID
		poll.PollUUID = ""
		poll.VoteKey = ""
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) UpdatePoll(w http.ResponseWriter, r *http.Request) {
	poll, ok := decodePoll(w, r)
	if !ok {
		return
	}
	updated, err := h.store.Update(r.Context(), r.PathValue("poll_uuid"), poll)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeletePoll(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Delete(r.Context(), r.PathValue("poll_uuid")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) InternalGetPoll(w http.ResponseWriter, r *http.Request) {
	poll, err := h.store.GetByVoteKey(r.Context(), r.PathValue("vote_key"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, poll)
}

// requireInternal only lets requests through that carry the internal secret.
func (h *Handler) requireInternal(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		secret := r.Header.Get(h.internalSecretHeader)
		if secret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(h.internalSecret)) == 0 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// decodePoll reads and validates a poll from the request body. On failure it
// writes the error response and returns false.
func decodePoll(w http.ResponseWriter, r *http.Request) (*model.Poll, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	var poll model.Poll
	if err := json.NewDecoder(r.Body).Decode(&poll); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Request body too large", http.StatusRequestEntityTooLarge)
			return nil, false
		}
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return nil, false
	}
	if err := poll.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}
	return &poll, true
}

func writeError(w http.ResponseWriter, err error) {
	if errors.Is(err, repository.ErrPollNotFound) {
		http.Error(w, "Poll not found", http.StatusNotFound)
		return
	}
	log.Printf("internal error: %v", err)
	http.Error(w, "Internal server error", http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("writing response: %v", err)
	}
}

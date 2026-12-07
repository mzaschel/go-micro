package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"crypto/subtle"
	

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mzaschel/go-micro/poll/repository"
	"github.com/mzaschel/go-micro/poll/model"
	"github.com/mzaschel/go-micro/poll/client"
)

type Handler struct {
	repository *repository.Repository
	voteClient *client.Vote_Client
	internalSecret string
	internalSecretHeader string
}

func NewHandler(repository *repository.Repository, voteClient *client.Vote_Client, internalSecret string, internalSecretHeader string) *Handler {
	return &Handler{
		repository: repository,
		voteClient: voteClient,
		internalSecret: internalSecret,
		internalSecretHeader: internalSecretHeader,
	}
}

type PollResponse struct {
	Poll  *model.Poll `json:"poll"`
	Votes [][]int       `json:"votes,omitempty"`
}

func (h *Handler) CreatePoll(w http.ResponseWriter, r *http.Request) {
	var poll model.Poll
	if err := json.NewDecoder(r.Body).Decode(&poll); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if err := h.repository.Create(r.Context(), &poll); err != nil {
		http.Error(w, "Failed to create poll", http.StatusInternalServerError)
		return
	}
	response(w, http.StatusCreated, poll)
}

func (h *Handler) GetPoll(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if key == "" {
		http.Error(w, "Missing poll UUID or vote key", http.StatusBadRequest)
		return
	}

	poll, err := h.repository.GetByKey(r.Context(), key)
	if errors.Is(err, repository.ErrPollNotFound) {
		http.Error(w, "Poll not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed to retrieve poll", http.StatusInternalServerError)
		return
	}

	// The poll_uuid grants admin access, the vote_key only public access.
	isOwner := key == poll.PollUUID
	closed := poll.OpenUntil != nil && poll.OpenUntil.Before(time.Now())

	var responseData PollResponse
	if isOwner || poll.ShowResultsBeforeClosed || closed {
		votes, err := h.voteClient.GetVotes(r.Context(), poll.VoteKey)
		if err != nil {
			http.Error(w, "Failed to retrieve votes", http.StatusInternalServerError)
			return
		}
		responseData.Votes = votes
	}

	if !isOwner {
		// Hide identifiers from vote key access.
		poll.ID = bson.NilObjectID
		poll.PollUUID = ""
		poll.VoteKey = ""
	}
	responseData.Poll = poll
	response(w, http.StatusOK, responseData)
}

func (h *Handler) UpdatePoll(w http.ResponseWriter, r *http.Request) {
	pollUUID := r.PathValue("poll_uuid")
	if pollUUID == "" {
		http.Error(w, "Missing poll UUID", http.StatusBadRequest)
		return
	}

	var poll model.Poll
	if err := json.NewDecoder(r.Body).Decode(&poll); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	err := h.repository.Update(r.Context(), pollUUID, &poll)
	if err != nil {
		http.Error(w, "Failed to update poll", http.StatusInternalServerError)
		return
	}

	var updatedPoll *model.Poll
	updatedPoll, err = h.repository.GetByKey(r.Context(), pollUUID)
	if err != nil {
		http.Error(w, "Failed to retrieve updated poll", http.StatusInternalServerError)
		return
	}
	response(w, http.StatusOK, updatedPoll)
}

func (h *Handler) DeletePoll(w http.ResponseWriter, r *http.Request) {
	pollUUID := r.PathValue("poll_uuid")
	if pollUUID == "" {
		http.Error(w, "Missing poll UUID", http.StatusBadRequest)
		return
	}

	err := h.repository.Delete(r.Context(), pollUUID)
	if err != nil {
		http.Error(w, "Failed to delete poll", http.StatusInternalServerError)
		return
	}
	resp := "Poll deleted successfully"
	response(w, http.StatusOK, resp)
}

func (h *Handler) InternalGetPoll(w http.ResponseWriter, r *http.Request) {
	voteKey := r.PathValue("vote_key")
	if voteKey == "" {
		http.Error(w, "Missing vote key", http.StatusBadRequest)
		return
	}

	headerSecret := r.Header.Get(h.internalSecretHeader)
	if headerSecret == "" || subtle.ConstantTimeCompare([]byte(headerSecret), []byte(h.internalSecret)) == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	poll, err := h.repository.GetByKey(r.Context(), voteKey)
	if err != nil {
		http.Error(w, "Failed to retrieve poll", http.StatusInternalServerError)
		return
	}
	response(w, http.StatusOK, poll)
}

func response(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
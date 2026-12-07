package handler

import (
	"encoding/json"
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
	pollUUID := r.PathValue("poll_uuid")
	voteKey := r.PathValue("vote_key")
	if pollUUID == "" && voteKey == "" {
		http.Error(w, "Missing poll UUID or vote key", http.StatusBadRequest)
		return
	}

	var poll *model.Poll
	var err error
	if pollUUID != "" {
		poll, err = h.repository.GetByKey(r.Context(), pollUUID)
	} else {
		poll, err = h.repository.GetByKey(r.Context(), voteKey)
		poll.ID = bson.NilObjectID // Clear the ID for vote key access
		poll.PollUUID = "" // Clear the PollUUID for vote key access
		poll.VoteKey = "" // Clear the VoteKey for vote key access
	}
	if err != nil {
		http.Error(w, "Failed to retrieve poll", http.StatusInternalServerError)
		return
	}
	
	var responseData PollResponse
	responseData.Poll = poll

	if pollUUID != "" || poll.ShowResultsBeforeClosed || (poll.OpenUntil != nil && poll.OpenUntil.After(r.Context().Value("now").(time.Time))) {
		votes, err := h.voteClient.GetVotes(r.Context(), poll.VoteKey) 
		if err != nil {
			http.Error(w, "Failed to retrieve votes", http.StatusInternalServerError)
			return
		}
		responseData.Votes = votes
	}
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
	response(w, http.StatusOK, nil)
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
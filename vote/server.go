package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

type VoteServer struct {
	logic                Logic
	internalSecret       string
	internalSecretHeader string
	port                 string
}

func (vs VoteServer) initialize() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /votes", vs.postVote)
	mux.HandleFunc("PUT /votes/{voteUuid}", vs.putVote)
	mux.HandleFunc("GET /votes/{voteUuid}", vs.getVote)
	mux.HandleFunc("DELETE /votes/{voteUuid}", vs.deleteVote)
	mux.HandleFunc("GET /internal/votes/{voteKey}", vs.requireAuth(vs.getVotesInternal))

	http.ListenAndServe(vs.port, mux)
}

func (vs VoteServer) postVote(w http.ResponseWriter, r *http.Request) {

	model, err := decodeJSON[VoteModel](w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	vote, err := vs.logic.newVote(model)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(vote)
}

func (vs VoteServer) putVote(w http.ResponseWriter, r *http.Request) {

	model, err := decodeJSON[VoteModel](w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	voteUuid := r.PathValue("voteUuid")

	vote, err := vs.logic.changeVote(model, voteUuid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(vote)
}

func (vs VoteServer) getVote(w http.ResponseWriter, r *http.Request) {

	voteUuid := r.PathValue("voteUuid")
	vote, err := vs.logic.showVote(voteUuid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(vote)
}

func (vs VoteServer) deleteVote(w http.ResponseWriter, r *http.Request) {

	voteUuid := r.PathValue("voteUuid")

	if err := vs.logic.removeVote(voteUuid); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func (vs VoteServer) getVotesInternal(w http.ResponseWriter, r *http.Request) {

	voteKey := r.PathValue("voteKey")

	votes, err := vs.logic.getAllVotes(voteKey)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}

	json.NewEncoder(w).Encode(votes)
}

func (vs VoteServer) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(vs.internalSecretHeader) == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		header := r.Header.Get(vs.internalSecretHeader)
		if subtle.ConstantTimeCompare([]byte(header), []byte(vs.internalSecret)) == 0 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r) // Eigentlichen Handler aufrufen
	}
}

func decodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var data T

	// 1. Maximale Größe begrenzen (hier 1 MB) gegen Memory-Exhaustion-Angriffe
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	dec := json.NewDecoder(r.Body)
	// 2. Tippfehler/unbekannte Felder im JSON als Fehler melden (optional)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&data); err != nil {
		return data, fmt.Errorf("json decode error: %w", err)
	}

	// 3. Prüfen, ob nach dem ersten JSON-Objekt noch unerlaubte Daten folgen
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return data, errors.New("body darf nur ein einzelnes JSON-Objekt enthalten")
	}

	return data, nil
}

package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type VoteServer struct {
	logic                *Logic
	internalSecret       string
	internalSecretHeader string
	addr                 string
	allowedCORSOrigins   string
}

func NewVoteServer(logic *Logic, internalSecret, internalSecretHeader, port, allowedCORSOrigins string) *VoteServer {
	addr := port
	if !strings.Contains(addr, ":") {
		addr = ":" + addr
	}
	return &VoteServer{
		logic:                logic,
		internalSecret:       internalSecret,
		internalSecretHeader: internalSecretHeader,
		addr:                 addr,
		allowedCORSOrigins:   allowedCORSOrigins,
	}
}

func (vs *VoteServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /votes", vs.postVote)
	mux.HandleFunc("PUT /votes/{voteUuid}", vs.putVote)
	mux.HandleFunc("GET /votes/{voteUuid}", vs.getVote)
	mux.HandleFunc("DELETE /votes/{voteUuid}", vs.deleteVote)
	mux.HandleFunc("GET /internal/votes/{voteKey}", vs.requireAuth(vs.getVotesInternal))
	return withCORS(mux, vs.allowedCORSOrigins)
}

func (vs *VoteServer) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              vs.addr,
		Handler:           vs.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("vote service listening on %s", vs.addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutting down server: %w", err)
		}
		return nil
	}
}

func (vs *VoteServer) postVote(w http.ResponseWriter, r *http.Request) {
	req, err := decodeJSON[CreateVoteRequest](w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	vote, err := vs.logic.NewVote(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, vote)
}

func (vs *VoteServer) putVote(w http.ResponseWriter, r *http.Request) {
	req, err := decodeJSON[UpdateVoteRequest](w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	voteUUID := r.PathValue("voteUuid")
	vote, err := vs.logic.ChangeVote(r.Context(), voteUUID, req)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, vote)
}

func (vs *VoteServer) getVote(w http.ResponseWriter, r *http.Request) {
	voteUUID := r.PathValue("voteUuid")
	vote, err := vs.logic.ShowVote(r.Context(), voteUUID)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, vote)
}

func (vs *VoteServer) deleteVote(w http.ResponseWriter, r *http.Request) {
	voteUUID := r.PathValue("voteUuid")
	if err := vs.logic.RemoveVote(r.Context(), voteUUID); err != nil {
		writeError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (vs *VoteServer) getVotesInternal(w http.ResponseWriter, r *http.Request) {
	voteKey := r.PathValue("voteKey")
	votes, err := vs.logic.GetAllVoteOptions(r.Context(), voteKey)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, votes)
}

func (vs *VoteServer) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get(vs.internalSecretHeader)
		if header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(vs.internalSecret)) == 0 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("error encoding json response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrInvalidOptions), errors.Is(err, ErrInvalidID):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, ErrPollClosed):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrPollNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, ErrUpstream):
		log.Printf("upstream error: %v", err)
		http.Error(w, ErrUpstream.Error(), http.StatusBadGateway)
	default:
		log.Printf("internal error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func decodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var data T

	// Limit request body size to 1 MB to prevent memory exhaustion.
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&data); err != nil {
		return data, fmt.Errorf("invalid json body: %w", err)
	}

	// Ensure the body contains only a single JSON object.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return data, errors.New("request body must contain a single json object")
	}

	return data, nil
}

// withCORS wraps next with CORS handling configured via a comma-separated list
// of allowed origins (e.g. from ALLOWED_CORS_ORIGINS). Use "*" to allow any origin.
func withCORS(next http.Handler, allowedOrigins string) http.Handler {
	allowAll := false
	allowed := make(map[string]struct{})
	for _, origin := range strings.Split(allowedOrigins, ",") {
		trimmed := strings.TrimSpace(origin)
		if trimmed == "" {
			continue
		}
		if trimmed == "*" {
			allowAll = true
			break
		}
		allowed[trimmed] = struct{}{}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
				w.Header().Set("Access-Control-Max-Age", "86400")
			} else if _, ok := allowed[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
				w.Header().Set("Access-Control-Max-Age", "86400")
			}
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

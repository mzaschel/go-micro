package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mzaschel/go-micro/poll/model"
	"github.com/mzaschel/go-micro/poll/repository"
)

const (
	secretHeader = "X-Internal-Secret"
	secret       = "s3cret"
	pollUUID     = "poll-uuid"
	voteKey      = "vote-key"
)

// fakeStore keeps a single poll in memory.
type fakeStore struct {
	poll *model.Poll
}

func (s *fakeStore) Create(_ context.Context, p *model.Poll) error {
	p.ID = bson.NewObjectID()
	p.PollUUID, p.VoteKey = pollUUID, voteKey
	s.poll = p
	return nil
}

func (s *fakeStore) copyIf(match bool) (*model.Poll, error) {
	if s.poll == nil || !match {
		return nil, repository.ErrPollNotFound
	}
	cp := *s.poll
	return &cp, nil
}

func (s *fakeStore) GetByKey(_ context.Context, key string) (*model.Poll, error) {
	return s.copyIf(s.poll != nil && (key == s.poll.PollUUID || key == s.poll.VoteKey))
}

func (s *fakeStore) GetByVoteKey(_ context.Context, key string) (*model.Poll, error) {
	return s.copyIf(s.poll != nil && key == s.poll.VoteKey)
}

func (s *fakeStore) Update(_ context.Context, uuid string, p *model.Poll) (*model.Poll, error) {
	if s.poll == nil || uuid != s.poll.PollUUID {
		return nil, repository.ErrPollNotFound
	}
	p.ID, p.PollUUID, p.VoteKey = s.poll.ID, s.poll.PollUUID, s.poll.VoteKey
	s.poll = p
	return s.copyIf(true)
}

func (s *fakeStore) Delete(_ context.Context, uuid string) error {
	if s.poll == nil || uuid != s.poll.PollUUID {
		return repository.ErrPollNotFound
	}
	s.poll = nil
	return nil
}

type fakeVotes struct {
	votes [][]int
	err   error
	calls int
}

func (f *fakeVotes) GetVotes(context.Context, string) ([][]int, error) {
	f.calls++
	return f.votes, f.err
}

func newTestPoll(showResults bool, openUntil *time.Time) *model.Poll {
	return &model.Poll{
		ID:                      bson.NewObjectID(),
		PollUUID:                pollUUID,
		VoteKey:                 voteKey,
		Title:                   "Survey",
		Question:                "Favourite language?",
		Options:                 []model.Option{{ID: 1, Label: "Go"}, {ID: 2, Label: "Rust"}},
		ShowResultsBeforeClosed: showResults,
		OpenUntil:               openUntil,
	}
}

func setup(poll *model.Poll, votes *fakeVotes) (http.Handler, *fakeStore) {
	store := &fakeStore{poll: poll}
	return NewHandler(store, votes, secret, secretHeader).Routes(), store
}

func do(t *testing.T, h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decoding response %q: %v", rec.Body.String(), err)
	}
	return m
}

func TestGetPollResultVisibility(t *testing.T) {
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	tests := map[string]struct {
		poll        *model.Poll
		key         string
		wantResults bool
		wantIDs     bool
	}{
		"owner always sees results":         {newTestPoll(false, &future), pollUUID, true, true},
		"voter on open poll sees nothing":   {newTestPoll(false, &future), voteKey, false, false},
		"voter on poll without end date":    {newTestPoll(false, nil), voteKey, false, false},
		"voter on closed poll sees results": {newTestPoll(false, &past), voteKey, true, false},
		"voter sees results when enabled":   {newTestPoll(true, &future), voteKey, true, false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			votes := &fakeVotes{votes: [][]int{{1}, {1, 2}}}
			h, _ := setup(tc.poll, votes)

			rec := do(t, h, http.MethodGet, "/polls/"+tc.key, "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
			}
			m := decodeMap(t, rec)

			// Flat format: poll fields on the top level.
			if m["title"] != "Survey" {
				t.Errorf("title missing on top level: %v", m)
			}
			_, hasVotes := m["votes"]
			_, hasResults := m["results"]
			if hasVotes != tc.wantResults || hasResults != tc.wantResults {
				t.Errorf("votes present = %v, results present = %v, want %v", hasVotes, hasResults, tc.wantResults)
			}
			for _, field := range []string{"id", "poll_uuid", "vote_key"} {
				if _, ok := m[field]; ok != tc.wantIDs {
					t.Errorf("field %q present = %v, want %v", field, ok, tc.wantIDs)
				}
			}
			if !tc.wantResults && votes.calls != 0 {
				t.Errorf("vote service must not be called when results are hidden")
			}
		})
	}
}

func TestGetPollEmptyVotesAreRendered(t *testing.T) {
	h, _ := setup(newTestPoll(false, nil), &fakeVotes{votes: [][]int{}})
	m := decodeMap(t, do(t, h, http.MethodGet, "/polls/"+pollUUID, "", nil))

	votes, ok := m["votes"].([]any)
	if !ok || len(votes) != 0 {
		t.Fatalf("expected empty votes array, got %#v", m["votes"])
	}
	results := m["results"].(map[string]any)
	if results["total_votes"] != float64(0) {
		t.Fatalf("total_votes = %v, want 0", results["total_votes"])
	}
}

func TestGetPollVoteServiceError(t *testing.T) {
	h, _ := setup(newTestPoll(false, nil), &fakeVotes{err: errors.New("down")})
	if rec := do(t, h, http.MethodGet, "/polls/"+pollUUID, "", nil); rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
}

func TestNotFound(t *testing.T) {
	h, _ := setup(newTestPoll(false, nil), &fakeVotes{})
	body := `{"title":"t","question":"q","options":[{"id":1,"label":"a"},{"id":2,"label":"b"}]}`
	auth := map[string]string{secretHeader: secret}

	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/polls/unknown", ""},
		{http.MethodPut, "/polls/unknown", body},
		{http.MethodDelete, "/polls/unknown", ""},
		{http.MethodGet, "/internal/polls/unknown", ""},
		// The internal endpoint only accepts the vote_key, not the poll_uuid.
		{http.MethodGet, "/internal/polls/" + pollUUID, ""},
	}
	for _, c := range cases {
		if rec := do(t, h, c.method, c.path, c.body, auth); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: status = %d, want 404", c.method, c.path, rec.Code)
		}
	}
}

func TestInternalAuth(t *testing.T) {
	h, _ := setup(newTestPoll(false, nil), &fakeVotes{})
	path := "/internal/polls/" + voteKey

	if rec := do(t, h, http.MethodGet, path, "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without secret: status = %d, want 401", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, path, "", map[string]string{secretHeader: "wrong"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong secret: status = %d, want 401", rec.Code)
	}
	rec := do(t, h, http.MethodGet, path, "", map[string]string{secretHeader: secret})
	if rec.Code != http.StatusOK {
		t.Fatalf("valid secret: status = %d, want 200", rec.Code)
	}
	if m := decodeMap(t, rec); m["vote_key"] != voteKey || m["poll_uuid"] != pollUUID {
		t.Errorf("internal response must contain the full object, got %v", m)
	}
}

func TestCreatePoll(t *testing.T) {
	h, store := setup(nil, &fakeVotes{})

	t.Run("invalid payload", func(t *testing.T) {
		if rec := do(t, h, http.MethodPost, "/polls", "{", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", rec.Code)
		}
	})
	t.Run("validation error", func(t *testing.T) {
		body := `{"title":"t","question":"q","options":[{"id":1,"label":"a"}]}`
		if rec := do(t, h, http.MethodPost, "/polls", body, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", rec.Code)
		}
	})
	t.Run("created", func(t *testing.T) {
		body := `{"title":"t","question":"q","options":[{"id":1,"label":"a"},{"id":2,"label":"b"}]}`
		rec := do(t, h, http.MethodPost, "/polls", body, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
		}
		m := decodeMap(t, rec)
		if m["poll_uuid"] != pollUUID || m["vote_key"] != voteKey || m["id"] == nil {
			t.Errorf("response must contain ids, got %v", m)
		}
		if store.poll == nil {
			t.Error("poll was not stored")
		}
	})
}

func TestUpdateAndDelete(t *testing.T) {
	h, store := setup(newTestPoll(false, nil), &fakeVotes{})

	body := `{"title":"new","question":"q","options":[{"id":1,"label":"a"},{"id":2,"label":"b"}]}`
	rec := do(t, h, http.MethodPut, "/polls/"+pollUUID, body, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body %s", rec.Code, rec.Body)
	}
	if m := decodeMap(t, rec); m["title"] != "new" || m["poll_uuid"] != pollUUID {
		t.Errorf("unexpected update response %v", m)
	}

	// The vote_key must not grant edit or delete access.
	if rec := do(t, h, http.MethodPut, "/polls/"+voteKey, body, nil); rec.Code != http.StatusNotFound {
		t.Errorf("update with vote_key: status = %d, want 404", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, "/polls/"+voteKey, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("delete with vote_key: status = %d, want 404", rec.Code)
	}

	rec = do(t, h, http.MethodDelete, "/polls/"+pollUUID, "", nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("delete: status = %d, body %q, want 204 without body", rec.Code, rec.Body)
	}
	if store.poll != nil {
		t.Error("poll was not deleted")
	}
}

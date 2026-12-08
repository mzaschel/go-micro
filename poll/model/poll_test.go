package model

import (
	"errors"
	"testing"
	"time"
)

func validPoll() *Poll {
	return &Poll{
		Title:    "Survey",
		Question: "Favourite language?",
		Options:  []Option{{ID: 1, Label: "Go"}, {ID: 2, Label: "Rust"}, {ID: 3, Label: "Python"}},
	}
}

func TestValidate(t *testing.T) {
	tests := map[string]struct {
		modify  func(p *Poll)
		wantErr bool
	}{
		"valid":            {modify: func(p *Poll) {}},
		"empty title":      {modify: func(p *Poll) { p.Title = "  " }, wantErr: true},
		"empty question":   {modify: func(p *Poll) { p.Question = "" }, wantErr: true},
		"one option":       {modify: func(p *Poll) { p.Options = p.Options[:1] }, wantErr: true},
		"duplicate option": {modify: func(p *Poll) { p.Options[1].ID = 1 }, wantErr: true},
		"empty label":      {modify: func(p *Poll) { p.Options[2].Label = "" }, wantErr: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := validPoll()
			tc.modify(p)
			err := p.Validate()
			if tc.wantErr != (err != nil) {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil && !errors.Is(err, ErrInvalidPoll) {
				t.Fatalf("error %v does not wrap ErrInvalidPoll", err)
			}
		})
	}
}

func TestIsClosed(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)

	if (&Poll{}).IsClosed(now) {
		t.Error("poll without open_until must never close")
	}
	if !(&Poll{OpenUntil: &past}).IsClosed(now) {
		t.Error("poll with past open_until must be closed")
	}
	if (&Poll{OpenUntil: &future}).IsClosed(now) {
		t.Error("poll with future open_until must be open")
	}
}

func TestAggregate(t *testing.T) {
	t.Run("no votes", func(t *testing.T) {
		r := Aggregate(validPoll(), [][]int{})
		if r.TotalVotes != 0 || len(r.Options) != 3 {
			t.Fatalf("unexpected result %+v", r)
		}
		for _, o := range r.Options {
			if o.Count != 0 || o.Percentage != 0 {
				t.Fatalf("expected zero counts, got %+v", o)
			}
		}
	})

	t.Run("multiple choice, orphaned and duplicate ids", func(t *testing.T) {
		votes := [][]int{
			{1, 2},
			{1},
			{3, 99}, // 99 no longer exists
			{2, 2},  // duplicate is counted once
		}
		r := Aggregate(validPoll(), votes)

		if r.TotalVotes != 4 {
			t.Fatalf("TotalVotes = %d, want 4", r.TotalVotes)
		}
		want := []OptionResult{
			{ID: 1, Label: "Go", Count: 2, Percentage: 50},
			{ID: 2, Label: "Rust", Count: 2, Percentage: 50},
			{ID: 3, Label: "Python", Count: 1, Percentage: 25},
		}
		for i, w := range want {
			if r.Options[i] != w {
				t.Errorf("option %d = %+v, want %+v", i, r.Options[i], w)
			}
		}
	})

	t.Run("rounding", func(t *testing.T) {
		r := Aggregate(validPoll(), [][]int{{1}, {2}, {3}})
		if got := r.Options[0].Percentage; got != 33.3 {
			t.Fatalf("Percentage = %v, want 33.3", got)
		}
	})
}

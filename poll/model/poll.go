package model

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ErrInvalidPoll is returned by Validate when a poll definition is not acceptable.
var ErrInvalidPoll = errors.New("invalid poll")

// Option is a selectable answer of a poll.
type Option struct {
	ID    int    `bson:"id" json:"id"`
	Label string `bson:"label" json:"label"`
}

// Poll is the poll document stored in MongoDB.
//
// The identifiers use omitzero so they can be hidden from public responses
// by zeroing them.
type Poll struct {
	ID       bson.ObjectID `bson:"_id,omitempty" json:"id,omitzero"`
	PollUUID string        `bson:"poll_uuid" json:"poll_uuid,omitzero"` // unique id to edit the poll
	VoteKey  string        `bson:"vote_key" json:"vote_key,omitzero"`   // grants view and voting access

	Title       string   `bson:"title" json:"title"`
	Question    string   `bson:"question" json:"question"`
	Description string   `bson:"description" json:"description"`
	Options     []Option `bson:"options" json:"options"`

	ShowResultsBeforeClosed bool `bson:"show_results_before_closed" json:"show_results_before_closed"`
	AllowMultiple           bool `bson:"allow_multiple" json:"allow_multiple"`

	// OpenUntil is the time the poll closes. nil means the poll never expires.
	OpenUntil *time.Time `bson:"open_until" json:"open_until"`
	UpdatedAt time.Time  `bson:"updated_at" json:"updated_at"`
	CreatedAt time.Time  `bson:"created_at" json:"created_at"`
}

// IsClosed reports whether the poll is closed at the given time.
func (p *Poll) IsClosed(now time.Time) bool {
	return p.OpenUntil != nil && p.OpenUntil.Before(now)
}

// Validate checks the user-editable fields of a poll.
func (p *Poll) Validate() error {
	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidPoll)
	}
	if strings.TrimSpace(p.Question) == "" {
		return fmt.Errorf("%w: question is required", ErrInvalidPoll)
	}
	if len(p.Options) < 2 {
		return fmt.Errorf("%w: at least two options are required", ErrInvalidPoll)
	}
	seen := make(map[int]struct{}, len(p.Options))
	for _, opt := range p.Options {
		if strings.TrimSpace(opt.Label) == "" {
			return fmt.Errorf("%w: option %d has an empty label", ErrInvalidPoll, opt.ID)
		}
		if _, dup := seen[opt.ID]; dup {
			return fmt.Errorf("%w: duplicate option id %d", ErrInvalidPoll, opt.ID)
		}
		seen[opt.ID] = struct{}{}
	}
	return nil
}

// OptionResult is the aggregated result for a single option.
type OptionResult struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
	Count int    `json:"count"`
	// Percentage of all ballots that selected this option, rounded to one decimal.
	// With allow_multiple the percentages can add up to more than 100.
	Percentage float64 `json:"percentage"`
}

// Results is the aggregated analysis of all ballots of a poll.
type Results struct {
	TotalVotes int            `json:"total_votes"` // number of ballots (participants)
	Options    []OptionResult `json:"options"`
}

// Aggregate counts the ballots per option. Each ballot is the list of option
// ids a participant selected. Option ids that no longer exist in the poll
// (e.g. after an edit) are ignored, and an option is counted at most once per ballot.
func Aggregate(p *Poll, votes [][]int) Results {
	index := make(map[int]int, len(p.Options))
	results := Results{
		TotalVotes: len(votes),
		Options:    make([]OptionResult, len(p.Options)),
	}
	for i, opt := range p.Options {
		index[opt.ID] = i
		results.Options[i] = OptionResult{ID: opt.ID, Label: opt.Label}
	}

	for _, ballot := range votes {
		counted := make(map[int]struct{}, len(ballot))
		for _, id := range ballot {
			i, ok := index[id]
			if !ok {
				continue
			}
			if _, dup := counted[id]; dup {
				continue
			}
			counted[id] = struct{}{}
			results.Options[i].Count++
		}
	}

	if results.TotalVotes > 0 {
		for i := range results.Options {
			pct := float64(results.Options[i].Count) / float64(results.TotalVotes) * 100
			results.Options[i].Percentage = math.Round(pct*10) / 10
		}
	}
	return results
}

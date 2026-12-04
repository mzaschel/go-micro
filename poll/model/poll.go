package model

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Option is a selectable answer of a poll.
type Option struct {
	ID    int    `bson:"id" json:"id"`
	Label string `bson:"label" json:"label"`
}

type Poll struct {
	ID       bson.ObjectID `bson:"_id,omitempty" json:"id"`
	PollUUID string        `bson:"poll_uuid" json:"poll_uuid"` // unique id to edit the poll
	VoteKey  string        `bson:"vote_key" json:"vote_key"`   // grants view and voting access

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

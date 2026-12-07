package main

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type VoteModel struct {
	Id        *primitive.ObjectID `json:"id" bson:"_id,omitempty"`
	VoteUuid  *string             `json:"vote_uuid" bson:"vote_uuid"`
	VoteKey   string              `json:"vote_key" bson:"vote_key"`
	OptionIds []int               `json:"option_ids" bson:"option_ids"`
}

type PollModel struct {
	Id                      primitive.ObjectID `json:"id"`
	PollUuid                string             `json:"poll_uuid"`
	Title                   string             `json:"title"`
	Question                string             `json:"question"`
	Description             string             `json:"description"`
	VoteKey                 string             `json:"vote_key"`
	Options                 []Option           `json:"options"`
	ShowResultsBeforeClosed bool               `json:"show_results_before_closed"`
	AllowMultiple           bool               `json:"allow_multiple"`
	OpenUntil               *time.Time         `json:"open_until"`
	UpdatedAt               *time.Time         `json:"updated_at"`
	CreatedAt               *time.Time         `json:"created_at"`
}

type Option struct {
	Id    int    `json:"id"`
	Label string `json:"label"`
}

package client

import (
	"context"
)

type Vote_Client struct {
	// Fields for the vote client
}


func (c *Vote_Client) GetVotes(ctx context.Context, key string) ([]int, error) {
	// Implementation of some method
	return []int{}, nil
}
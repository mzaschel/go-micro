package client

import (
	"context"
	"net/http"
	"net/url"
	"fmt"
	"encoding/json"
)

type Vote_Client struct {
	baseURL string
	httpClient *http.Client
}

func NewVoteClient(baseURL string) *Vote_Client {
	return &Vote_Client{
		baseURL: baseURL,
		httpClient: &http.Client{},
	}
}

func (c *Vote_Client) GetVotes(ctx context.Context, voteKey string) ([][]int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"internal/votes/"+url.PathEscape(voteKey), nil)
	if err != nil {
		return nil, err
	}

	// Internal Secret implementation 

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get votes: %s", resp.Status)
	}

	votes := [][]int{}
	if err := json.NewDecoder(resp.Body).Decode(&votes); err != nil {
		return nil, err
	}

	if votes == nil {
		votes = [][]int{}
	}
	
	return votes, nil
}
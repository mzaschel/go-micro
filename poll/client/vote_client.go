package client

import (
	"context"
	"net/http"
	"net/url"
	"fmt"
	"encoding/json"
	"time"
)

type Vote_Client struct {
	httpClient *http.Client
	internalURL string
	internalSecret string
	internalSecretHeader string
}

func NewVoteClient(internalURL string, internalSecret string, internalSecretHeader string) *Vote_Client {
	return &Vote_Client{
		internalURL: internalURL,
		internalSecret: internalSecret,
		internalSecretHeader: internalSecretHeader,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Vote_Client) GetVotes(ctx context.Context, voteKey string) ([][]int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.internalURL+"internal/votes/"+url.PathEscape(voteKey), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set(c.internalSecretHeader, c.internalSecret)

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
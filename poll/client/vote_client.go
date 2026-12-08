package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// VoteClient talks to the internal API of the vote service.
type VoteClient struct {
	httpClient           *http.Client
	baseURL              string
	internalSecret       string
	internalSecretHeader string
}

// NewVoteClient creates a client. baseURL is the root URL of the vote service,
// e.g. http://vote:5082 (with or without trailing slash).
func NewVoteClient(baseURL, internalSecret, internalSecretHeader string) *VoteClient {
	return &VoteClient{
		httpClient:           &http.Client{Timeout: 10 * time.Second},
		baseURL:              baseURL,
		internalSecret:       internalSecret,
		internalSecretHeader: internalSecretHeader,
	}
}

// GetVotes returns all ballots of the poll, each ballot being the selected option ids.
func (c *VoteClient) GetVotes(ctx context.Context, voteKey string) ([][]int, error) {
	endpoint, err := url.JoinPath(c.baseURL, "internal", "votes", voteKey)
	if err != nil {
		return nil, fmt.Errorf("building vote service URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(c.internalSecretHeader, c.internalSecret)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vote service returned %s", resp.Status)
	}

	var votes [][]int
	if err := json.NewDecoder(resp.Body).Decode(&votes); err != nil {
		return nil, fmt.Errorf("decoding votes: %w", err)
	}
	if votes == nil {
		votes = [][]int{}
	}
	return votes, nil
}

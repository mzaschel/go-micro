package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type PollClient struct {
	httpClient           *http.Client
	internalSecret       string
	internalSecretHeader string
	internalURL          string
}

func NewPollClient(internalURL, internalSecretHeader, internalSecret string) *PollClient {
	return &PollClient{
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		internalURL:          internalURL,
		internalSecretHeader: internalSecretHeader,
		internalSecret:       internalSecret,
	}
}

func (pc *PollClient) GetPollInternal(ctx context.Context, voteKey string) (PollModel, error) {
	if pc.internalURL == "" {
		return PollModel{}, fmt.Errorf("%w: poll service internal URL is not configured", ErrUpstream)
	}

	endpoint, err := url.JoinPath(pc.internalURL, voteKey)
	if err != nil {
		return PollModel{}, fmt.Errorf("%w: building poll URL: %v", ErrUpstream, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PollModel{}, fmt.Errorf("%w: creating request: %v", ErrUpstream, err)
	}
	req.Header.Set(pc.internalSecretHeader, pc.internalSecret)
	req.Header.Set("Accept", "application/json")

	res, err := pc.httpClient.Do(req)
	if err != nil {
		return PollModel{}, fmt.Errorf("%w: calling poll service: %v", ErrUpstream, err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusNotFound {
		return PollModel{}, ErrPollNotFound
	}
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return PollModel{}, fmt.Errorf("%w: unexpected status code %d", ErrUpstream, res.StatusCode)
	}

	var poll PollModel
	if err := json.NewDecoder(res.Body).Decode(&poll); err != nil {
		return PollModel{}, fmt.Errorf("%w: decoding poll response: %v", ErrUpstream, err)
	}
	return poll, nil
}

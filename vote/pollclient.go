package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type PollClient struct {
	internalSecret       string
	internalSecretHeader string
	internalUrl          string
}

func (pc PollClient) getPollInternal(voteKey string) (PollModel, error) {
	var retpm PollModel
	if pc.internalUrl == "" {
		return retpm, fmt.Errorf("Missing environment attributes")
	}
	url := pc.internalUrl + voteKey
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return retpm, fmt.Errorf("Creating http request failed")
	}
	req.Header.Set(pc.internalSecretHeader, pc.internalSecret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, e := http.DefaultClient.Do(req)
	if e != nil {
		return retpm, fmt.Errorf("http call failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 400 {
		return retpm, fmt.Errorf("unexpected http response status code: %d", res.StatusCode)
	}

	if err = json.NewDecoder(res.Body).Decode(&retpm); err != nil {
		return retpm, fmt.Errorf("Error decoding response json")
	}
	return retpm, nil
}

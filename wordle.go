package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// wordleAPIBaseURL is the root of the NYT Wordle API. Tests replace it.
var wordleAPIBaseURL = "https://www.nytimes.com/svc/wordle/v2"

// httpClient has a timeout, so a stalled upstream cannot hang a tool call.
var httpClient = &http.Client{Timeout: 10 * time.Second}

// WordleAPIData is the response of the Wordle API for one day.
type WordleAPIData struct {
	ID              int    `json:"id"`
	Solution        string `json:"solution"`
	PrintDate       string `json:"print_date"`
	DaysSinceLaunch int    `json:"days_since_launch"`
	Editor          string `json:"editor"`
}

// fetchWordleData gets the Wordle for date (YYYY-MM-DD) from the API at [wordleAPIBaseURL].
// It returns an error for a failed request, a non-200 status, or a body that is not valid JSON.
func fetchWordleData(ctx context.Context, date string) (*WordleAPIData, error) {
	// Step 1: Send the request.
	url := fmt.Sprintf("%s/%s.json", wordleAPIBaseURL, date)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("unable to build request: %w", err)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to execute request: %w", err)
	}
	defer res.Body.Close()

	// Step 2: Read the body. On a non-200 status, return the body in the error.
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("unable to read response body: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wordle api returned status %d: %s", res.StatusCode, body)
	}

	// Step 3: Decode the JSON body.
	var data WordleAPIData
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("unable to parse response: %w", err)
	}
	return &data, nil
}

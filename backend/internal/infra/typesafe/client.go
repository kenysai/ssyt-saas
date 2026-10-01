// Package typesafe is a minimal hand-rolled client for the TypeSafe System
// One evaluation API (https://api.typesafe.ai/v1/systemone). Only the Score
// question type is implemented, matching current callers.
package typesafe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.uber.org/zap"
)

// Client talks to the TypeSafe System One API.
// A zero-value APIKey means TypeSafe is not configured; callers should check
// Configured() and fall back accordingly instead of calling Score.
type Client struct {
	apiKey     string
	baseURL    string
	model      string
	timeout    time.Duration
	httpClient *http.Client
	log        *zap.Logger
}

func New(apiKey, baseURL, model string, timeout time.Duration, log *zap.Logger) *Client {
	return &Client{
		apiKey:     apiKey,
		baseURL:    baseURL,
		model:      model,
		timeout:    timeout,
		httpClient: &http.Client{},
		log:        log,
	}
}

// Configured reports whether an API key is set. Callers should fall back to
// other behavior when this is false.
func (c *Client) Configured() bool {
	return c.apiKey != ""
}

// ScoreResult is the outcome of a single Score question.
type ScoreResult struct {
	// Score is the probability-weighted position on the supplied criteria
	// levels (0-indexed); it can land between two levels.
	Score float64
	// Confidence (0-1) reflects how concentrated the underlying level
	// probabilities are, not overall correctness.
	Confidence float64
}

type scoreQuestion struct {
	Type         string   `json:"type"`
	Instructions string   `json:"instructions"`
	Criteria     []string `json:"criteria"`
}

type systemOneRequest struct {
	Model     string                   `json:"model"`
	State     any                      `json:"state"`
	Questions map[string]scoreQuestion `json:"questions"`
}

type scoreAnswer struct {
	Type       string  `json:"type"`
	Score      float64 `json:"score"`
	Confidence float64 `json:"confidence"`
}

type systemOneResponse struct {
	Model   string                 `json:"model"`
	Answers map[string]scoreAnswer `json:"answers"`
	Usage   struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// scoreQuestionKey is the caller-chosen question id for single-question Score
// calls. It is never sent to the model and only needs to be unique per request.
const scoreQuestionKey = "result"

// Score asks a single Score question over state and returns the resulting
// position on criteria (an ordered list of 2-10 level descriptions, lowest
// first) along with its confidence. tag identifies the calling feature for
// the usage log line, so token spend can be attributed per feature.
func (c *Client) Score(ctx context.Context, tag string, state any, instructions string, criteria []string) (*ScoreResult, error) {
	if !c.Configured() {
		return nil, fmt.Errorf("typesafe client not configured: missing API key")
	}

	body := systemOneRequest{
		Model: c.model,
		State: state,
		Questions: map[string]scoreQuestion{
			scoreQuestionKey: {
				Type:         "score",
				Instructions: instructions,
				Criteria:     criteria,
			},
		},
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal typesafe request: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/systemone", bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create typesafe request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("typesafe request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read typesafe response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("typesafe request returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed systemOneResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("failed to decode typesafe response: %w", err)
	}

	ans, ok := parsed.Answers[scoreQuestionKey]
	if !ok {
		return nil, fmt.Errorf("typesafe response missing %q answer", scoreQuestionKey)
	}

	c.log.Info("typesafe score usage",
		zap.String("tag", tag),
		zap.String("model", parsed.Model),
		zap.Int("input_tokens", parsed.Usage.InputTokens),
		zap.Int("output_tokens", parsed.Usage.OutputTokens),
	)

	return &ScoreResult{Score: ans.Score, Confidence: ans.Confidence}, nil
}

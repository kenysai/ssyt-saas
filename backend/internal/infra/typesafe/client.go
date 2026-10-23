// Package typesafe is a hand-rolled client for the TypeSafe System One API (https://api.typesafe.ai/v1/systemone):
// Noul, Choice and Score questions, several in one request over the same state, with probabilities and
// confidence, retries with backoff for 429/529/5xx, typed errors (see errors.go) and a masking helper for
// personal data (mask.go). Callers use Ask (ask.go); Score is the old single-question shortcut.
//
// Nothing here is wired to a feature: a caller checks Configured() and falls back when it is false.
package typesafe

import (
	"context"
	"math/rand"
	"net/http"
	"time"

	"go.uber.org/zap"
)

// Client talks to the TypeSafe System One API.
// A zero-value APIKey means TypeSafe is not configured; callers should check
// Configured() and fall back accordingly instead of calling Ask.
type Client struct {
	apiKey     string
	baseURL    string
	model      string
	timeout    time.Duration // per attempt
	maxRetries int
	backoff0   time.Duration // first backoff, doubled per attempt
	backoffMax time.Duration
	httpClient *http.Client
	log        *zap.Logger
	stats      *usageStats

	// seams for tests
	sleep  func(ctx context.Context, d time.Duration) error
	jitter func() float64 // 0..1, the share of a backoff that is randomly subtracted (scaled by 0.25)
}

// ClientOption tunes a Client.
type ClientOption func(*Client)

// WithMaxRetries sets how many times a retryable failure (408, 429, 5xx, a refused connection) is retried after
// the first attempt; 0 turns retries off. Default 2, like the TypeSafe SDKs.
func WithMaxRetries(n int) ClientOption {
	return func(c *Client) { c.maxRetries = max(n, 0) }
}

// WithBackoff sets the first wait between attempts (doubled each time, up to max). A Retry-After header from
// the service wins over it. Defaults: 500 ms, 5 s.
func WithBackoff(first, maxWait time.Duration) ClientOption {
	return func(c *Client) { c.backoff0, c.backoffMax = max(first, 0), max(maxWait, 0) }
}

// WithHTTPClient replaces the transport (tests).
func WithHTTPClient(h *http.Client) ClientOption {
	return func(c *Client) { c.httpClient = h }
}

// New builds a client. baseURL is the API root including the version, e.g. https://api.typesafe.ai/v1; model is
// the default model name or alias (pin a version like jev-1.13.0 in production: aliases move). timeout is the
// deadline of each attempt.
func New(apiKey, baseURL, model string, timeout time.Duration, log *zap.Logger, opts ...ClientOption) *Client {
	if log == nil {
		log = zap.NewNop()
	}
	c := &Client{
		apiKey:     apiKey,
		baseURL:    baseURL,
		model:      model,
		timeout:    timeout,
		maxRetries: 2,
		backoff0:   500 * time.Millisecond,
		backoffMax: 5 * time.Second,
		httpClient: &http.Client{},
		log:        log,
		stats:      newUsageStats(),
		sleep:      sleepCtx,
		jitter:     rand.Float64,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Configured reports whether an API key is set. Callers should fall back to
// other behavior when this is false.
func (c *Client) Configured() bool {
	return c != nil && c.apiKey != ""
}

// Model is the default model name the client sends.
func (c *Client) Model() string { return c.model }

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ScoreResult is the outcome of a single Score question.
type ScoreResult struct {
	// Score is the probability-weighted position on the supplied criteria
	// levels (0-indexed); it can land between two levels.
	Score float64
	// Confidence (0-1) reflects how concentrated the underlying level
	// probabilities are, not overall correctness.
	Confidence float64
	// Probabilities of each level, by level number.
	Probabilities []float64
}

// Score asks a single Score question over state and returns the resulting
// position on criteria (an ordered list of 2-10 level descriptions, lowest
// first) along with its confidence. tag identifies the calling feature for
// the usage log line, so token spend can be attributed per feature. It is Ask with one question.
func (c *Client) Score(ctx context.Context, tag string, state any, instructions string, criteria []string) (*ScoreResult, error) {
	levels := make([]any, len(criteria))
	for i, s := range criteria {
		levels[i] = s
	}
	resp, err := c.Ask(ctx, Request{Tag: tag, State: state, Questions: []Q{NewScore("result", instructions, levels...)}})
	if err != nil {
		return nil, err
	}
	a, _ := resp.Score("result")
	return &ScoreResult{Score: a.Score, Confidence: a.Confidence, Probabilities: a.Probabilities}, nil
}

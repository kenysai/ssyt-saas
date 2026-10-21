// Package aiclient is a minimal hand-rolled client for OpenAI-compatible
// chat completions APIs (no SDK dependency). It supports both a plain
// request/response call and an SSE streaming call.
package aiclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

// Client talks to an OpenAI-compatible chat completions endpoint.
// A zero-value APIKey means no provider is configured; callers should check
// Configured() and fall back to local heuristics instead of calling Chat/ChatStream.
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
		baseURL:    strings.TrimSuffix(baseURL, "/"),
		model:      model,
		timeout:    timeout,
		httpClient: &http.Client{},
		log:        log,
	}
}

// Configured reports whether an API key is set. Callers should fall back to
// local heuristic behavior when this is false.
func (c *Client) Configured() bool {
	return c.apiKey != ""
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model         string         `json:"model"`
	Messages      []chatMessage  `json:"messages"`
	Temperature   float64        `json:"temperature,omitempty"`
	MaxTokens     int            `json:"max_tokens,omitempty"`
	Stream        bool           `json:"stream"`
	StreamOptions *streamOptions `json:"stream_options,omitempty"`
}

// streamOptions requests a final SSE chunk carrying token usage for
// streaming calls (OpenAI/DeepSeek-compatible "include_usage" option) -
// without it, streaming responses never report usage at all.
type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type chatChoice struct {
	Message      chatMessage `json:"message"`
	Delta        chatMessage `json:"delta"`
	FinishReason string      `json:"finish_reason"`
}

// chatUsage mirrors the OpenAI-compatible usage object. Two different cache
// reporting shapes exist across providers, both zero when unsupported:
//   - DeepSeek's flat prompt_cache_hit_tokens/prompt_cache_miss_tokens
//   - OpenAI's nested prompt_tokens_details.cached_tokens (min ~1024 prompt
//     tokens before caching kicks in)
type chatUsage struct {
	PromptTokens          int `json:"prompt_tokens"`
	CompletionTokens      int `json:"completion_tokens"`
	TotalTokens           int `json:"total_tokens"`
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
	PromptTokensDetails   struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

type chatResponse struct {
	Choices []chatChoice `json:"choices"`
	Usage   chatUsage    `json:"usage"`
}

// Chat performs a single non-streaming chat completion and returns the
// assistant's reply content. tag identifies the calling feature (e.g.
// "resume_score") for the usage log line, so token spend can be attributed
// per feature rather than only seen in aggregate.
func (c *Client) Chat(ctx context.Context, tag, systemPrompt, userPrompt string, temperature float64) (string, error) {
	body := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: temperature,
		MaxTokens:   4096,
	}

	respBody, err := c.doRequest(ctx, body)
	if err != nil {
		return "", err
	}
	defer respBody.Close()

	var parsed chatResponse
	if err := json.NewDecoder(respBody).Decode(&parsed); err != nil {
		return "", fmt.Errorf("failed to decode ai response: %w", err)
	}
	c.logUsage(tag, parsed.Usage)
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("ai response had no choices")
	}

	return parsed.Choices[0].Message.Content, nil
}

// ChatStream performs a streaming chat completion, invoking onChunk with each
// incremental content delta as it arrives. tag identifies the calling
// feature for the usage log line (see Chat).
func (c *Client) ChatStream(ctx context.Context, tag, systemPrompt, userPrompt string, temperature float64, onChunk func(chunk string)) error {
	body := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:   temperature,
		Stream:        true,
		StreamOptions: &streamOptions{IncludeUsage: true},
	}

	respBody, err := c.doRequest(ctx, body)
	if err != nil {
		return err
	}
	defer respBody.Close()

	scanner := bufio.NewScanner(respBody)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		if payload == "" {
			continue
		}

		var chunk chatResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue // skip malformed SSE frames rather than aborting the stream
		}
		// The final chunk (requested via StreamOptions.IncludeUsage) carries
		// usage with an empty Choices array, so it must be checked before the
		// "no choices" skip below.
		if chunk.Usage.TotalTokens > 0 {
			c.logUsage(tag, chunk.Usage)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		if content := chunk.Choices[0].Delta.Content; content != "" {
			onChunk(content)
		}
	}

	return scanner.Err()
}

// logUsage records token usage (and the provider's prompt-cache hit signal,
// when reported) so cache effectiveness and per-feature token spend are
// observable instead of a total blind spot.
func (c *Client) logUsage(tag string, u chatUsage) {
	c.logUsageFor(tag, c.model, u)
}

func (c *Client) logUsageFor(tag, model string, u chatUsage) {
	cacheHitTokens := u.PromptCacheHitTokens
	if u.PromptTokensDetails.CachedTokens > cacheHitTokens {
		cacheHitTokens = u.PromptTokensDetails.CachedTokens
	}
	c.log.Info("ai chat usage",
		zap.String("tag", tag),
		zap.String("model", model),
		zap.Int("prompt_tokens", u.PromptTokens),
		zap.Int("completion_tokens", u.CompletionTokens),
		zap.Int("total_tokens", u.TotalTokens),
		zap.Int("prompt_cache_hit_tokens", cacheHitTokens),
		zap.Int("prompt_cache_miss_tokens", u.PromptCacheMissTokens),
	)
}

func (c *Client) doRequest(ctx context.Context, body chatRequest) (io.ReadCloser, error) {
	if !c.Configured() {
		return nil, fmt.Errorf("ai client not configured: missing API key")
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	_ = cancel // caller's defer on the returned body will release the conn; cancel fires on body.Close

	jsonBody, err := json.Marshal(body)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to marshal ai request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(jsonBody))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to create ai request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("ai request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		cancel()
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ai request returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Wrap body so cancel() is called when the caller closes it.
	return &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}, nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error {
	c.cancel()
	return c.ReadCloser.Close()
}

// Package aiclient is a minimal hand-rolled client for the DeepSeek /
// OpenAI-compatible chat completions API (no SDK dependency). It supports
// both a plain request/response call and an SSE streaming call.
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
)

// Client talks to a DeepSeek/OpenAI-compatible chat completions endpoint.
// A zero-value APIKey means no provider is configured; callers should check
// Configured() and fall back to local heuristics instead of calling Chat/ChatStream.
type Client struct {
	apiKey     string
	baseURL    string
	model      string
	httpClient *http.Client
}

func New(apiKey, baseURL, model string) *Client {
	return &Client{
		apiKey:     apiKey,
		baseURL:    strings.TrimSuffix(baseURL, "/"),
		model:      model,
		httpClient: &http.Client{Timeout: 90 * time.Second},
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
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature,omitempty"`
	Stream      bool          `json:"stream"`
}

type chatChoice struct {
	Message chatMessage `json:"message"`
	Delta   chatMessage `json:"delta"`
}

type chatResponse struct {
	Choices []chatChoice `json:"choices"`
}

// Chat performs a single non-streaming chat completion and returns the
// assistant's reply content.
func (c *Client) Chat(ctx context.Context, systemPrompt, userPrompt string, temperature float64) (string, error) {
	body := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: temperature,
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
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("ai response had no choices")
	}

	return parsed.Choices[0].Message.Content, nil
}

// ChatStream performs a streaming chat completion, invoking onChunk with each
// incremental content delta as it arrives.
func (c *Client) ChatStream(ctx context.Context, systemPrompt, userPrompt string, temperature float64, onChunk func(chunk string)) error {
	body := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: temperature,
		Stream:      true,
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
		if len(chunk.Choices) == 0 {
			continue
		}
		if content := chunk.Choices[0].Delta.Content; content != "" {
			onChunk(content)
		}
	}

	return scanner.Err()
}

func (c *Client) doRequest(ctx context.Context, body chatRequest) (io.ReadCloser, error) {
	if !c.Configured() {
		return nil, fmt.Errorf("ai client not configured: missing API key")
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal ai request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create ai request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ai request returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return resp.Body, nil
}

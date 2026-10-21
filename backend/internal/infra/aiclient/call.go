package aiclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

// CallOptions are the per-call parameters of Complete / CompleteStream / CompleteWithImages. The zero value
// means "the client's defaults, no extras", so a caller sets only what it needs.
type CallOptions struct {
	// Model overrides the client's model for this call; "" keeps the client's.
	Model string
	// Temperature is sent when non-nil, including 0 (a plain float with omitempty would drop an explicit 0).
	Temperature *float64
	// MaxTokens caps the reply when > 0; 0 leaves the provider's default.
	MaxTokens int
	// JSONMode asks for a JSON object reply (response_format json_object). The prompt must still say "JSON".
	JSONMode bool
	// Timeout is the deadline of this whole call, streaming included; 0 keeps the client's.
	Timeout time.Duration
}

// Temp returns a pointer to t, for CallOptions.Temperature.
func Temp(t float64) *float64 { return &t }

// Image is one image sent to a vision-capable model, as a data URL.
type Image struct {
	MIME string // e.g. "image/jpeg"
	Data []byte
}

// Usage is the token usage a provider reported.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Result is a finished reply.
type Result struct {
	// Content is the assistant text (for a stream, all the deltas joined).
	Content string
	// FinishReason is the provider's: "stop" is a complete reply, "length" means max_tokens cut it short (a JSON
	// reply is then probably truncated). "" when the provider did not say.
	FinishReason string
	Usage        Usage
}

// Truncated reports that the reply was cut off by the token limit.
func (r Result) Truncated() bool { return r.FinishReason == "length" }

// The distinguishable failures of a call. Test with errors.Is / errors.As; none of their messages carry the
// prompt or the provider's response text, so they are safe to log, but a caller still maps them to its own
// stable error code instead of forwarding the text to a client.
var (
	// ErrNotConfigured: no API key is set.
	ErrNotConfigured = errors.New("ai client not configured: missing API key")
	// ErrTimeout: the call's own deadline (CallOptions.Timeout / client timeout) passed.
	ErrTimeout = errors.New("ai request timed out")
	// ErrCanceled: the caller's context ended first (a client disconnect, shutdown).
	ErrCanceled = errors.New("ai request canceled")
	// ErrNetwork: the connection to the provider failed (DNS, refused, reset).
	ErrNetwork = errors.New("ai request failed")
	// ErrBadResponse: the provider answered 200 but with something that is not a chat completion.
	ErrBadResponse = errors.New("ai response invalid")
	// ErrIncompleteStream: a stream ended without [DONE] and without a finish reason (the connection broke).
	ErrIncompleteStream = errors.New("ai stream ended before completion")
)

// StatusError is a non-200 answer from the provider. Body is a short snippet for the log only.
type StatusError struct {
	Status int
	Body   string
}

func (e *StatusError) Error() string { return fmt.Sprintf("ai request returned status %d", e.Status) }

// RateLimited is true for 429.
func (e *StatusError) RateLimited() bool { return e.Status == http.StatusTooManyRequests }

// ServerError is true for 5xx.
func (e *StatusError) ServerError() bool { return e.Status >= 500 }

const (
	maxResponseBytes = 8 << 20
	maxErrBodyBytes  = 512
)

type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

type richMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type richRequest struct {
	Model          string          `json:"model"`
	Messages       []richMessage   `json:"messages"`
	Temperature    *float64        `json:"temperature,omitempty"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	Stream         bool            `json:"stream"`
	StreamOptions  *streamOptions  `json:"stream_options,omitempty"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

// Complete performs one non-streaming chat completion. tag names the calling feature in the usage log line.
func (c *Client) Complete(ctx context.Context, tag string, opts CallOptions, system, user string) (Result, error) {
	return c.complete(ctx, tag, opts, system, user, nil)
}

// CompleteWithImages is Complete with images attached to the user message, for a vision-capable model.
func (c *Client) CompleteWithImages(ctx context.Context, tag string, opts CallOptions, system, user string, images []Image) (Result, error) {
	return c.complete(ctx, tag, opts, system, user, images)
}

func (c *Client) complete(ctx context.Context, tag string, opts CallOptions, system, user string, images []Image) (Result, error) {
	model := c.modelFor(opts)
	call, err := c.start(ctx, opts, c.buildRequest(opts, model, system, user, images, false))
	if err != nil {
		return Result{}, err
	}
	defer call.finish()

	var parsed chatResponse
	if err := json.NewDecoder(io.LimitReader(call.body, maxResponseBytes)).Decode(&parsed); err != nil {
		if cerr := call.ctxErr(); cerr != nil {
			return Result{}, cerr
		}
		return Result{}, fmt.Errorf("%w: undecodable body", ErrBadResponse)
	}
	c.logUsageFor(tag, model, parsed.Usage)
	if len(parsed.Choices) == 0 {
		return Result{}, fmt.Errorf("%w: no choices", ErrBadResponse)
	}
	return Result{
		Content:      parsed.Choices[0].Message.Content,
		FinishReason: parsed.Choices[0].FinishReason,
		Usage:        usageOf(parsed.Usage),
	}, nil
}

// CompleteStream performs a streaming chat completion, calling onChunk with each content delta as it arrives,
// and returns the whole reply when the stream ends. A stream that ends without [DONE] and without a finish
// reason returns ErrIncompleteStream together with what was received, so a caller can still try to use it.
func (c *Client) CompleteStream(ctx context.Context, tag string, opts CallOptions, system, user string, onChunk func(chunk string)) (Result, error) {
	model := c.modelFor(opts)
	call, err := c.start(ctx, opts, c.buildRequest(opts, model, system, user, nil, true))
	if err != nil {
		return Result{}, err
	}
	defer call.finish()

	var (
		out      strings.Builder
		res      Result
		finished bool
	)
	scanner := bufio.NewScanner(call.body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			finished = true
			break
		}
		if payload == "" {
			continue
		}
		var chunk chatResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue // a malformed frame is skipped, not fatal
		}
		if chunk.Usage.TotalTokens > 0 {
			c.logUsageFor(tag, model, chunk.Usage)
			res.Usage = usageOf(chunk.Usage)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		if content := chunk.Choices[0].Delta.Content; content != "" {
			out.WriteString(content)
			if onChunk != nil {
				onChunk(content)
			}
		}
		if fr := chunk.Choices[0].FinishReason; fr != "" {
			res.FinishReason = fr
			finished = true
		}
	}
	res.Content = out.String()
	if err := scanner.Err(); err != nil {
		if cerr := call.ctxErr(); cerr != nil {
			return res, cerr
		}
		return res, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	if cerr := call.ctxErr(); cerr != nil {
		return res, cerr
	}
	if !finished {
		return res, ErrIncompleteStream
	}
	return res, nil
}

func usageOf(u chatUsage) Usage {
	return Usage{PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, TotalTokens: u.TotalTokens}
}

func (c *Client) modelFor(opts CallOptions) string {
	if opts.Model != "" {
		return opts.Model
	}
	return c.model
}

func (c *Client) buildRequest(opts CallOptions, model, system, user string, images []Image, stream bool) richRequest {
	var userContent any = user
	if len(images) > 0 {
		parts := []contentPart{{Type: "text", Text: user}}
		for _, img := range images {
			parts = append(parts, contentPart{
				Type:     "image_url",
				ImageURL: &imageURL{URL: "data:" + img.MIME + ";base64," + base64.StdEncoding.EncodeToString(img.Data)},
			})
		}
		userContent = parts
	}
	req := richRequest{
		Model: model,
		Messages: []richMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: userContent},
		},
		Temperature: opts.Temperature,
		MaxTokens:   opts.MaxTokens,
		Stream:      stream,
	}
	if stream {
		req.StreamOptions = &streamOptions{IncludeUsage: true}
	}
	if opts.JSONMode {
		req.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	return req
}

// inflight is one request on the wire: its body and the context that bounds it.
type inflight struct {
	body   io.ReadCloser
	parent context.Context
	ctx    context.Context
	cancel context.CancelFunc
}

func (f *inflight) finish() {
	_ = f.body.Close()
	f.cancel()
}

// ctxErr turns an ended context into ErrTimeout (the call's own deadline) or ErrCanceled (the caller's
// context), and is nil while the context is alive.
func (f *inflight) ctxErr() error {
	if f.parent.Err() != nil {
		return fmt.Errorf("%w: %v", ErrCanceled, f.parent.Err())
	}
	if f.ctx.Err() != nil {
		return ErrTimeout
	}
	return nil
}

// start sends the request and returns once the response headers are in, or the failure.
func (c *Client) start(parent context.Context, opts CallOptions, body richRequest) (*inflight, error) {
	if !c.Configured() {
		return nil, ErrNotConfigured
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = c.timeout
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	f := &inflight{parent: parent, ctx: ctx, cancel: cancel}

	payload, err := json.Marshal(body)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("marshal ai request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		defer cancel()
		if cerr := f.ctxErr(); cerr != nil {
			return nil, cerr
		}
		// the *url.Error text holds the URL and the transport's reason, never the payload or the key
		return nil, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	if resp.StatusCode != http.StatusOK {
		defer cancel()
		defer resp.Body.Close()
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBodyBytes))
		if c.log != nil {
			c.log.Warn("ai request rejected", zap.Int("status", resp.StatusCode), zap.String("model", body.Model))
		}
		return nil, &StatusError{Status: resp.StatusCode, Body: string(snippet)}
	}
	f.body = resp.Body
	return f, nil
}

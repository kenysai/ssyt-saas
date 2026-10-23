package typesafe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	maxResponseBytes = 2 << 20  // a System One answer is a few KB; more means something else is answering
	maxRequestBytes  = 32 << 20 // API limit (413 above it)
	maxRetryAfter    = 30 * time.Second
	jitterShare      = 0.25 // like the SDKs: up to 25% of a backoff is randomly subtracted
)

// Request is one System One call: several questions about the same state, answered in parallel by the model
// (cheaper and faster than one request per question, and the questions cannot see each other).
type Request struct {
	// Tag names the calling feature, for the usage log and Stats (e.g. "resume_score"). Required for attribution.
	Tag string
	// Model overrides the client's default model for this call (empty = default).
	Model string
	// State is what every question is about: a string or any JSON-encodable object/array. Put only the fields the
	// judgement needs, with named fields, IDs as strings, and personal data masked (see Mask).
	State any
	// Questions, 1 or more, with unique ids. Their order is kept on the wire.
	Questions []Q
}

type wireRequest struct {
	Model     string           `json:"model"`
	State     any              `json:"state"`
	Questions orderedQuestions `json:"questions"`
}

func localErr(detail string) error { return &Error{Kind: ErrBadRequest, Detail: detail} }

// Ask sends req and returns the validated answers. On any failure the error is an *Error whose Kind is one of the
// sentinels (errors.Is works); a context cancelled by the caller comes back as that context error. It retries
// 408/429/5xx and refused connections up to the configured count with backoff (the service's Retry-After wins),
// never a timeout, a 400/401/413/422 or a bad answer.
func (c *Client) Ask(ctx context.Context, req Request) (*Response, error) {
	if !c.Configured() {
		return nil, &Error{Kind: ErrNotConfigured}
	}
	if err := validateQuestions(req.Questions); err != nil {
		return nil, localErr(err.Error())
	}
	model := req.Model
	if model == "" {
		model = c.model
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(wireRequest{Model: model, State: req.State, Questions: req.Questions}); err != nil {
		return nil, localErr("state does not encode as JSON")
	}
	payload := bytes.TrimRight(buf.Bytes(), "\n")
	if len(payload) > maxRequestBytes {
		return nil, &Error{Kind: ErrTooLarge, Detail: "body over 32 MiB"}
	}

	start := time.Now()
	var last *Error
	for attempt := 1; ; attempt++ {
		c.stats.attempts(req.Tag, 1)
		resp, retry, wait, err := c.once(ctx, payload, req.Questions)
		if err == nil {
			resp.Attempts = attempt
			c.stats.ok(req.Tag, len(req.Questions), resp.Usage)
			c.log.Info("typesafe usage",
				zap.String("tag", req.Tag), zap.String("model", resp.Model),
				zap.Int("questions", len(req.Questions)), zap.Int("attempts", attempt),
				zap.Int("input_tokens", resp.Usage.InputTokens), zap.Int("output_tokens", resp.Usage.OutputTokens),
				zap.Duration("took", time.Since(start)))
			return resp, nil
		}
		var te *Error
		if !errors.As(err, &te) { // the caller's own context ended
			c.stats.fail(req.Tag)
			return nil, err
		}
		te.Attempts = attempt
		last = te
		if !retry || attempt > c.maxRetries {
			break
		}
		if wait < 0 {
			wait = c.backoffFor(attempt)
		}
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) <= wait {
			break // the wait would outlive the caller's deadline: report the failure now
		}
		if serr := c.sleep(ctx, wait); serr != nil {
			c.stats.fail(req.Tag)
			return nil, ctxError(serr, attempt)
		}
	}
	c.stats.fail(req.Tag)
	c.log.Warn("typesafe request failed",
		zap.String("tag", req.Tag), zap.String("model", model), zap.Int("questions", len(req.Questions)),
		zap.Error(last), zap.Int("attempts", last.Attempts), zap.Duration("took", time.Since(start)))
	return nil, last
}

func ctxError(err error, attempts int) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: ErrTimeout, Attempts: attempts, Detail: "caller deadline"}
	}
	return err
}

// backoffFor is first*2^(attempt-1) up to the cap, minus up to 25% at random.
func (c *Client) backoffFor(attempt int) time.Duration {
	d := c.backoff0
	for i := 1; i < attempt && d < c.backoffMax; i++ {
		d *= 2
	}
	d = min(d, c.backoffMax)
	return d - time.Duration(float64(d)*jitterShare*c.jitter())
}

// once sends one HTTP request. retry says whether the failure is worth another attempt, wait is the service's own
// Retry-After (-1 = none given, a given 0 means "at once"). A returned error that is not an *Error is the caller's cancelled context.
func (c *Client) once(ctx context.Context, payload []byte, qs []Q) (resp *Response, retry bool, wait time.Duration, err error) {
	actx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	hreq, rerr := http.NewRequestWithContext(actx, http.MethodPost, strings.TrimRight(c.baseURL, "/")+"/systemone", bytes.NewReader(payload))
	if rerr != nil {
		return nil, false, -1, &Error{Kind: ErrBadRequest, Detail: "invalid base URL"}
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Authorization", "Bearer "+c.apiKey)

	hres, derr := c.httpClient.Do(hreq)
	var body []byte
	if derr == nil {
		defer hres.Body.Close()
		body, derr = io.ReadAll(io.LimitReader(hres.Body, maxResponseBytes+1))
	}
	if derr != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, false, -1, ctxError(cerr, 0)
		}
		if errors.Is(actx.Err(), context.DeadlineExceeded) {
			return nil, false, -1, &Error{Kind: ErrTimeout, Detail: "attempt timeout"}
		}
		return nil, true, -1, &Error{Kind: ErrUnavailable, Detail: "connection failed"} // the cause can carry the URL, not the state
	}
	if len(body) > maxResponseBytes {
		return nil, false, -1, &Error{Kind: ErrBadResponse, Status: hres.StatusCode, Detail: "body over 2 MiB"}
	}

	switch st := hres.StatusCode; {
	case st == http.StatusOK:
		r, perr := parseResponse(body, qs)
		if perr != nil {
			return nil, false, -1, &Error{Kind: ErrBadResponse, Status: st, Detail: perr.Error()}
		}
		return r, false, -1, nil
	case st == http.StatusUnauthorized || st == http.StatusForbidden:
		return nil, false, -1, &Error{Kind: ErrUnauthorized, Status: st}
	case st == http.StatusRequestEntityTooLarge:
		return nil, false, -1, &Error{Kind: ErrTooLarge, Status: st}
	case st == http.StatusBadRequest && bytes.Contains(body, []byte("max_tokens_exceeded")):
		return nil, false, -1, &Error{Kind: ErrTooLarge, Status: st, Detail: "over the model's context"}
	case st == http.StatusTooManyRequests:
		return nil, true, retryAfter(hres.Header), &Error{Kind: ErrRateLimited, Status: st}
	case st == 529:
		return nil, true, retryAfter(hres.Header), &Error{Kind: ErrOverloaded, Status: st}
	case st == http.StatusRequestTimeout:
		return nil, true, retryAfter(hres.Header), &Error{Kind: ErrTimeout, Status: st}
	case st >= 500:
		return nil, true, retryAfter(hres.Header), &Error{Kind: ErrUnavailable, Status: st}
	}
	// 400, 415, 422 and anything else unexpected: the request itself is wrong. Only the offending field paths of a
	// 422 are kept (its body echoes the input, which must not reach logs or errors).
	return nil, false, -1, &Error{Kind: ErrBadRequest, Status: hres.StatusCode, Detail: validationPaths(body)}
}

// retryAfter reads retry-after-ms or Retry-After (seconds or an HTTP date), capped at 30 s. -1 = none given.
func retryAfter(h http.Header) time.Duration {
	if v := h.Get("Retry-After-Ms"); v != "" {
		if ms, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && ms >= 0 {
			return min(time.Duration(ms*float64(time.Millisecond)), maxRetryAfter)
		}
	}
	if v := strings.TrimSpace(h.Get("Retry-After")); v != "" {
		if s, err := strconv.ParseFloat(v, 64); err == nil && s >= 0 {
			return min(time.Duration(s*float64(time.Second)), maxRetryAfter)
		}
		if t, err := http.ParseTime(v); err == nil {
			return min(max(time.Until(t), 0), maxRetryAfter)
		}
	}
	return -1
}

// validationPaths lists "body.questions.x.criteria (missing)" style locations from a 422 body, without values.
func validationPaths(body []byte) string {
	var v struct {
		Detail []struct {
			Loc  []any  `json:"loc"`
			Type string `json:"type"`
		} `json:"detail"`
	}
	if json.Unmarshal(body, &v) != nil || len(v.Detail) == 0 {
		return ""
	}
	var parts []string
	for i, d := range v.Detail {
		if i == 3 {
			parts = append(parts, "...")
			break
		}
		loc := make([]string, 0, len(d.Loc))
		for _, l := range d.Loc {
			switch x := l.(type) {
			case string:
				loc = append(loc, x)
			case float64:
				loc = append(loc, strconv.Itoa(int(x)))
			}
		}
		parts = append(parts, strings.Join(loc, ".")+" ("+d.Type+")")
	}
	return strings.Join(parts, "; ")
}

// Result is one outcome of AskAll.
type Result struct {
	Response *Response
	Err      error
}

// AskAll runs the requests with at most concurrency in flight (default 4 when < 1) and returns the results in
// the order of reqs: the shape for one request per candidate/pair. A failed one does not stop the others.
func (c *Client) AskAll(ctx context.Context, reqs []Request, concurrency int) []Result {
	if concurrency < 1 {
		concurrency = 4
	}
	out := make([]Result, len(reqs))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i := range reqs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			r, err := c.Ask(ctx, reqs[i])
			out[i] = Result{Response: r, Err: err}
		}()
	}
	wg.Wait()
	return out
}

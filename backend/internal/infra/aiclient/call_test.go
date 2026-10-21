package aiclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
)

func newTestClient(url string, timeout time.Duration) *Client {
	return New("key", url, "default-model", timeout, zap.NewNop())
}

// capture serves one canned reply and keeps the request body it was sent.
func capture(t *testing.T, reply string) (*httptest.Server, *map[string]any) {
	t.Helper()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &got); err != nil {
			t.Errorf("request body is not JSON: %v", err)
		}
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

const okReply = `{"choices":[{"message":{"content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`

func TestCompleteSendsPerCallOptions(t *testing.T) {
	srv, got := capture(t, okReply)
	c := newTestClient(srv.URL, time.Second)

	res, err := c.Complete(context.Background(), "t", CallOptions{
		Model: "override-model", Temperature: Temp(0), MaxTokens: 6000, JSONMode: true,
	}, "sys", "usr")
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "hello" || res.FinishReason != "stop" || res.Usage.TotalTokens != 5 || res.Truncated() {
		t.Errorf("result = %+v", res)
	}
	g := *got
	if g["model"] != "override-model" {
		t.Errorf("model = %v", g["model"])
	}
	if temp, ok := g["temperature"]; !ok || temp.(float64) != 0 {
		t.Errorf("an explicit temperature 0 must be sent, got %v (present=%v)", temp, ok)
	}
	if g["max_tokens"].(float64) != 6000 {
		t.Errorf("max_tokens = %v", g["max_tokens"])
	}
	if g["response_format"].(map[string]any)["type"] != "json_object" {
		t.Errorf("response_format = %v", g["response_format"])
	}
	if g["stream"] != false {
		t.Errorf("stream = %v", g["stream"])
	}
	msgs := g["messages"].([]any)
	if msgs[0].(map[string]any)["content"] != "sys" || msgs[1].(map[string]any)["content"] != "usr" {
		t.Errorf("messages = %v", msgs)
	}
}

func TestCompleteDefaultsOmitOptionalFields(t *testing.T) {
	srv, got := capture(t, okReply)
	c := newTestClient(srv.URL, time.Second)
	if _, err := c.Complete(context.Background(), "t", CallOptions{}, "s", "u"); err != nil {
		t.Fatal(err)
	}
	g := *got
	if g["model"] != "default-model" {
		t.Errorf("model = %v, want the client's", g["model"])
	}
	for _, k := range []string{"temperature", "max_tokens", "response_format"} {
		if _, ok := g[k]; ok {
			t.Errorf("%s was sent although not asked for", k)
		}
	}
}

func TestCompleteWithImagesSendsDataURLParts(t *testing.T) {
	srv, got := capture(t, okReply)
	c := newTestClient(srv.URL, time.Second)
	_, err := c.CompleteWithImages(context.Background(), "t", CallOptions{}, "sys", "read this", []Image{
		{MIME: "image/jpeg", Data: []byte{0xFF, 0xD8, 0xFF}},
		{MIME: "image/png", Data: []byte("png")},
	})
	if err != nil {
		t.Fatal(err)
	}
	user := (*got)["messages"].([]any)[1].(map[string]any)["content"].([]any)
	if len(user) != 3 {
		t.Fatalf("content parts = %d, want text + 2 images", len(user))
	}
	if p := user[0].(map[string]any); p["type"] != "text" || p["text"] != "read this" {
		t.Errorf("text part = %v", p)
	}
	u1 := user[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	if u1 != "data:image/jpeg;base64,/9j/" {
		t.Errorf("image url = %q", u1)
	}
	if u2 := user[2].(map[string]any)["image_url"].(map[string]any)["url"].(string); !strings.HasPrefix(u2, "data:image/png;base64,") {
		t.Errorf("image url = %q", u2)
	}
}

func TestCompleteReportsTruncation(t *testing.T) {
	srv, _ := capture(t, `{"choices":[{"message":{"content":"{\"a\":"},"finish_reason":"length"}]}`)
	res, err := newTestClient(srv.URL, time.Second).Complete(context.Background(), "t", CallOptions{}, "s", "u")
	if err != nil || !res.Truncated() {
		t.Fatalf("res=%+v err=%v, want a truncated result", res, err)
	}
}

func TestCompleteNotConfigured(t *testing.T) {
	c := New("", "http://127.0.0.1:1", "m", time.Second, zap.NewNop())
	_, err := c.Complete(context.Background(), "t", CallOptions{}, "s", "u")
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestCompleteStatusErrorsAreDistinguishable(t *testing.T) {
	for _, tc := range []struct {
		status       int
		rate, server bool
	}{{429, true, false}, {500, false, true}, {503, false, true}, {401, false, false}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, "secret provider detail")
		}))
		_, err := newTestClient(srv.URL, time.Second).Complete(context.Background(), "t", CallOptions{}, "s", "u")
		srv.Close()
		var se *StatusError
		if !errors.As(err, &se) {
			t.Fatalf("status %d: err = %v, want *StatusError", tc.status, err)
		}
		if se.Status != tc.status || se.RateLimited() != tc.rate || se.ServerError() != tc.server {
			t.Errorf("status %d: %+v rate=%v server=%v", tc.status, se, se.RateLimited(), se.ServerError())
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("the provider's body leaked into the error text: %v", err)
		}
		if se.Body != "secret provider detail" {
			t.Errorf("Body (for logs) = %q", se.Body)
		}
	}
}

func TestCompleteTimeoutVersusCancel(t *testing.T) {
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // reading the body is what lets the server notice a disconnect
		<-r.Context().Done()
	}))
	defer hang.Close()
	c := newTestClient(hang.URL, 5*time.Second)

	// the call's own deadline (per-call Timeout beats the client's 5s)
	start := time.Now()
	_, err := c.Complete(context.Background(), "t", CallOptions{Timeout: 80 * time.Millisecond}, "s", "u")
	if !errors.Is(err, ErrTimeout) || errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("the per-call timeout was not applied")
	}

	// the caller's context ending is a different failure
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err = c.Complete(ctx, "t", CallOptions{}, "s", "u")
	if !errors.Is(err, ErrCanceled) || errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrCanceled", err)
	}
}

func TestCompleteNetworkAndBadBody(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens any more
	if _, err := newTestClient(url, time.Second).Complete(context.Background(), "t", CallOptions{}, "s", "u"); !errors.Is(err, ErrNetwork) {
		t.Errorf("connection refused: err = %v, want ErrNetwork", err)
	}

	for name, body := range map[string]string{"not json": "<html>", "no choices": `{"choices":[]}`} {
		s, _ := capture(t, body)
		if _, err := newTestClient(s.URL, time.Second).Complete(context.Background(), "t", CallOptions{}, "s", "u"); !errors.Is(err, ErrBadResponse) {
			t.Errorf("%s: err = %v, want ErrBadResponse", name, err)
		}
	}
}

func sseServer(frames ...string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, f := range frames {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", f)
			w.(http.Flusher).Flush()
		}
	}))
}

func TestCompleteStreamJoinsDeltasAndReportsFinish(t *testing.T) {
	srv := sseServer(
		`{"choices":[{"delta":{"content":"he"}}]}`,
		`not json`, // skipped
		`{"choices":[{"delta":{"content":"llo"}}]}`,
		`{"choices":[{"delta":{},"finish_reason":"length"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":4,"completion_tokens":6,"total_tokens":10}}`,
		`[DONE]`,
	)
	defer srv.Close()
	var chunks []string
	res, err := newTestClient(srv.URL, time.Second).CompleteStream(context.Background(), "t",
		CallOptions{Model: "m2", Temperature: Temp(0.2), MaxTokens: 100, JSONMode: true}, "s", "u",
		func(c string) { chunks = append(chunks, c) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "hello" || strings.Join(chunks, "|") != "he|llo" {
		t.Errorf("content=%q chunks=%v", res.Content, chunks)
	}
	if !res.Truncated() || res.Usage.TotalTokens != 10 {
		t.Errorf("res = %+v", res)
	}
}

func TestCompleteStreamRequestIsAStreamingJSONRequest(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	if _, err := newTestClient(srv.URL, time.Second).CompleteStream(context.Background(), "t",
		CallOptions{JSONMode: true, MaxTokens: 50}, "s", "u", nil); err != nil {
		t.Fatal(err)
	}
	if got["stream"] != true || got["stream_options"].(map[string]any)["include_usage"] != true {
		t.Errorf("stream flags = %v %v", got["stream"], got["stream_options"])
	}
	if got["max_tokens"].(float64) != 50 || got["response_format"] == nil {
		t.Errorf("options missing in %v", got)
	}
}

func TestCompleteStreamIncomplete(t *testing.T) {
	srv := sseServer(`{"choices":[{"delta":{"content":"partial"}}]}`) // ends with no DONE, no finish reason
	defer srv.Close()
	res, err := newTestClient(srv.URL, time.Second).CompleteStream(context.Background(), "t", CallOptions{}, "s", "u", nil)
	if !errors.Is(err, ErrIncompleteStream) {
		t.Fatalf("err = %v, want ErrIncompleteStream", err)
	}
	if res.Content != "partial" {
		t.Errorf("what was received must still be returned, got %q", res.Content)
	}
}

func TestCompleteStreamTimeoutAndCancelMidStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	c := newTestClient(srv.URL, 5*time.Second)

	res, err := c.CompleteStream(context.Background(), "t", CallOptions{Timeout: 100 * time.Millisecond}, "s", "u", nil)
	if !errors.Is(err, ErrTimeout) || res.Content != "a" {
		t.Fatalf("err=%v content=%q, want ErrTimeout with the partial text", err, res.Content)
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	_, err = c.CompleteStream(ctx, "t", CallOptions{}, "s", "u", nil)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v, want ErrCanceled", err)
	}
}

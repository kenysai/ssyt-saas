// Package sse writes a Server-Sent Events stream from a gin handler: the headers a proxy must not buffer, one
// "data: {json}" frame per event flushed at once, a heartbeat comment so an idle stream is not cut by a proxy,
// a write deadline that replaces the server's fixed WriteTimeout, and a context that ends when the client goes
// away. The frame format is exactly "data: <json>\n\n" (no "event:" line, which gin's c.SSEvent would add), so
// a client reads each frame with one JSON.parse.
package sse

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// DefaultHeartbeat is how often an idle stream gets a ": ping" comment.
	DefaultHeartbeat = 15 * time.Second
	// DefaultWriteTimeout is how long one write (a frame or a ping) may take before the client is given up on.
	DefaultWriteTimeout = 30 * time.Second
)

// Stream is an open event stream. Send and the heartbeat are safe to use from different goroutines.
type Stream struct {
	w            http.ResponseWriter
	rc           *http.ResponseController
	writeTimeout time.Duration

	mu     sync.Mutex
	err    error // the first write failure; every later Send returns it
	ctx    context.Context
	cancel context.CancelFunc

	stopBeat chan struct{}
	beatDone chan struct{}
	once     sync.Once
}

// Option configures Open.
type Option func(*Stream, *time.Duration)

// WithHeartbeat sets the ping interval (0 turns the heartbeat off).
func WithHeartbeat(d time.Duration) Option { return func(_ *Stream, hb *time.Duration) { *hb = d } }

// WithWriteTimeout sets the per-write deadline.
func WithWriteTimeout(d time.Duration) Option {
	return func(s *Stream, _ *time.Duration) { s.writeTimeout = d }
}

// Open sends the response headers and returns the stream. Everything that can fail with a plain JSON error
// (validation, permissions, database reads) must be done before Open: once it returns the status is 200.
// The caller must Close the stream when the handler is done.
func Open(c *gin.Context, opts ...Option) *Stream {
	s := &Stream{w: c.Writer, rc: http.NewResponseController(c.Writer), writeTimeout: DefaultWriteTimeout,
		stopBeat: make(chan struct{}), beatDone: make(chan struct{})}
	heartbeat := DefaultHeartbeat
	for _, o := range opts {
		o(s, &heartbeat)
	}
	s.ctx, s.cancel = context.WithCancel(c.Request.Context())

	h := c.Writer.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no") // nginx: do not hold the frames back
	c.Writer.WriteHeader(http.StatusOK)
	s.flush()

	if heartbeat > 0 {
		go s.beat(heartbeat)
	} else {
		close(s.beatDone)
	}
	return s
}

// Context ends when the client disconnects, when a write fails, or when the request is cancelled. Pass it to
// whatever work the stream reports on, so a closed browser tab stops an AI call.
func (s *Stream) Context() context.Context { return s.ctx }

// Send writes one event as a "data: <json>" frame and flushes it. After the first write failure (the client is
// gone) it does nothing but return that error, and Context is cancelled.
func (s *Stream) Send(event any) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	frame := make([]byte, 0, len(payload)+8)
	frame = append(frame, "data: "...)
	frame = append(frame, payload...)
	frame = append(frame, '\n', '\n')
	return s.write(frame)
}

// Close stops the heartbeat and waits for it; call it (defer) before the handler returns, since the writer
// must not be touched afterwards.
func (s *Stream) Close() {
	s.once.Do(func() {
		close(s.stopBeat)
		<-s.beatDone
		s.cancel()
	})
}

func (s *Stream) beat(every time.Duration) {
	defer close(s.beatDone)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			if s.write([]byte(": ping\n\n")) != nil {
				return
			}
		case <-s.stopBeat:
			return
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Stream) write(frame []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	// The deadline is per write, so a stream may run as long as the work takes while a client that stops
	// reading is still given up on. A writer that cannot take a deadline (a test recorder) just has none.
	if err := s.rc.SetWriteDeadline(time.Now().Add(s.writeTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return s.fail(err)
	}
	if _, err := s.w.Write(frame); err != nil {
		return s.fail(err)
	}
	if err := s.flush(); err != nil {
		return s.fail(err)
	}
	return nil
}

func (s *Stream) flush() error {
	if err := s.rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

func (s *Stream) fail(err error) error {
	s.err = err
	s.cancel()
	return err
}

package audit

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// memSink is an in-memory Sink for tests. fail makes every Write fail; badTag makes a Write fail when the batch
// contains an event whose Action is "poison".
type memSink struct {
	mu      sync.Mutex
	events  []Event
	fail    error
	block   chan struct{} // when non-nil, Write waits for it (or the context)
	batches []int
	calls   int
}

func (m *memSink) Write(ctx context.Context, evs []Event) error {
	m.mu.Lock()
	m.calls++
	fail, block := m.fail, m.block
	m.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if fail != nil {
		return fail
	}
	for _, e := range evs {
		if e.Action == "poison" {
			return errors.New("poison row")
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, evs...)
	m.batches = append(m.batches, len(evs))
	return nil
}

func (m *memSink) all() []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Event(nil), m.events...)
}

func (m *memSink) setFail(err error) {
	m.mu.Lock()
	m.fail = err
	m.mu.Unlock()
}

func fastConfig() Config {
	return Config{FlushInterval: 10 * time.Millisecond, RetryBase: time.Millisecond, SweepInterval: 20 * time.Millisecond,
		WriteWait: 10 * time.Millisecond, SyncTimeout: 200 * time.Millisecond}
}

func readEv(user, path string) Event {
	return Event{OccurredAt: time.Now(), Category: CategoryRead, Action: "list", Outcome: OutcomeSuccess,
		UserID: user, Method: "GET", Route: "/api/x", Path: path, Status: 200, RepeatCount: 1}
}

// logBuf captures what a zap logger writes, as JSON lines.
type logBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func captureLogger() (*zap.Logger, *logBuf) {
	buf := &logBuf{}
	core := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(buf), zap.DebugLevel)
	return zap.New(core), buf
}

package audit

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// Config tunes the recorder. Zero values mean the defaults, so a Config literal that never mentions auditing
// (a test, an old deployment) gets a working recorder.
type Config struct {
	QueueSize     int           // events held in memory (default 10000)
	BatchSize     int           // events per INSERT round trip (200)
	FlushInterval time.Duration // longest an event waits for its batch (500ms)
	RetryBase     time.Duration // first retry delay of a failed batch, then doubled, 3 retries (1s)
	DedupeWindow  time.Duration // identical reads inside it are one row (60s)
	SweepInterval time.Duration // how often closed windows are written (5s)
	SyncTimeout   time.Duration // limit of a synchronous write (2s)
	WriteWait     time.Duration // how long a non-read event waits for room in a full queue (100ms)
	WriteTimeout  time.Duration // limit of one batch write (10s)
}

func (c Config) withDefaults() Config {
	d := func(v *time.Duration, def time.Duration) {
		if *v <= 0 {
			*v = def
		}
	}
	if c.QueueSize <= 0 {
		c.QueueSize = 10000
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 200
	}
	d(&c.FlushInterval, 500*time.Millisecond)
	d(&c.RetryBase, time.Second)
	d(&c.DedupeWindow, 60*time.Second)
	d(&c.SweepInterval, 5*time.Second)
	d(&c.SyncTimeout, 2*time.Second)
	d(&c.WriteWait, 100*time.Millisecond)
	d(&c.WriteTimeout, 10*time.Second)
	return c
}

// Counters are the recorder's health numbers (GET /api/audit/status).
type Counters struct {
	Enqueued      int64 `json:"enqueued"`
	Written       int64 `json:"written"`
	DroppedRead   int64 `json:"dropped_read"`
	FailedBatches int64 `json:"failed_batches"`
	SpilledToLog  int64 `json:"spilled_to_log"`
	QueueDepth    int   `json:"queue_depth"`
}

// Recorder stores events without ever failing or slowing the request that produced them.
//
//   - Record queues an event for the batch writer. It never blocks a read; under pressure (queue over 80%) reads
//     are dropped first and counted. Other events wait up to 100 ms for room, then are written synchronously.
//   - RecordSync writes before returning (sign-ins, security events, exports), with a 2 s limit. If that fails
//     the event goes to the queue for retry, and if the queue is full too it is logged in full, so it is never
//     silently lost.
//   - The worker writes batches of up to 200 every 500 ms, retries a failed batch 3 times with backoff, then
//     writes the events one by one so a single bad row cannot take the others down.
type Recorder struct {
	cfg Config
	log *zap.Logger

	sinkMu sync.RWMutex
	sink   Sink

	queue   chan Event
	flushCh chan chan struct{}

	mu      sync.RWMutex // guards closed against concurrent Record
	closed  bool
	done    chan struct{} // closed by Close: the worker drains and stops
	stopped chan struct{} // closed by the worker when it has stopped

	enqueued, written, droppedRead, failedBatches, spilled atomic.Int64
}

// NewRecorder starts the batch writer.
func NewRecorder(sink Sink, cfg Config, log *zap.Logger) *Recorder {
	if log == nil {
		log = zap.NewNop()
	}
	cfg = cfg.withDefaults()
	r := &Recorder{
		cfg:     cfg,
		log:     log,
		sink:    sink,
		queue:   make(chan Event, cfg.QueueSize),
		flushCh: make(chan chan struct{}),
		done:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	go r.run()
	return r
}

// SwapSink replaces the sink and returns the previous one (test hook: inject a failing database).
func (r *Recorder) SwapSink(s Sink) Sink {
	r.sinkMu.Lock()
	defer r.sinkMu.Unlock()
	old := r.sink
	r.sink = s
	return old
}

func (r *Recorder) sinkWrite(ctx context.Context, events []Event) error {
	r.sinkMu.RLock()
	s := r.sink
	r.sinkMu.RUnlock()
	return s.Write(ctx, events)
}

// Record queues an event for asynchronous writing. It does not fail and does not wait on the database.
func (r *Recorder) Record(ev Event) {
	r.mu.RLock()
	if r.closed {
		r.mu.RUnlock()
		r.writeDirect(ev)
		return
	}
	if ev.Category == CategoryRead {
		defer r.mu.RUnlock()
		if len(r.queue) >= cap(r.queue)*8/10 {
			r.droppedRead.Add(1)
			return
		}
		select {
		case r.queue <- ev:
			r.enqueued.Add(1)
		default:
			r.droppedRead.Add(1)
		}
		return
	}
	select {
	case r.queue <- ev:
		r.enqueued.Add(1)
		r.mu.RUnlock()
		return
	default:
	}
	t := time.NewTimer(r.cfg.WriteWait)
	select {
	case r.queue <- ev:
		t.Stop()
		r.enqueued.Add(1)
		r.mu.RUnlock()
		return
	case <-t.C:
	}
	r.mu.RUnlock()
	r.writeDirect(ev)
}

// RecordSync writes the event before returning. See the type comment for what happens when that fails.
func (r *Recorder) RecordSync(ev Event) {
	ctx, cancel := context.WithTimeout(context.Background(), r.cfg.SyncTimeout)
	err := r.sinkWrite(ctx, []Event{ev})
	cancel()
	if err == nil {
		r.written.Add(1)
		return
	}
	r.failedBatches.Add(1)
	r.log.Warn("audit event: synchronous write failed, queued for retry", zap.Error(err))
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.closed {
		select {
		case r.queue <- ev:
			r.enqueued.Add(1)
			return
		default:
		}
	}
	r.spill(ev, err)
}

// writeDirect is the last resort for an event that found no room in the queue (or arrived after Close).
func (r *Recorder) writeDirect(ev Event) {
	ctx, cancel := context.WithTimeout(context.Background(), r.cfg.SyncTimeout)
	defer cancel()
	if err := r.sinkWrite(ctx, []Event{ev}); err != nil {
		r.failedBatches.Add(1)
		r.spill(ev, err)
		return
	}
	r.written.Add(1)
}

// spill logs an event that could not be stored, in full, so the trail survives in the server log.
func (r *Recorder) spill(ev Event, cause error) {
	r.spilled.Add(1)
	raw, _ := json.Marshal(ev)
	r.log.Error("audit event could not be stored", zap.ByteString("event", raw), zap.Error(cause))
}

// Stats returns the counters.
func (r *Recorder) Stats() Counters {
	return Counters{
		Enqueued:      r.enqueued.Load(),
		Written:       r.written.Load(),
		DroppedRead:   r.droppedRead.Load(),
		FailedBatches: r.failedBatches.Load(),
		SpilledToLog:  r.spilled.Load(),
		QueueDepth:    len(r.queue),
	}
}

// Flush writes everything queued so far and every open de-duplication window, and returns when that is done
// (tests and graceful maintenance; requests never wait on it).
func (r *Recorder) Flush(ctx context.Context) error {
	ack := make(chan struct{})
	select {
	case r.flushCh <- ack:
	case <-r.stopped:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-ack:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close stops accepting queued events, writes everything still queued and open, and stops the worker. Call it
// after the HTTP server has stopped (so every in-flight request has produced its event) and before the
// database pool is closed.
func (r *Recorder) Close(ctx context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.mu.Unlock()
	close(r.done)
	select {
	case <-r.stopped:
		return nil
	case <-ctx.Done():
		return errors.New("audit recorder did not finish flushing in time: " + ctx.Err().Error())
	}
}

// run is the single worker.
func (r *Recorder) run() {
	defer close(r.stopped)
	dd := newDeduper(r.cfg.DedupeWindow)
	pending := make([]Event, 0, r.cfg.BatchSize)
	flushTick := time.NewTicker(r.cfg.FlushInterval)
	sweepTick := time.NewTicker(r.cfg.SweepInterval)
	statTick := time.NewTicker(time.Minute)
	defer flushTick.Stop()
	defer sweepTick.Stop()
	defer statTick.Stop()
	var lastDropped, lastFailed, lastSpilled int64

	write := func() {
		if len(pending) > 0 {
			r.writeBatch(pending)
			pending = pending[:0]
		}
	}
	add := func(ev Event) {
		if dd.eligible(ev) {
			pending = append(pending, dd.add(ev, time.Now())...)
		} else {
			pending = append(pending, ev)
		}
		if len(pending) >= r.cfg.BatchSize {
			write()
		}
	}
	drain := func() {
		for {
			select {
			case ev := <-r.queue:
				add(ev)
			default:
				return
			}
		}
	}

	for {
		select {
		case ev := <-r.queue:
			add(ev)
		case <-flushTick.C:
			write()
		case <-sweepTick.C:
			pending = append(pending, dd.expired(time.Now())...)
			write()
		case ack := <-r.flushCh:
			drain()
			pending = append(pending, dd.all()...)
			write()
			close(ack)
		case <-statTick.C:
			d, f, s := r.droppedRead.Load(), r.failedBatches.Load(), r.spilled.Load()
			if d != lastDropped || f != lastFailed || s != lastSpilled {
				r.log.Warn("audit recorder trouble in the last minute",
					zap.Int64("dropped_read", d-lastDropped), zap.Int64("failed_writes", f-lastFailed),
					zap.Int64("spilled_to_log", s-lastSpilled))
				lastDropped, lastFailed, lastSpilled = d, f, s
			}
		case <-r.done:
			drain()
			pending = append(pending, dd.all()...)
			write()
			return
		}
	}
}

// writeBatch stores a batch: retried with backoff when it fails, then event by event to isolate a bad row.
func (r *Recorder) writeBatch(events []Event) {
	backoff := r.cfg.RetryBase
	var err error
	for attempt := 0; attempt <= 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), r.cfg.WriteTimeout)
		err = r.sinkWrite(ctx, events)
		cancel()
		if err == nil {
			r.written.Add(int64(len(events)))
			return
		}
		r.failedBatches.Add(1)
		if attempt < 3 {
			select {
			case <-time.After(backoff):
			case <-r.done: // shutting down: do not sit out the backoff
			}
			backoff *= 2
		}
	}
	for _, ev := range events {
		ctx, cancel := context.WithTimeout(context.Background(), r.cfg.WriteTimeout)
		e := r.sinkWrite(ctx, []Event{ev})
		cancel()
		if e != nil {
			r.spill(ev, e)
			continue
		}
		r.written.Add(1)
	}
}

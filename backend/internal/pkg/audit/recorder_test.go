package audit

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func flush(t *testing.T, r *Recorder) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Flush(ctx); err != nil {
		t.Fatalf("flush: %v", err)
	}
}

// stallWorker pins the worker inside a write to a blocked sink, so the queue behaves as it would against a
// database that stopped answering.
func stallWorker(t *testing.T, sink *memSink, r *Recorder) {
	t.Helper()
	r.Record(Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "update", Outcome: OutcomeSuccess, UserID: "pin"})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		sink.mu.Lock()
		n := sink.calls
		sink.mu.Unlock()
		if n > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the worker never reached the sink")
}

func TestRecorderMergesIdenticalReads(t *testing.T) {
	sink := &memSink{}
	r := NewRecorder(sink, fastConfig(), nil)
	defer r.Close(context.Background())
	for i := 0; i < 5; i++ {
		r.Record(readEv("u1", "/api/x"))
	}
	r.Record(readEv("u2", "/api/x")) // another user: its own row
	ev := readEv("u1", "/api/x")
	ev.Query = "page=2" // another query: its own row
	r.Record(ev)
	flush(t, r)

	got := map[string]int{}
	for _, e := range sink.all() {
		got[e.UserID+"|"+e.Query] += e.RepeatCount
	}
	if len(sink.all()) != 3 || got["u1|"] != 5 || got["u2|"] != 1 || got["u1|page=2"] != 1 {
		t.Fatalf("want 3 rows (u1 x5, u2, u1 page=2), got %d rows: %v", len(sink.all()), got)
	}
}

func TestRecorderWindowExpiresAndWritesTheRowOnce(t *testing.T) {
	sink := &memSink{}
	cfg := fastConfig()
	cfg.DedupeWindow = 50 * time.Millisecond
	r := NewRecorder(sink, cfg, nil)
	defer r.Close(context.Background())
	r.Record(readEv("u1", "/api/x"))
	r.Record(readEv("u1", "/api/x"))
	deadline := time.Now().Add(3 * time.Second)
	for len(sink.all()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	evs := sink.all()
	if len(evs) != 1 || evs[0].RepeatCount != 2 {
		t.Fatalf("the closed window is written by itself as one row with repeat_count 2, got %+v", evs)
	}
	r.Record(readEv("u1", "/api/x")) // a new window starts
	flush(t, r)
	if len(sink.all()) != 2 {
		t.Fatalf("a read after the window opens a new row, got %d rows", len(sink.all()))
	}
}

func TestRecorderOnlyMergesReadsAndAnonymousRefusals(t *testing.T) {
	sink := &memSink{}
	r := NewRecorder(sink, fastConfig(), nil)
	defer r.Close(context.Background())
	w := Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "update", Outcome: OutcomeSuccess, UserID: "u1", Method: "PUT", Route: "/api/x/:id", Path: "/api/x/1", Status: 200}
	r.Record(w)
	r.Record(w)
	anon := Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "create", Outcome: OutcomeDenied, IP: "1.2.3.4", Method: "POST", Route: "/api/x", Path: "/api/x", Status: 401}
	r.Record(anon)
	r.Record(anon)
	r.Record(anon)
	known := anon
	known.UserID = "u1"
	known.Status = 403
	r.Record(known)
	r.Record(known)
	flush(t, r)
	counts := map[string]int{}
	for _, e := range sink.all() {
		counts[e.Action+"/"+e.UserID+"/"+e.Outcome] += e.RepeatCount
	}
	if len(sink.all()) != 5 {
		t.Fatalf("2 writes + 1 anonymous refusal (x3) + 2 refusals of a known user = 5 rows, got %d: %v", len(sink.all()), counts)
	}
	if counts["create//denied"] != 3 {
		t.Fatalf("anonymous refusals merge: %v", counts)
	}
}

func TestRecordNeverBlocksWhenTheDatabaseStalls(t *testing.T) {
	sink := &memSink{block: make(chan struct{})}
	cfg := fastConfig()
	cfg.QueueSize = 100
	cfg.BatchSize = 1
	r := NewRecorder(sink, cfg, nil)
	defer func() { close(sink.block); r.Close(context.Background()) }()
	stallWorker(t, sink, r)

	start := time.Now()
	for i := 0; i < 10000; i++ {
		ev := readEv("u1", "/api/x")
		ev.Query = "n=" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676%26))
		r.Record(ev)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("10000 Record calls took %v against a stalled database", d)
	}
	st := r.Stats()
	if st.DroppedRead == 0 {
		t.Fatal("reads must be dropped under pressure")
	}
	if st.QueueDepth > 100 {
		t.Fatalf("queue grew beyond its size: %d", st.QueueDepth)
	}
}

func TestReadsAreDroppedBeforeWritesWhenTheQueueIsNearlyFull(t *testing.T) {
	sink := &memSink{block: make(chan struct{})}
	cfg := fastConfig()
	cfg.QueueSize = 100
	cfg.BatchSize = 1
	r := NewRecorder(sink, cfg, nil)
	defer func() { close(sink.block); r.Close(context.Background()) }()
	stallWorker(t, sink, r)
	for i := 0; i < 300; i++ {
		ev := readEv("u1", "/api/x")
		ev.Path = "/api/x/" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		r.Record(ev)
	}
	before := r.Stats().QueueDepth
	r.Record(Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "update", Outcome: OutcomeSuccess, UserID: "u1", Method: "PUT", Route: "/a", Path: "/a"})
	if after := r.Stats().QueueDepth; after != before+1 {
		t.Fatalf("a write still gets in while reads are being dropped (depth %d -> %d)", before, after)
	}
}

func TestWriteEventThatFindsNoRoomIsWrittenDirectlyThenLogged(t *testing.T) {
	sink := &memSink{block: make(chan struct{})}
	log, buf := captureLogger()
	cfg := fastConfig()
	cfg.QueueSize = 1
	cfg.BatchSize = 1
	r := NewRecorder(sink, cfg, log)
	defer func() { close(sink.block); r.Close(context.Background()) }()
	stallWorker(t, sink, r)
	w := Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "update", Outcome: OutcomeSuccess, UserID: "u-spill", Method: "PUT", Route: "/a", Path: "/a"}
	for i := 0; i < 4; i++ {
		r.Record(w)
	}
	st := r.Stats()
	if st.SpilledToLog == 0 || !strings.Contains(buf.String(), "u-spill") {
		t.Fatalf("an event that cannot be stored is logged in full: spilled=%d log=%s", st.SpilledToLog, buf.String())
	}
}

func TestFailedBatchIsRetried(t *testing.T) {
	sink := &memSink{}
	sink.setFail(errors.New("database down"))
	r := NewRecorder(sink, fastConfig(), nil)
	defer r.Close(context.Background())
	r.Record(readEv("u1", "/api/x"))
	var heal atomic.Bool
	go func() {
		for r.Stats().FailedBatches < 2 {
			time.Sleep(time.Millisecond)
		}
		sink.setFail(nil)
		heal.Store(true)
	}()
	flush(t, r)
	deadline := time.Now().Add(3 * time.Second)
	for len(sink.all()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if len(sink.all()) != 1 || r.Stats().FailedBatches < 2 || !heal.Load() {
		t.Fatalf("the batch must be written once the database is back: rows=%d failed=%d", len(sink.all()), r.Stats().FailedBatches)
	}
}

func TestPoisonRowDoesNotTakeTheBatchDown(t *testing.T) {
	sink := &memSink{}
	log, buf := captureLogger()
	r := NewRecorder(sink, fastConfig(), log)
	defer r.Close(context.Background())
	for _, a := range []string{"update", "poison", "create", "delete"} {
		r.Record(Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: a, Outcome: OutcomeSuccess, UserID: "u1", Method: "PUT", Route: "/a", Path: "/a/" + a})
	}
	flush(t, r)
	if len(sink.all()) != 3 {
		t.Fatalf("the three good rows are stored, got %d", len(sink.all()))
	}
	if r.Stats().SpilledToLog != 1 || !strings.Contains(buf.String(), "poison") {
		t.Fatalf("the bad row is logged: %+v %s", r.Stats(), buf.String())
	}
}

func TestSinkAlwaysFailingNeverPanicsOrBlocksCallers(t *testing.T) {
	sink := &memSink{}
	sink.setFail(errors.New("database down"))
	log, buf := captureLogger()
	r := NewRecorder(sink, fastConfig(), log)
	defer r.Close(context.Background())
	done := make(chan struct{})
	go func() {
		for i := 0; i < 50; i++ {
			r.Record(readEv("u1", "/api/x"))
			r.RecordSync(Event{OccurredAt: time.Now(), Category: CategoryAuth, Action: "login", Outcome: OutcomeSuccess, UserID: "u-sync"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("callers were blocked by a failing database")
	}
	flush(t, r)
	st := r.Stats()
	if st.FailedBatches == 0 {
		t.Fatal("failed writes are counted")
	}
	if st.SpilledToLog == 0 || !strings.Contains(buf.String(), "u-sync") {
		t.Fatalf("events that cannot be stored end up in the log: %+v", st)
	}
}

func TestRecordSyncWritesBeforeReturning(t *testing.T) {
	sink := &memSink{}
	r := NewRecorder(sink, fastConfig(), nil)
	defer r.Close(context.Background())
	r.RecordSync(Event{OccurredAt: time.Now(), Category: CategoryAuth, Action: "login", Outcome: OutcomeSuccess, UserID: "u1"})
	if len(sink.all()) != 1 { // no flush
		t.Fatal("a synchronous event is stored when RecordSync returns")
	}
}

func TestRecordSyncFailureFallsBackToTheQueue(t *testing.T) {
	sink := &memSink{}
	sink.setFail(errors.New("down"))
	cfg := fastConfig()
	cfg.FlushInterval = time.Hour // keep the worker from retrying before we heal the sink
	r := NewRecorder(sink, cfg, nil)
	defer r.Close(context.Background())
	r.RecordSync(Event{OccurredAt: time.Now(), Category: CategoryAuth, Action: "login", Outcome: OutcomeSuccess, UserID: "u1"})
	if r.Stats().QueueDepth != 1 {
		t.Fatalf("the failed event is queued for retry: %+v", r.Stats())
	}
	sink.setFail(nil)
	flush(t, r)
	if len(sink.all()) != 1 {
		t.Fatalf("it is stored once the database is back, got %d", len(sink.all()))
	}
}

func TestCloseDrainsEverything(t *testing.T) {
	sink := &memSink{}
	cfg := fastConfig()
	cfg.FlushInterval = time.Hour
	r := NewRecorder(sink, cfg, nil)
	for i := 0; i < 500; i++ {
		ev := readEv("u1", "/api/x")
		ev.Path = "/api/x/" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676))
		r.Record(ev)
	}
	r.Record(readEv("u2", "/dup"))
	r.Record(readEv("u2", "/dup"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(sink.all()); n != 501 {
		t.Fatalf("every queued event and the open de-duplication window are written on Close, got %d", n)
	}
	// after Close nothing is lost either: the event is written directly
	r.Record(Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "update", Outcome: OutcomeSuccess, UserID: "late"})
	if n := len(sink.all()); n != 502 {
		t.Fatalf("an event after Close is written directly, got %d", n)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatalf("Close twice is fine: %v", err)
	}
}

func TestBatchesAreBounded(t *testing.T) {
	sink := &memSink{}
	cfg := fastConfig()
	cfg.FlushInterval = time.Hour
	r := NewRecorder(sink, cfg, nil)
	defer r.Close(context.Background())
	for i := 0; i < 450; i++ {
		r.Record(Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "update", Outcome: OutcomeSuccess, UserID: "u"})
	}
	flush(t, r)
	sink.mu.Lock()
	defer sink.mu.Unlock()
	for _, n := range sink.batches {
		if n > 200 {
			t.Fatalf("batch of %d exceeds 200", n)
		}
	}
}

func TestNormalizeRetention(t *testing.T) {
	cases := []struct {
		in, want int
		clamped  bool
	}{{0, 365, false}, {-5, 365, false}, {90, 180, true}, {179, 180, true}, {180, 180, false}, {730, 730, false}}
	for _, c := range cases {
		if got, cl := NormalizeRetention(c.in); got != c.want || cl != c.clamped {
			t.Errorf("NormalizeRetention(%d) = %d,%v want %d,%v", c.in, got, cl, c.want, c.clamped)
		}
	}
}

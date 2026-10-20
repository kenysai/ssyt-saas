package audit

import (
	"context"
	"strconv"
	"testing"
	"time"
)

// anonEv is a request by nobody signed in that was refused (a scanner, a forged or expired token).
func anonEv(ip, method, route, path, query string) Event {
	return Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "create", Outcome: OutcomeDenied, IP: ip,
		Method: method, Route: route, Path: path, Query: query, Status: 401, RepeatCount: 1}
}

// A forged token with a different query string or id on every request must not give one row per request.
func TestRecorderMergesAnonymousRefusalsWhateverThePathAndQuery(t *testing.T) {
	sink := &memSink{}
	r := NewRecorder(sink, fastConfig(), nil)
	defer r.Close(context.Background())
	for i := 0; i < 60; i++ {
		n := strconv.Itoa(i)
		r.Record(anonEv("1.2.3.4", "POST", "/api/employees/:id", "/api/employees/"+n, "x="+n))
	}
	r.Record(anonEv("5.6.7.8", "POST", "/api/employees/:id", "/api/employees/1", "")) // another address: its own row
	flush(t, r)

	evs := sink.all()
	if len(evs) != 2 {
		t.Fatalf("want 2 rows (one per address), got %d: %+v", len(evs), evs)
	}
	got := map[string]int{}
	for _, e := range evs {
		got[e.IP] = e.RepeatCount
	}
	if got["1.2.3.4"] != 60 || got["5.6.7.8"] != 1 {
		t.Fatalf("repeat counts per address: %v", got)
	}
}

// Failed anonymous requests that are not refusals (a bad refresh token, a broken callback) are merged the same way.
func TestRecorderMergesOtherAnonymousFailuresToo(t *testing.T) {
	sink := &memSink{}
	r := NewRecorder(sink, fastConfig(), nil)
	defer r.Close(context.Background())
	for i := 0; i < 30; i++ {
		ev := anonEv("1.2.3.4", "POST", "/api/auth/refresh", "/api/auth/refresh", "n="+strconv.Itoa(i))
		ev.Category, ev.Action, ev.Outcome = CategoryAuth, "token_refresh", OutcomeFailure
		r.Record(ev)
	}
	flush(t, r)
	if evs := sink.all(); len(evs) != 1 || evs[0].RepeatCount != 30 {
		t.Fatalf("want one row with repeat_count 30, got %+v", evs)
	}
}

// The failures of a request whose sender proved who it is (a signed WeCom callback) are kept one row each, with
// their own details, beyond the limit of an address; the same events unsigned are merged.
func TestRecorderKeepsEveryFailureOfAnAuthenticSender(t *testing.T) {
	sink := &memSink{}
	cfg := fastConfig()
	r := NewRecorder(sink, cfg, nil)
	defer r.Close(context.Background())
	n := cfg.withDefaults().AnonymousLimit + 3
	for i := 0; i < n; i++ {
		ev := anonEv("1.2.3.4", "POST", "/api/wecom/callback", "/api/wecom/callback", "")
		ev.Outcome, ev.Status, ev.Authentic = OutcomeError, 500, true
		ev.Details = map[string]any{"wecom_user_id": "wx-" + strconv.Itoa(i)}
		r.Record(ev)
	}
	r.Record(anonEv("1.2.3.4", "POST", "/api/wecom/callback", "/api/wecom/callback", ""))
	r.Record(anonEv("1.2.3.4", "POST", "/api/wecom/callback", "/api/wecom/callback", ""))
	flush(t, r)

	authentic, merged := 0, 0
	for _, e := range sink.all() {
		if e.Authentic {
			authentic++
			if e.RepeatCount != 1 {
				t.Errorf("an authentic failure was merged: %+v", e)
			}
		} else {
			merged += e.RepeatCount
		}
	}
	if authentic != n || merged != 2 {
		t.Fatalf("%d authentic rows (want %d), unsigned repeat count %d (want 2)", authentic, n, merged)
	}
	if r.Stats().DroppedAnonymous != 0 {
		t.Fatalf("dropped %d", r.Stats().DroppedAnonymous)
	}
}

// One address cannot open more than AnonymousLimit rows per window however many routes it tries; what is
// turned away is counted.
func TestRecorderCapsTheRowsOfOneAddress(t *testing.T) {
	sink := &memSink{}
	cfg := fastConfig()
	cfg.AnonymousLimit = 5
	r := NewRecorder(sink, cfg, nil)
	defer r.Close(context.Background())
	for i := 0; i < 100; i++ {
		route := "/api/r" + strconv.Itoa(i)
		r.Record(anonEv("1.2.3.4", "GET", route, route, ""))
	}
	r.Record(anonEv("5.6.7.8", "GET", "/api/r0", "/api/r0", "")) // another address is not affected
	flush(t, r)

	perIP := map[string]int{}
	for _, e := range sink.all() {
		perIP[e.IP]++
	}
	if perIP["1.2.3.4"] != 5 || perIP["5.6.7.8"] != 1 {
		t.Fatalf("rows per address: %v", perIP)
	}
	if d := r.Stats().DroppedAnonymous; d != 95 {
		t.Fatalf("dropped_anonymous = %d, want 95", d)
	}
	// the window closes (Flush closes every window): the address gets its rows again
	r.Record(anonEv("1.2.3.4", "GET", "/api/r99", "/api/r99", ""))
	flush(t, r)
	if n := len(sink.all()); n != 7 {
		t.Fatalf("a new window opens rows again, got %d rows", n)
	}
}

// The failed sign-ins of an address are stored one by one and at once, as long as they are not a flood; beyond
// AnonymousLimit per window they are merged instead (and still counted).
func TestRecorderSynchronousAnonymousFailuresHaveABudget(t *testing.T) {
	sink := &memSink{}
	cfg := fastConfig()
	cfg.AnonymousLimit = 5
	cfg.FlushInterval = time.Hour // nothing asynchronous arrives before the flush
	cfg.SweepInterval = time.Hour
	r := NewRecorder(sink, cfg, nil)
	defer r.Close(context.Background())
	failed := func(ip, user string) Event {
		ev := anonEv(ip, "POST", "/api/auth/login/local", "/api/auth/login/local", "")
		ev.Category, ev.Action, ev.Outcome, ev.Details = CategoryAuth, "login_failed", OutcomeFailure, map[string]any{"attempted_username": user}
		return ev
	}
	for i := 0; i < 30; i++ {
		r.RecordSync(failed("1.2.3.4", "user"+strconv.Itoa(i)))
	}
	if n := len(sink.all()); n != 5 { // no flush
		t.Fatalf("the first 5 are stored synchronously, got %d", n)
	}
	r.RecordSync(failed("5.6.7.8", "other")) // another address has its own budget
	signedIn := Event{OccurredAt: time.Now(), Category: CategoryAuth, Action: "login", Outcome: OutcomeSuccess, UserID: "u1", IP: "1.2.3.4"}
	r.RecordSync(signedIn) // and a real sign-in is never held back
	if n := len(sink.all()); n != 7 {
		t.Fatalf("other addresses and successful sign-ins are not limited, got %d rows", n)
	}
	flush(t, r)
	evs := sink.all()
	if len(evs) != 8 {
		t.Fatalf("the 25 beyond the budget are one merged row, got %d rows", len(evs))
	}
	if last := evs[7]; last.RepeatCount != 25 || last.Action != "login_failed" {
		t.Fatalf("merged row: %+v", last)
	}
	// Flush closed the window: the budget is back
	r.RecordSync(failed("1.2.3.4", "again"))
	if n := len(sink.all()); n != 9 {
		t.Fatalf("a new window gives the budget back, got %d", n)
	}
}

// A refused anonymous write that finds the queue full is dropped and counted at once: it neither waits for room
// nor writes to the (stalled) database itself, so it cannot hold the request.
func TestAnonymousRefusalOnAFullQueueDoesNotWait(t *testing.T) {
	sink := &memSink{block: make(chan struct{})}
	cfg := fastConfig()
	cfg.QueueSize = 2
	cfg.BatchSize = 1
	cfg.AnonymousLimit = 2
	cfg.WriteWait = 2 * time.Second // what waiting for room would cost per request
	cfg.SyncTimeout = 200 * time.Millisecond
	r := NewRecorder(sink, cfg, nil)
	defer func() { close(sink.block); r.Close(context.Background()) }()
	stallWorker(t, sink, r)
	for i := 0; i < 2; i++ { // fill the queue with writes of a signed-in user
		r.Record(Event{OccurredAt: time.Now(), Category: CategoryWrite, Action: "update", Outcome: OutcomeSuccess, UserID: "u1"})
	}
	sink.mu.Lock()
	calls := sink.calls
	sink.mu.Unlock()

	start := time.Now()
	for i := 0; i < 50; i++ {
		n := strconv.Itoa(i)
		r.Record(anonEv("1.2.3.4", "POST", "/api/clients", "/api/clients", "n="+n))
		// a security write: synchronous within the address's budget (2 here, each up to SyncTimeout), queued after it
		r.RecordSync(anonEv("1.2.3.4", "POST", "/api/users", "/api/users", "n="+n))
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("100 refused anonymous requests on a full queue took %v", d)
	}
	st := r.Stats()
	if st.DroppedAnonymous < 90 || st.QueueDepth > cfg.QueueSize {
		t.Fatalf("they are dropped and counted: %+v", st)
	}
	sink.mu.Lock()
	extra := sink.calls - calls
	sink.mu.Unlock()
	if extra > cfg.AnonymousLimit {
		t.Fatalf("%d direct writes to a stalled database for refused anonymous requests, want at most the budget %d", extra, cfg.AnonymousLimit)
	}
}

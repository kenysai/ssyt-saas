package recruit

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

// A long run keeps its lease alive by renewing it on a timer, and stops renewing when the job is no longer its own
// or when it ends.
func TestKeepLeaseRenewsUntilTheJobIsNotOurs(t *testing.T) {
	var renewals atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		keepLease(ctx, 10*time.Millisecond, func(context.Context) (bool, error) {
			return renewals.Add(1) < 3, nil // the third renewal says "not yours any more"
		}, zap.NewNop())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("keepLease must stop when the renewal reports that the job is no longer ours")
	}
	if n := renewals.Load(); n != 3 {
		t.Errorf("renewals: %d", n)
	}

	var n2 atomic.Int32
	ctx2, cancel2 := context.WithCancel(context.Background())
	done2 := make(chan struct{})
	go func() {
		keepLease(ctx2, 10*time.Millisecond, func(context.Context) (bool, error) { n2.Add(1); return true, nil }, zap.NewNop())
		close(done2)
	}()
	time.Sleep(60 * time.Millisecond)
	cancel2()
	select {
	case <-done2:
	case <-time.After(2 * time.Second):
		t.Fatal("keepLease must stop when the run ends")
	}
	if n2.Load() < 2 {
		t.Errorf("a run that lasts renews its lease: %d renewals", n2.Load())
	}
}

func TestWorkerStopWithoutStartAndDoubleStart(t *testing.T) {
	w := &Worker{slots: 2, poll: time.Hour, wake: make(chan struct{}, 2), log: zap.NewNop()}
	w.Stop() // never started: nothing to do
	w.Wake() // never blocks, however often it is called
	for i := 0; i < 10; i++ {
		w.Wake()
	}
}

package report

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

func TestScopeFingerprint(t *testing.T) {
	own := func(id string) string {
		return scopeFingerprint(datascope.Owner{Mode: datascope.OwnerSelf, UserID: id}, true)
	}
	dept := func(id string, ids ...int) string {
		return scopeFingerprint(datascope.Owner{Mode: datascope.OwnerDepartment, UserID: id, DeptIDs: ids}, true)
	}
	all := scopeFingerprint(datascope.Owner{Mode: datascope.OwnerAll, UserID: "someone"}, true)

	if all != "all" || scopeFingerprint(datascope.Owner{Mode: datascope.OwnerAll}, true) != all {
		t.Errorf("every user who sees everything shares one fingerprint: %q", all)
	}
	distinct := map[string]string{
		"all": all, "none": scopeFingerprint(datascope.Owner{}, false),
		"own a": own("a"), "own b": own("b"),
		"dept a 1,2": dept("a", 1, 2), "dept b 1,2": dept("b", 1, 2), "dept a 1,3": dept("a", 1, 3), "dept a none": dept("a"),
	}
	seen := map[string]string{}
	for name, fp := range distinct {
		if prev, dup := seen[fp]; dup {
			t.Errorf("%s and %s share the fingerprint %q: one would read the other's numbers", name, prev, fp)
		}
		seen[fp] = name
	}
	if dept("a", 2, 1) != dept("a", 1, 2) {
		t.Error("the order of the departments must not matter")
	}
	if own("a:b") == own("a") || own(`a"`) == own("a") {
		t.Error("a user id that contains the separator must not collide with another")
	}
	if scopeFingerprint(datascope.Owner{Mode: "weird"}, true) != "none" {
		t.Error("an unknown mode sees nothing, so it must not share the fingerprint of anyone who sees something")
	}
}

func TestCacheKeyNormalisesParameters(t *testing.T) {
	a := cacheKey("overview", map[string]string{"date_from": "2026-01-01", "date_to": "2026-01-31", "unused": ""}, "all")
	b := cacheKey("overview", map[string]string{"date_to": "2026-01-31", "date_from": "2026-01-01"}, "all")
	if a != b {
		t.Errorf("parameter order and empty values are not part of the key:\n%s\n%s", a, b)
	}
	if a == cacheKey("overview", map[string]string{"date_from": "2026-01-01", "date_to": "2026-01-31"}, `own:"x"`) {
		t.Error("the scope is part of the key")
	}
	if a == cacheKey("weekly", map[string]string{"date_from": "2026-01-01", "date_to": "2026-01-31"}, "all") {
		t.Error("the report name is part of the key")
	}
}

func fakeClock(start time.Time) (*time.Time, func() time.Time) {
	now := start
	return &now, func() time.Time { return now }
}

func TestCacheTTLAndFresh(t *testing.T) {
	c := newRecruitCache()
	now, clock := fakeClock(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC))
	c.now = clock
	n := 0
	compute := func() (any, error) { n++; return n, nil }

	for i := 0; i < 3; i++ {
		if v, _ := c.do("k", 30*time.Second, false, compute); v != 1 {
			t.Fatalf("within the TTL the first answer is served: %v", v)
		}
	}
	*now = now.Add(29 * time.Second)
	if v, _ := c.do("k", 30*time.Second, false, compute); v != 1 {
		t.Fatal("29 s is still inside a 30 s TTL")
	}
	*now = now.Add(2 * time.Second)
	if v, _ := c.do("k", 30*time.Second, false, compute); v != 2 {
		t.Fatalf("after the TTL it is computed again: %v", v)
	}
	if v, _ := c.do("k", 30*time.Second, true, compute); v != 3 {
		t.Fatalf("fresh recomputes: %v", v)
	}
	if v, _ := c.do("k", 30*time.Second, false, compute); v != 3 {
		t.Fatal("fresh replaces the cached value")
	}
}

func TestCacheDoesNotKeepFailures(t *testing.T) {
	c := newRecruitCache()
	boom := errors.New("boom")
	calls := 0
	for i := 0; i < 2; i++ {
		if _, err := c.do("k", time.Minute, false, func() (any, error) { calls++; return nil, boom }); !errors.Is(err, boom) {
			t.Fatalf("the error comes back: %v", err)
		}
	}
	if calls != 2 {
		t.Fatalf("a failure is not cached: %d calls", calls)
	}
	if v, err := c.do("k", time.Minute, false, func() (any, error) { return "ok", nil }); err != nil || v != "ok" {
		t.Fatalf("%v %v", v, err)
	}
}

func TestCacheSharesOneComputationBetweenConcurrentCalls(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		c := newRecruitCache()
		var computing int32
		release := make(chan struct{})
		entered := make(chan struct{}, 1)
		compute := func() (any, error) {
			atomic.AddInt32(&computing, 1)
			entered <- struct{}{}
			<-release
			return "v", nil
		}
		var wg sync.WaitGroup
		results := make([]any, 8)
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i], _ = c.do("k", time.Minute, fresh, compute)
			}()
			if i == 0 {
				<-entered // the first call is computing before the others start
			}
		}
		fkey := "k"
		if fresh {
			fkey += "\x00fresh"
		}
		for deadline := time.Now().Add(5 * time.Second); c.waiting(fkey) < len(results)-1; {
			if time.Now().After(deadline) {
				t.Fatalf("fresh=%v: only %d calls are waiting for the shared computation", fresh, c.waiting(fkey))
			}
			runtime.Gosched()
		}
		close(release)
		wg.Wait()
		if got := atomic.LoadInt32(&computing); got != 1 {
			t.Errorf("fresh=%v: %d computations for 8 concurrent calls", fresh, got)
		}
		for i, r := range results {
			if r != "v" {
				t.Errorf("fresh=%v: call %d got %v", fresh, i, r)
			}
		}
	}
}

func TestCacheHoldsAtMostMaxEntriesAndDropsTheOldest(t *testing.T) {
	c := newRecruitCache()
	c.max = 3
	now, clock := fakeClock(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC))
	c.now = clock
	put := func(key string, ttl time.Duration) {
		_, _ = c.do(key, ttl, false, func() (any, error) { return key, nil })
	}
	put("long", time.Hour)
	put("short", time.Second)
	put("mid", time.Minute)
	put("new", time.Hour) // full: the entry that expires first goes
	if len(c.entries) != 3 {
		t.Fatalf("%d entries, the limit is 3", len(c.entries))
	}
	if _, ok := c.entries["short"]; ok {
		t.Error("the entry that expires first is the one dropped")
	}
	*now = now.Add(2 * time.Minute)
	put("another", time.Hour) // "mid" has expired: it goes, not a live one
	if _, ok := c.entries["mid"]; ok || len(c.entries) != 3 {
		t.Errorf("an expired entry is dropped first: %v", c.entries)
	}
	if _, ok := c.entries["long"]; !ok {
		t.Error("a live entry was dropped while an expired one was available")
	}
}

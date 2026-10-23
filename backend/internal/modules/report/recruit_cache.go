package report

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

// The recruitment reports keep their answers in this process for a short time (the TTLs below). The production
// backend runs one instance, so there is no shared cache; nothing invalidates it on a write, so a number can
// lag its data by at most the TTL, and "refresh" (fresh=1) recomputes and replaces the entry.
//
// The key carries the data scope of the request: the same report is a different set of numbers for an
// administrator, for a department manager and for a recruiter who sees only what they entered. A key without it
// would let one of them read the numbers cached by another (see scopeFingerprint and recruit_cache_test.go).

// The time each report is kept.
const (
	ttlOverview  = 30 * time.Second
	ttlHRPerf    = 30 * time.Second
	ttlFunnelCds = 30 * time.Second
	ttlDaily     = 60 * time.Second
	ttlAnalysis  = 60 * time.Second
	ttlWeekly    = 120 * time.Second
	ttlMonthly   = 300 * time.Second

	cacheMaxEntries = 500
)

type cacheEntry struct {
	val     any
	expires time.Time
}

// flight is a computation in progress that requests for the same key wait for instead of repeating it.
type flight struct {
	done    chan struct{}
	val     any
	err     error
	waiters int // calls waiting for this computation (the tests wait for them)
}

type recruitCache struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
	flights map[string]*flight
	max     int
	now     func() time.Time
}

func newRecruitCache() *recruitCache {
	return &recruitCache{entries: map[string]cacheEntry{}, flights: map[string]*flight{}, max: cacheMaxEntries, now: time.Now}
}

// waiting is the number of calls waiting for the computation of the key that is in progress.
func (c *recruitCache) waiting(fkey string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f, ok := c.flights[fkey]; ok {
		return f.waiters
	}
	return 0
}

// clear forgets everything (tests; nothing else needs it).
func (c *recruitCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]cacheEntry{}
}

// do returns the cached value of key, or computes it. Concurrent calls for the same key share one computation. With
// fresh the cache is not read: the value is computed (sharing a computation of another fresh call) and replaces the
// entry. A failed computation is not cached.
func (c *recruitCache) do(key string, ttl time.Duration, fresh bool, compute func() (any, error)) (any, error) {
	c.mu.Lock()
	if !fresh {
		if e, ok := c.entries[key]; ok && e.expires.After(c.now()) {
			c.mu.Unlock()
			return e.val, nil
		}
	}
	fkey := key
	if fresh {
		fkey += "\x00fresh"
	}
	if f, ok := c.flights[fkey]; ok {
		f.waiters++
		c.mu.Unlock()
		<-f.done
		return f.val, f.err
	}
	f := &flight{done: make(chan struct{})}
	c.flights[fkey] = f
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.flights, fkey)
		if f.err == nil && f.val != nil {
			c.store(key, f.val, ttl)
		}
		c.mu.Unlock()
		close(f.done)
	}()
	f.err = errComputePanicked // replaced unless compute panics
	f.val, f.err = compute()
	return f.val, f.err
}

var errComputePanicked = fmt.Errorf("report computation did not finish")

// store keeps a value; the caller holds the lock. A full cache first drops what has expired, then what expires
// first.
func (c *recruitCache) store(key string, val any, ttl time.Duration) {
	now := c.now()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.max {
		for k, e := range c.entries {
			if !e.expires.After(now) {
				delete(c.entries, k)
			}
		}
		for len(c.entries) >= c.max {
			oldest, first := "", time.Time{}
			for k, e := range c.entries {
				if first.IsZero() || e.expires.Before(first) {
					oldest, first = k, e.expires
				}
			}
			delete(c.entries, oldest)
		}
	}
	c.entries[key] = cacheEntry{val: val, expires: now.Add(ttl)}
}

// cacheKey is the report's name, its parameters (sorted, empty ones left out) and the scope fingerprint.
func cacheKey(name string, params map[string]string, fingerprint string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(name)
	for _, k := range keys {
		b.WriteString("|" + k + "=" + params[k])
	}
	b.WriteString("|scope=" + fingerprint)
	return b.String()
}

// scopeFingerprint names who the numbers are for. An administrator or a role that sees every candidate shares the
// "all" entries; a recruiter who sees what they entered is "own" plus their id; a department scope is the
// departments (sorted) plus the id, because the condition is "entered by me, or by someone in my departments":
// two people of one department have different candidates of their own. A request with no scope at all (it would
// see nothing) gets its own fingerprint, never "all".
func scopeFingerprint(o datascope.Owner, ok bool) string {
	if !ok {
		return "none"
	}
	switch o.Mode {
	case datascope.OwnerAll:
		return "all"
	case datascope.OwnerSelf:
		return "own:" + strconv.Quote(o.UserID)
	case datascope.OwnerDepartment:
		ids := append([]int(nil), o.DeptIDs...)
		sort.Ints(ids)
		sum := sha256.Sum256([]byte(fmt.Sprint(ids)))
		return "dept:" + strconv.Quote(o.UserID) + ":" + hex.EncodeToString(sum[:8])
	}
	return "none"
}

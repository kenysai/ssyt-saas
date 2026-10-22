package recruit

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// The per-address limit is a convenience on top of the per-offer lock: when Redis is not there it must let
// everyone through (and not hang or panic), not turn the public page off.
func TestFailureLimiterFailsOpen(t *testing.T) {
	ctx := context.Background()
	for name, l := range map[string]*redisFailureLimiter{
		"no client":   {rc: nil},
		"unreachable": {rc: redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})},
	} {
		start := time.Now()
		if l.Blocked(ctx, "203.0.113.1") {
			t.Errorf("%s: an address was blocked without a counter", name)
		}
		l.Fail(ctx, "203.0.113.1") // must not panic
		if l.Blocked(ctx, "203.0.113.1") {
			t.Errorf("%s: blocked after a failure that could not be counted", name)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: took %v", name, d)
		}
	}
}

func TestFailureLimiterKeyIsUnderTheTestResetPrefix(t *testing.T) {
	// the integration harness clears ratelimit:* between tests; a counter outside it would leak from one test to the next
	if got := (&redisFailureLimiter{}).key("1.2.3.4"); got != "ratelimit:offer-link-fail:1.2.3.4" {
		t.Fatalf("key: %s", got)
	}
}

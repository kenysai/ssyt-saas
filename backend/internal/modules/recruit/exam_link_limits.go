package recruit

import (
	"context"
	"encoding/hex"
	"time"

	"github.com/redis/go-redis/v9"
)

// The limits of the public answer link. A room full of candidates shares one outgoing address, and every browser saves
// every 15 seconds, so the per-address limits are wide: they only stop scanners and floods. The narrow limit is per
// link, on the hash of the token (its first 16 bytes, in hex: the key never holds the token). Redis is a convenience:
// when it does not answer nothing is counted and nobody is blocked; the exam's own state machine is the guarantee.
// All keys start with "ratelimit:" (the test harness clears them between tests).

const (
	// per client address and minute
	examViewPerIP   = 60
	examStartPerIP  = 30
	examSavePerIP   = 300
	examSubmitPerIP = 30
	// per link and minute
	examViewPerToken   = 20
	examStartPerToken  = 6
	examSavePerToken   = 12
	examSubmitPerToken = 6

	// links that do not exist, per client address and hour, over all links
	examInvalidPerHour = 30
	examFailureWindow  = time.Hour
	examFailurePrefix  = "ratelimit:exam-link-fail:"
	examTokenPrefix    = "ratelimit:exam-token:"
)

var examTokenLimits = map[string]int{
	linkKindView: examViewPerToken, linkKindStart: examStartPerToken, linkKindSave: examSavePerToken, linkKindSubmit: examSubmitPerToken,
}

// redisExamGuard counts the requests of one link.
type redisExamGuard struct{ rc *redis.Client }

// Allow counts the request in the minute's window of the link and says whether it is within the limit.
func (g *redisExamGuard) Allow(ctx context.Context, kind string, hash []byte) bool {
	if g == nil || g.rc == nil || len(hash) < 16 {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	key := examTokenPrefix + kind + ":" + hex.EncodeToString(hash[:16])
	n, err := failScript.Run(ctx, g.rc, []string{key}, int64(time.Minute/time.Millisecond)).Int64()
	if err != nil {
		return true
	}
	return n <= int64(examTokenLimits[kind])
}

// redisExamFailures counts the links a client address asked for that do not exist.
type redisExamFailures struct{ rc *redis.Client }

func (l *redisExamFailures) key(ip string) string { return examFailurePrefix + ip }

// Blocked says that the address has used up its misses.
func (l *redisExamFailures) Blocked(ctx context.Context, ip string) bool {
	if l == nil || l.rc == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	n, err := l.rc.Get(ctx, l.key(ip)).Int64()
	if err != nil { // redis.Nil: no misses yet; anything else: Redis is down, do not block
		return false
	}
	return n >= examInvalidPerHour
}

// Fail records one miss.
func (l *redisExamFailures) Fail(ctx context.Context, ip string) {
	if l == nil || l.rc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	failScript.Run(ctx, l.rc, []string{l.key(ip)}, int64(examFailureWindow/time.Millisecond))
}

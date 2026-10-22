package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func rateLimitedRouter(rc *redis.Client, max int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", RateLimitByIP(rc, "unit-test", max, time.Minute), func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func get(r *gin.Engine) int {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "192.0.2.77:1234"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

// Redis down (or not configured) must not block a public endpoint.
func TestRateLimitFailsOpen(t *testing.T) {
	for name, rc := range map[string]*redis.Client{
		"no client":   nil,
		"unreachable": redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1}),
	} {
		if code := get(rateLimitedRouter(rc, 1)); code != http.StatusOK {
			t.Errorf("%s: %d, want 200", name, code)
		}
		if code := get(rateLimitedRouter(rc, 1)); code != http.StatusOK {
			t.Errorf("%s: second request %d, want 200", name, code)
		}
	}
}

// The counter always has an expiry: one left without (a crash between the count and its EXPIRE, in the old two-call
// version) used to block its address for good; the next request gives it one.
// (Redis DB 15: no test slot uses it, and the harness flushes only its own.)
func TestRateLimitGivesACounterWithoutExpiryOne(t *testing.T) {
	rc := redis.NewClient(&redis.Options{Addr: "localhost:6379", DB: 15, DialTimeout: time.Second})
	if err := rc.Ping(t.Context()).Err(); err != nil {
		t.Skipf("no Redis: %v", err)
	}
	defer rc.Close()
	const key = "ratelimit:unit-test:192.0.2.77"
	rc.Del(t.Context(), key)
	t.Cleanup(func() { rc.Del(t.Context(), key) })
	r := rateLimitedRouter(rc, 3)

	if get(r) != 200 {
		t.Fatal("first request refused")
	}
	if ttl := rc.PTTL(t.Context(), key).Val(); ttl <= 0 {
		t.Fatalf("the counter has no expiry after the first request: %v", ttl)
	}

	rc.Set(t.Context(), key, 3, 0) // a counter at the limit, with no expiry
	if code := get(r); code != http.StatusTooManyRequests {
		t.Fatalf("at the limit: %d, want 429", code)
	}
	if ttl := rc.PTTL(t.Context(), key).Val(); ttl <= 0 {
		t.Fatalf("a counter without expiry was not given one: %v", ttl)
	}
}

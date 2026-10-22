package middleware

import (
	"context"
	"fmt"
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// rateLimitScript counts and sets the expiry in one step, so that a crash between the two cannot leave a counter
// without an expiry, which would block its address for good. A counter that has no expiry (left by an older
// version, or by a crash) is given one by its next request.
var rateLimitScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 or redis.call('PTTL', KEYS[1]) < 0 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return n`)

// RateLimitByIP limits requests per client IP to maxRequests within window,
// using a Redis fixed-window counter keyed by keyPrefix+IP. Intended for
// public (unauthenticated) token-based endpoints such as offer/interview
// self-service links, where per-user auth-based limiting isn't available.
func RateLimitByIP(client *redis.Client, keyPrefix string, maxRequests int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if client == nil {
			// No Redis available (e.g. dev fallback) - fail open rather than
			// blocking public endpoints entirely.
			c.Next()
			return
		}

		key := fmt.Sprintf("ratelimit:%s:%s", keyPrefix, c.ClientIP())

		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		count, err := rateLimitScript.Run(ctx, client, []string{key}, window.Milliseconds()).Int64()
		if err != nil {
			// Redis unavailable mid-request - fail open.
			c.Next()
			return
		}

		if count > int64(maxRequests) {
			response.Error(c, apperrors.TooManyRequests)
			c.Abort()
			return
		}

		c.Next()
	}
}

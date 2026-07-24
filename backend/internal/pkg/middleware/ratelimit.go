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

		count, err := client.Incr(ctx, key).Result()
		if err != nil {
			// Redis unavailable mid-request - fail open.
			c.Next()
			return
		}
		if count == 1 {
			client.Expire(ctx, key, window)
		}

		if count > int64(maxRequests) {
			response.Error(c, apperrors.New(apperrors.ErrTooManyReq, "too many requests, please try again later"))
			c.Abort()
			return
		}

		c.Next()
	}
}

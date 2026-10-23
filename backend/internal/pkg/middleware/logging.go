package middleware

import (
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// loggedPath is the path of the request for the log: the route with its parameters filled in, except the secret ones
// (a link's :token is "[redacted]": a token in the application log would make the hash that is stored in its place
// pointless). A request no route matched is logged as it came, except under the prefixes whose address is a
// credential: there everything after the prefix is "[redacted]" (a token typed with an extra segment or sent with
// the wrong method matches no route and would otherwise be logged in full).
func loggedPath(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		path, _ := audit.RedactPath(route, c.Params)
		return path
	}
	return redactUnmatched(c.Request.URL.Path)
}

// tokenPathPrefixes are the route groups whose :token segment is a credential.
var tokenPathPrefixes = []string{"/api/offer-link/", "/api/interview-feedback/", "/api/exam-link/"}

func redactUnmatched(path string) string {
	for _, prefix := range tokenPathPrefixes {
		if len(path) > len(prefix) && strings.EqualFold(path[:len(prefix)], prefix) {
			return path[:len(prefix)] + "[redacted]"
		}
	}
	return path
}

func Logging(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		method := c.Request.Method

		c.Next()

		path := loggedPath(c)

		latency := time.Since(start)
		status := c.Writer.Status()

		if status >= 400 {
			log.Warn("Request completed with error",
				zap.String("method", method),
				zap.String("path", path),
				zap.Int("status", status),
				zap.Duration("latency", latency),
			)
		} else {
			log.Info("Request completed",
				zap.String("method", method),
				zap.String("path", path),
				zap.Int("status", status),
				zap.Duration("latency", latency),
			)
		}
	}
}
package middleware

import (
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// loggedPath is the path of the request for the log: the route with its parameters filled in, except the secret ones
// (a link's :token is "[redacted]": a token in the application log would make the hash that is stored in its place
// pointless). A request no route matched is logged as it came.
func loggedPath(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		path, _ := audit.RedactPath(route, c.Params)
		return path
	}
	return c.Request.URL.Path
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
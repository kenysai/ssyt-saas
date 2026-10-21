package middleware

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// UploadLimits is the route-level policy for an upload or a long stream, replacing the server-wide read timeout
// (which is short, for ordinary JSON requests) with what the route needs.
type UploadLimits struct {
	// MaxBytes caps the request body; reading past it fails with *http.MaxBytesError, which the handler maps to
	// its own "too large" answer. A Content-Length that already exceeds it is refused before anything is read.
	MaxBytes int64
	// ReadTimeout is how long the client may take to send the whole request, replacing the server's.
	ReadTimeout time.Duration
	// WriteTimeout is how long the response may take, replacing the server's: it is counted from the request
	// header, so after a slow upload there would be nothing left of it. (A stream sets its own, per frame.)
	WriteTimeout time.Duration
	// TooLarge answers a request whose declared Content-Length exceeds MaxBytes (it must write the response).
	TooLarge func(c *gin.Context)
}

// Handler returns the middleware. The response side needs no change here: sse.Open sets a write deadline
// for every frame.
func (l UploadLimits) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		if l.MaxBytes > 0 && c.Request.ContentLength > l.MaxBytes && l.TooLarge != nil {
			l.TooLarge(c)
			c.Abort()
			return
		}
		rc := http.NewResponseController(c.Writer)
		if l.ReadTimeout > 0 {
			extend(rc.SetReadDeadline, l.ReadTimeout, "read")
		}
		if l.WriteTimeout > 0 {
			extend(rc.SetWriteDeadline, l.WriteTimeout, "write")
		}
		if l.MaxBytes > 0 {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, l.MaxBytes)
		}
		c.Next()
	}
}

// extend moves a deadline; a writer that cannot take one (a test recorder) is left alone, and any other failure
// only means the request proceeds under the server's own deadline.
func extend(set func(time.Time) error, d time.Duration, which string) {
	if err := set(time.Now().Add(d)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		zap.L().Warn("could not extend the deadline of an upload route", zap.String("deadline", which), zap.Error(err))
	}
}

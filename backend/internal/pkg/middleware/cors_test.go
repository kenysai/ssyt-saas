package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func corsRequest(allowed []string, origin string) http.Header {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS(allowed))
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Header()
}

func TestCORSWildcardDoesNotAllowCredentials(t *testing.T) {
	h := corsRequest([]string{"*"}, "https://evil.example")
	if got := h.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("expected literal *, got %q", got)
	}
	if h.Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("wildcard mode must not send Allow-Credentials")
	}
}

func TestCORSAllowlistKeepsCredentials(t *testing.T) {
	h := corsRequest([]string{"https://app.example"}, "https://app.example")
	if got := h.Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Fatalf("expected reflected origin, got %q", got)
	}
	if h.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("expected credentials for allowlisted origin")
	}
}

func TestCORSUnlistedOriginGetsNoHeaders(t *testing.T) {
	h := corsRequest([]string{"https://app.example"}, "https://evil.example")
	if h.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unlisted origin must not be allowed")
	}
}

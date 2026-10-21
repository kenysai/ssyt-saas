package middleware

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func uploadServer(t *testing.T, srv *http.Server, l *UploadLimits) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	handler := func(c *gin.Context) {
		n, err := io.Copy(io.Discard, c.Request.Body)
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			c.String(http.StatusRequestEntityTooLarge, "too large")
		case err != nil:
			c.String(http.StatusBadRequest, "read failed")
		default:
			c.String(http.StatusOK, "read %d", n)
		}
	}
	if l != nil {
		engine.POST("/up", l.Handler(), handler)
	} else {
		engine.POST("/up", handler)
	}
	srv.Handler = engine
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return "http://" + ln.Addr().String() + "/up"
}

// slowBody delivers its bytes over time, like a phone on a bad connection.
type slowBody struct {
	chunks int
	gap    time.Duration
}

func (s *slowBody) Read(p []byte) (int, error) {
	if s.chunks == 0 {
		return 0, io.EOF
	}
	s.chunks--
	time.Sleep(s.gap)
	p[0] = 'x'
	return 1, nil
}

func do(t *testing.T, url string, body io.Reader, contentLength int64) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, body)
	req.ContentLength = contentLength
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestUploadLimitsExtendTheServersReadTimeout(t *testing.T) {
	// 6 bytes arriving over ~300ms: the server's 100ms ReadTimeout would cut it
	plain := uploadServer(t, &http.Server{ReadTimeout: 100 * time.Millisecond}, nil)
	if code, _ := do(t, plain, &slowBody{chunks: 6, gap: 50 * time.Millisecond}, -1); code == http.StatusOK {
		t.Fatal("the control request should have hit the server's read timeout")
	}
	l := &UploadLimits{ReadTimeout: 3 * time.Second, MaxBytes: 1 << 20}
	limited := uploadServer(t, &http.Server{ReadTimeout: 100 * time.Millisecond}, l)
	if code, body := do(t, limited, &slowBody{chunks: 6, gap: 50 * time.Millisecond}, -1); code != http.StatusOK || body != "read 6" {
		t.Errorf("got %d %q, want 200 read 6", code, body)
	}
}

func TestUploadLimitsExtendTheServersWriteTimeout(t *testing.T) {
	gin.SetMode(gin.TestMode)
	slowReply := func(c *gin.Context) { time.Sleep(300 * time.Millisecond); c.String(http.StatusOK, "done") }
	serve := func(l *UploadLimits) string {
		engine := gin.New()
		if l != nil {
			engine.POST("/up", l.Handler(), slowReply)
		} else {
			engine.POST("/up", slowReply)
		}
		srv := &http.Server{WriteTimeout: 100 * time.Millisecond, Handler: engine}
		ln, _ := net.Listen("tcp", "127.0.0.1:0")
		go srv.Serve(ln)
		t.Cleanup(func() { srv.Close() })
		return "http://" + ln.Addr().String() + "/up"
	}
	if code, _ := do(t, serve(nil), strings.NewReader("x"), 1); code == http.StatusOK {
		t.Fatal("the control request should have hit the server's write timeout")
	}
	if code, body := do(t, serve(&UploadLimits{WriteTimeout: 3 * time.Second}), strings.NewReader("x"), 1); code != 200 || body != "done" {
		t.Errorf("got %d %q, want 200 done", code, body)
	}
}

func TestUploadLimitsCapTheBody(t *testing.T) {
	l := &UploadLimits{MaxBytes: 10, TooLarge: func(c *gin.Context) { c.String(http.StatusRequestEntityTooLarge, "declared too large") }}
	url := uploadServer(t, &http.Server{}, l)

	if code, body := do(t, url, strings.NewReader("0123456789"), 10); code != 200 || body != "read 10" {
		t.Errorf("at the limit: %d %q", code, body)
	}
	// declared size over the limit: refused before reading
	if code, body := do(t, url, strings.NewReader("0123456789A"), 11); code != 413 || body != "declared too large" {
		t.Errorf("declared: %d %q", code, body)
	}
	// chunked (no Content-Length) body over the limit: the reader fails, the handler maps it
	if code, body := do(t, url, io.MultiReader(strings.NewReader("0123456789"), strings.NewReader("ABCDEF")), -1); code != 413 || body != "too large" {
		t.Errorf("streamed: %d %q", code, body)
	}
}

func TestUploadLimitsWithARecorder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, engine := gin.CreateTestContext(w)
	engine.POST("/up", UploadLimits{ReadTimeout: time.Second, MaxBytes: 5}.Handler(), func(c *gin.Context) { c.String(200, "ok") })
	c.Request = httptest.NewRequest("POST", "/up", strings.NewReader("abc"))
	engine.HandleContext(c)
	if w.Code != 200 {
		t.Errorf("a recorder cannot take a deadline; the middleware must not fail: %d", w.Code)
	}
}

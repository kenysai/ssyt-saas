package sse

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

// serve runs handler behind a real server (a recorder cannot show flushing, deadlines or disconnects).
func serve(t *testing.T, srv *http.Server, handler gin.HandlerFunc) string {
	t.Helper()
	engine := gin.New()
	engine.POST("/stream", handler)
	if srv == nil {
		srv = &http.Server{}
	}
	srv.Handler = engine
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return "http://" + ln.Addr().String() + "/stream"
}

func post(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestFramesHeadersAndFlush(t *testing.T) {
	release := make(chan struct{})
	url := serve(t, nil, func(c *gin.Context) {
		s := Open(c, WithHeartbeat(0))
		defer s.Close()
		_ = s.Send(map[string]any{"stage": "open", "filename": "简历.pdf"})
		<-release // the first frame must already be at the client while the handler is still working
		_ = s.Send(map[string]any{"stage": "done"})
	})
	resp := post(t, url)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	h := resp.Header
	if h.Get("Content-Type") != "text/event-stream" || h.Get("Cache-Control") != "no-cache, no-transform" || h.Get("X-Accel-Buffering") != "no" {
		t.Errorf("headers = %v", h)
	}
	r := bufio.NewReader(resp.Body)
	first, err := r.ReadString('\n')
	if err != nil || first != "data: {\"filename\":\"简历.pdf\",\"stage\":\"open\"}\n" {
		t.Fatalf("first line = %q, %v", first, err)
	}
	if blank, _ := r.ReadString('\n'); blank != "\n" {
		t.Errorf("a frame ends with a blank line, got %q", blank)
	}
	close(release)
	rest, _ := io.ReadAll(r)
	if string(rest) != "data: {\"stage\":\"done\"}\n\n" {
		t.Errorf("rest = %q", rest)
	}
	if strings.Contains(first+string(rest), "event:") {
		t.Error("an event: line must not be written")
	}
}

func TestHeartbeatKeepsAnIdleStreamAlive(t *testing.T) {
	url := serve(t, nil, func(c *gin.Context) {
		s := Open(c, WithHeartbeat(20*time.Millisecond))
		defer s.Close()
		time.Sleep(150 * time.Millisecond)
		_ = s.Send(map[string]any{"stage": "done"})
	})
	body, _ := io.ReadAll(post(t, url).Body)
	if n := strings.Count(string(body), ": ping\n\n"); n < 3 {
		t.Errorf("pings = %d in %q, want several", n, body)
	}
	if !strings.HasSuffix(string(body), "data: {\"stage\":\"done\"}\n\n") {
		t.Errorf("body = %q", body)
	}
}

func TestNoHeartbeatWritesAfterClose(t *testing.T) {
	var s *Stream
	var mu sync.Mutex
	url := serve(t, nil, func(c *gin.Context) {
		mu.Lock()
		s = Open(c, WithHeartbeat(10*time.Millisecond))
		mu.Unlock()
		time.Sleep(60 * time.Millisecond)
		s.Close()
	})
	body, _ := io.ReadAll(post(t, url).Body)
	mu.Lock()
	defer mu.Unlock()
	if s.Context().Err() == nil {
		t.Error("Close must end the stream's context")
	}
	n := strings.Count(string(body), "ping")
	time.Sleep(60 * time.Millisecond)
	if strings.Count(string(body), "ping") != n {
		t.Error("pings after Close")
	}
}

func TestClientDisconnectEndsTheContext(t *testing.T) {
	ended := make(chan error, 1)
	url := serve(t, nil, func(c *gin.Context) {
		s := Open(c, WithHeartbeat(0))
		defer s.Close()
		for {
			select {
			case <-s.Context().Done():
				ended <- s.Context().Err()
				return
			case <-time.After(10 * time.Millisecond):
				if err := s.Send(map[string]any{"stage": "delta", "text": strings.Repeat("x", 4096)}); err != nil {
					ended <- err
					return
				}
			}
		}
	})
	resp := post(t, url)
	buf := make([]byte, 16)
	if _, err := resp.Body.Read(buf); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close() // the user closes the tab
	select {
	case err := <-ended:
		if err == nil {
			t.Error("the handler was told nothing")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the handler kept working after the client left")
	}
}

func TestStreamOutlivesTheServersWriteTimeout(t *testing.T) {
	// The server cuts an ordinary response after 150ms; a stream that refreshes its own deadline per write goes on.
	url := serve(t, &http.Server{WriteTimeout: 150 * time.Millisecond}, func(c *gin.Context) {
		s := Open(c, WithHeartbeat(0), WithWriteTimeout(time.Second))
		defer s.Close()
		for i := 0; i < 8; i++ {
			if err := s.Send(map[string]any{"n": i}); err != nil {
				t.Errorf("frame %d: %v", i, err)
				return
			}
			time.Sleep(60 * time.Millisecond)
		}
	})
	body, _ := io.ReadAll(post(t, url).Body)
	if n := strings.Count(string(body), "data: "); n != 8 {
		t.Errorf("frames received = %d, want 8 (the stream was cut by the server's WriteTimeout)", n)
	}
}

func TestSendAndHeartbeatNeverInterleave(t *testing.T) {
	url := serve(t, nil, func(c *gin.Context) {
		s := Open(c, WithHeartbeat(time.Millisecond))
		defer s.Close()
		var wg sync.WaitGroup
		for g := 0; g < 4; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 50; i++ {
					_ = s.Send(map[string]any{"text": strings.Repeat("y", 300)})
				}
			}()
		}
		wg.Wait()
	})
	body, _ := io.ReadAll(post(t, url).Body)
	for _, frame := range strings.Split(strings.TrimSuffix(string(body), "\n\n"), "\n\n") {
		ok := frame == ": ping" || (strings.HasPrefix(frame, "data: {\"text\":\"") && strings.HasSuffix(frame, "\"}") && !strings.Contains(frame, "\n"))
		if !ok {
			t.Fatalf("a frame was torn: %.80q", frame)
		}
	}
}

func TestRecorderWithoutDeadlinesStillWorks(t *testing.T) {
	// a writer that supports neither deadlines nor flushing (unit tests of handlers) must not make Open fail
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/", nil)
	s := Open(c, WithHeartbeat(0))
	if err := s.Send(map[string]any{"a": 1}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if w.Body.String() != "data: {\"a\":1}\n\n" {
		t.Errorf("body = %q", w.Body.String())
	}
}

func TestSendRejectsUnmarshalableEvents(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/", nil)
	s := Open(c, WithHeartbeat(0))
	defer s.Close()
	if err := s.Send(map[string]any{"f": func() {}}); err == nil {
		t.Error("expected an error")
	}
	if err := s.Send(map[string]any{"ok": true}); err != nil {
		t.Errorf("a bad event must not poison the stream: %v", err)
	}
}

package audit

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type harness struct {
	engine *gin.Engine
	sink   *memSink
	rec    *Recorder
}

func newHarness(t *testing.T, opt Options, setup func(*gin.Engine)) *harness {
	t.Helper()
	return newHarnessCfg(t, opt, fastConfig(), setup)
}

func newHarnessCfg(t *testing.T, opt Options, cfg Config, setup func(*gin.Engine)) *harness {
	t.Helper()
	gin.SetMode(gin.TestMode)
	sink := &memSink{}
	rec := NewRecorder(sink, cfg, nil)
	t.Cleanup(func() { rec.Close(context.Background()) })
	resolve := func(c *gin.Context) Actor {
		if u := c.GetString("user_id"); u != "" {
			return Actor{UserID: u, Name: "Name " + u, EmployeeID: 7, Roles: []string{"admin"}, DataScope: "all"}
		}
		return Actor{}
	}
	e := gin.New()
	e.Use(func(c *gin.Context) { // stands in for Recovery
		defer func() {
			if p := recover(); p != nil {
				c.AbortWithStatusJSON(500, gin.H{"error": "boom"})
			}
		}()
		c.Next()
	})
	e.Use(Middleware(rec, resolve, opt))
	e.Use(func(c *gin.Context) { // stands in for RequireAuth
		if u := c.GetHeader("X-User"); u != "" {
			c.Set("user_id", u)
		}
		c.Next()
	})
	setup(e)
	return &harness{engine: e, sink: sink, rec: rec}
}

func (h *harness) do(method, target string, body io.Reader, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("User-Agent", "test-agent")
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.engine.ServeHTTP(w, req)
	return w
}

func (h *harness) events(t *testing.T) []Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.rec.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	return h.sink.all()
}

func ok(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) }

func TestMiddlewareRecordsOneEventPerRequest(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.GET("/api/employees/:id", ok)
		e.PUT("/api/employees/:id", ok)
	})
	w := h.do("GET", "/api/employees/12?page=2&phone=13812345678", nil, "X-User", "u1")
	h.do("PUT", "/api/employees/12", strings.NewReader(`{"password":"hunter2"}`), "X-User", "u1")
	evs := h.events(t)
	if len(evs) != 2 {
		t.Fatalf("want 2 events, got %d", len(evs))
	}
	var get, put Event
	for _, e := range evs {
		if e.Method == "GET" {
			get = e
		} else {
			put = e
		}
	}
	if get.Category != CategoryRead || get.Action != "view" || get.Resource != "employees" || get.ResourceID != "12" ||
		get.Route != "/api/employees/:id" || get.Path != "/api/employees/12" || get.Status != 200 || get.Outcome != OutcomeSuccess {
		t.Errorf("GET event: %+v", get)
	}
	if get.UserID != "u1" || get.UserName != "Name u1" || get.EmployeeID != 7 || get.DataScope != "all" || len(get.Roles) != 1 {
		t.Errorf("actor missing: %+v", get)
	}
	if get.IP == "" || get.UserAgent != "test-agent" || get.RequestID == "" || get.RequestID != w.Header().Get("X-Request-ID") {
		t.Errorf("request metadata: %+v / header %q", get, w.Header().Get("X-Request-ID"))
	}
	if strings.Contains(get.Query, "13812345678") || !strings.Contains(get.Query, "138") {
		t.Errorf("phone must be masked: %q", get.Query)
	}
	if put.Category != CategoryWrite || put.Action != "update" {
		t.Errorf("PUT event: %+v", put)
	}
	if b, _ := put.Details["bytes"].(int); b == 0 {
		t.Errorf("response size is recorded: %v", put.Details)
	}
	for _, e := range evs { // the request body never reaches the trail
		if strings.Contains(e.Path+e.Query+e.Summary, "hunter2") {
			t.Errorf("body leaked: %+v", e)
		}
	}
}

func TestMiddlewareSkipsWhatIsNoise(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.GET("/health", ok)
		e.GET("/api/ping", ok)
		e.GET("/api/auth/me/menus", ok)
		e.GET("/api/employees", ok)
		e.OPTIONS("/api/employees", ok)
	})
	h.do("GET", "/health", nil, "X-User", "u1")
	h.do("GET", "/api/ping", nil, "X-User", "u1")
	h.do("GET", "/api/auth/me/menus", nil, "X-User", "u1")
	h.do("OPTIONS", "/api/employees", nil, "X-User", "u1")
	h.do("GET", "/api/does-not-exist", nil, "X-User", "u1") // unmatched: a scanner must not fill the table
	h.do("GET", "/api/employees", nil)                      // public page, no user
	if evs := h.events(t); len(evs) != 0 {
		t.Fatalf("nothing to record, got %+v", evs)
	}
	h.do("GET", "/api/employees", nil, "X-User", "u1")
	if evs := h.events(t); len(evs) != 1 {
		t.Fatalf("a real read is recorded, got %d", len(evs))
	}
}

func TestMiddlewareRecordsRefusalsEvenOnSkippedRoutes(t *testing.T) {
	h := newHarness(t, Options{SkipReads: true}, func(e *gin.Engine) {
		e.GET("/api/auth/me/menus", func(c *gin.Context) { c.JSON(401, gin.H{}) })
		e.GET("/api/employees", func(c *gin.Context) { c.JSON(403, gin.H{}) })
		e.POST("/api/employees", func(c *gin.Context) { c.JSON(401, gin.H{}) })
	})
	h.do("GET", "/api/auth/me/menus", nil)
	h.do("GET", "/api/employees", nil, "X-User", "u1")
	h.do("POST", "/api/employees", nil)
	evs := h.events(t)
	if len(evs) != 3 {
		t.Fatalf("every 401/403 is recorded, got %d: %+v", len(evs), evs)
	}
	for _, e := range evs {
		if e.Outcome != OutcomeDenied {
			t.Errorf("outcome: %+v", e)
		}
	}
}

func TestMiddlewareSkipReadsOption(t *testing.T) {
	h := newHarness(t, Options{SkipReads: true}, func(e *gin.Engine) {
		e.GET("/api/employees", ok)
		e.POST("/api/employees", ok)
	})
	h.do("GET", "/api/employees", nil, "X-User", "u1")
	h.do("POST", "/api/employees", nil, "X-User", "u1")
	evs := h.events(t)
	if len(evs) != 1 || evs[0].Method != "POST" {
		t.Fatalf("reads are off, writes stay: %+v", evs)
	}
}

func TestMiddlewareOutcomes(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.POST("/api/a", func(c *gin.Context) { c.JSON(400, gin.H{}) })
		e.POST("/api/b", func(c *gin.Context) { c.JSON(409, gin.H{}) })
		e.POST("/api/c", func(c *gin.Context) { c.JSON(500, gin.H{}) })
		e.POST("/api/d", func(c *gin.Context) { c.Status(204) })
	})
	for _, p := range []string{"a", "b", "c", "d"} {
		h.do("POST", "/api/"+p, nil, "X-User", "u1")
	}
	want := map[string]string{"/api/a": OutcomeFailure, "/api/b": OutcomeFailure, "/api/c": OutcomeError, "/api/d": OutcomeSuccess}
	for _, e := range h.events(t) {
		if e.Outcome != want[e.Route] {
			t.Errorf("%s: outcome %s, want %s", e.Route, e.Outcome, want[e.Route])
		}
	}
}

func TestMiddlewareRecordsAPanicAndLetsItThrough(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.POST("/api/boom", func(c *gin.Context) { panic("kaboom") })
	})
	w := h.do("POST", "/api/boom", nil, "X-User", "u1")
	if w.Code != 500 || !strings.Contains(w.Body.String(), "boom") {
		t.Fatalf("the panic must still reach Recovery: %d %s", w.Code, w.Body.String())
	}
	evs := h.events(t)
	if len(evs) != 1 || evs[0].Outcome != OutcomeError || evs[0].Status != 500 {
		t.Fatalf("a panic is recorded as an error: %+v", evs)
	}
}

func TestMiddlewareSynchronousCategoriesAreStoredBeforeTheResponseIsDone(t *testing.T) {
	slow := fastConfig()
	slow.FlushInterval = time.Hour // so an async event cannot sneak in
	slow.SweepInterval = time.Hour
	h := newHarnessCfg(t, Options{}, slow, func(e *gin.Engine) {
		e.POST("/api/auth/login/local", func(c *gin.Context) {
			SetActor(c, Actor{UserID: "alice", Name: "Alice", Roles: []string{"hr"}})
			c.JSON(200, gin.H{})
		})
		e.POST("/api/users", ok)
		e.GET("/api/admin/export", ok)
		e.POST("/api/employees", ok)
		e.POST("/api/auth/refresh", ok)
	})
	for _, r := range [][2]string{{"POST", "/api/auth/login/local"}, {"POST", "/api/users"}, {"GET", "/api/admin/export"}} {
		before := len(h.sink.all())
		h.do(r[0], r[1], nil, "X-User", "u1")
		if len(h.sink.all()) != before+1 { // no Flush
			t.Errorf("%s %s must be stored when the request returns", r[0], r[1])
		}
	}
	login := h.sink.all()[0]
	if login.Category != CategoryAuth || login.Action != "login" || login.UserID != "alice" || login.UserName != "Alice" {
		t.Errorf("the handler's annotation names the user: %+v", login)
	}
	n := len(h.sink.all())
	h.do("POST", "/api/auth/refresh", nil, "X-User", "u1")
	h.do("POST", "/api/employees", nil, "X-User", "u1")
	if len(h.sink.all()) != n {
		t.Error("token refresh and ordinary writes are written asynchronously")
	}
	if len(h.events(t)) != n+2 {
		t.Error("and still arrive")
	}
}

func TestMiddlewareFailedLogin(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.POST("/api/auth/login/local", func(c *gin.Context) {
			Detail(c, "attempted_username", "mallory")
			Detail(c, "password", "hunter2")
			c.JSON(401, gin.H{})
		})
		e.POST("/api/auth/activate/:token/finish", func(c *gin.Context) { c.JSON(400, gin.H{}) })
	})
	h.do("POST", "/api/auth/login/local?password=hunter2", strings.NewReader(`{"password":"hunter2"}`))
	h.do("POST", "/api/auth/activate/LINKSECRET/finish", nil)
	evs := h.sink.all() // synchronous: no flush
	if len(evs) != 2 {
		t.Fatalf("got %d events", len(evs))
	}
	if e := evs[0]; e.Action != "login_failed" || e.Outcome != OutcomeFailure || e.UserID != "" || e.Details["attempted_username"] != "mallory" || e.Status != 401 {
		t.Errorf("failed login: %+v", e)
	}
	if e := evs[1]; e.Action != "activate_failed" || e.ResourceID != "" || strings.Contains(e.Path, "LINKSECRET") {
		t.Errorf("failed activation: %+v", e)
	}
	for _, e := range evs {
		if strings.Contains(e.Query+e.Path+e.Summary, "hunter2") || e.Details["password"] == "hunter2" {
			t.Errorf("secret stored: %+v", e)
		}
	}
}

// A sign-in that ends in a server error did not sign anyone in: it is a failed attempt (whose outcome still says
// the server failed), never a "login" or "activate" row that reads like a success.
func TestMiddlewareSignInThatErrorsIsAFailedSignIn(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.POST("/api/auth/login", func(c *gin.Context) { c.JSON(500, gin.H{}) })
		e.POST("/api/auth/activate/:token/finish", func(c *gin.Context) { c.JSON(500, gin.H{}) })
		e.POST("/api/auth/passkey/login/finish", func(c *gin.Context) { panic("boom") })
	})
	h.do("POST", "/api/auth/login", nil)
	h.do("POST", "/api/auth/activate/LINKSECRET/finish", nil)
	h.do("POST", "/api/auth/passkey/login/finish", nil)
	want := map[string]string{
		"/api/auth/login":                  "login_failed",
		"/api/auth/activate/:token/finish": "activate_failed",
		"/api/auth/passkey/login/finish":   "login_failed",
	}
	evs := h.events(t)
	if len(evs) != len(want) {
		t.Fatalf("got %d events: %+v", len(evs), evs)
	}
	for _, e := range evs {
		if e.Action != want[e.Route] || e.Outcome != OutcomeError || e.Status != 500 || e.Category != CategoryAuth {
			t.Errorf("%s: action %q outcome %q status %d, want %q / error / 500", e.Route, e.Action, e.Outcome, e.Status, want[e.Route])
		}
	}
}

// The WeCom callback (no user, no token of its own): what it changed and everything that went wrong is recorded;
// a delivery that changed nothing (an event the system ignores, a URL verification) is not. The encrypted payload
// and the signature never reach the trail.
func TestMiddlewareWeComCallback(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.GET("/api/wecom/callback", func(c *gin.Context) {
			if c.Query("echostr") == "bad" {
				c.JSON(400, gin.H{})
				return
			}
			c.String(200, "plain")
		})
		e.POST("/api/wecom/callback", func(c *gin.Context) {
			switch c.Query("case") {
			case "applied":
				SetSummary(c, "wecom sys_approval_change")
				Detail(c, "event", "sys_approval_change")
				c.String(200, "success")
			case "ignored":
				c.String(200, "success")
			case "forged":
				c.JSON(403, gin.H{})
			case "broken":
				c.JSON(500, gin.H{})
			}
		})
	})
	const secrets = "msg_signature=SIGSECRET&timestamp=1700000000&nonce=NONCESECRET"
	h.do("GET", "/api/wecom/callback?"+secrets+"&echostr=ECHOSECRET", nil)
	h.do("POST", "/api/wecom/callback?case=ignored&"+secrets, strings.NewReader("<xml><Encrypt>PAYLOADSECRET</Encrypt></xml>"))
	if evs := h.events(t); len(evs) != 0 {
		t.Fatalf("a verification and an ignored delivery are not recorded: %+v", evs)
	}
	h.do("POST", "/api/wecom/callback?case=applied&"+secrets, strings.NewReader("<xml><Encrypt>PAYLOADSECRET</Encrypt></xml>"))
	h.do("POST", "/api/wecom/callback?case=forged&"+secrets, nil)
	h.do("POST", "/api/wecom/callback?case=broken&"+secrets, nil)
	h.do("GET", "/api/wecom/callback?"+secrets+"&echostr=bad", nil)
	evs := h.events(t)
	got := map[string]Event{}
	for _, e := range evs {
		got[e.Method+" "+e.Outcome] = e
	}
	if len(evs) != 4 {
		t.Fatalf("want the change, the refusal, the error and the failed verification, got %d: %+v", len(evs), evs)
	}
	if e := got["POST success"]; e.Category != CategoryWrite || e.Action != "callback" || e.Resource != "wecom/callback" || e.Details["event"] != "sys_approval_change" {
		t.Errorf("applied change: %+v", e)
	}
	if e := got["POST denied"]; e.Status != 403 || e.Action != "callback" {
		t.Errorf("forged delivery: %+v", e)
	}
	if e := got["POST error"]; e.Status != 500 || e.Action != "callback" {
		t.Errorf("failed delivery: %+v", e)
	}
	if e := got["GET failure"]; e.Status != 400 || e.Action != "verify" || e.Resource != "wecom/callback" {
		t.Errorf("failed verification: %+v", e)
	}
	for _, e := range evs {
		for _, s := range []string{"SIGSECRET", "NONCESECRET", "ECHOSECRET", "PAYLOADSECRET"} {
			if strings.Contains(e.Path+e.Query+e.Summary, s) || strings.Contains(fmt.Sprint(e.Details), s) {
				t.Errorf("%s stored: %+v", s, e)
			}
		}
	}
}

func TestMiddlewareDoesNotBreakStreaming(t *testing.T) {
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.GET("/api/stream", func(c *gin.Context) {
			c.Header("Content-Type", "text/event-stream")
			for i := 0; i < 3; i++ {
				c.Writer.WriteString("data: chunk\n\n")
				c.Writer.Flush()
			}
		})
	})
	srv := httptest.NewServer(h.engine)
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/stream", nil)
	req.Header.Set("X-User", "u1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != strings.Repeat("data: chunk\n\n", 3) || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("the stream arrives intact: %q", body)
	}
	if evs := h.events(t); len(evs) != 1 || evs[0].Details["bytes"] != len(body) {
		t.Fatalf("one event with the byte count: %+v", evs)
	}
}

func TestMiddlewareDoesNotBreakDownloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.xlsx")
	content := bytes.Repeat([]byte("0123456789"), 5000)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.GET("/api/reports/download", func(c *gin.Context) { c.FileAttachment(path, "report.xlsx") })
	})
	w := h.do("GET", "/api/reports/download", nil, "X-User", "u1")
	if !bytes.Equal(w.Body.Bytes(), content) || !strings.Contains(w.Header().Get("Content-Disposition"), "report.xlsx") {
		t.Fatalf("download corrupted: %d bytes, %q", w.Body.Len(), w.Header().Get("Content-Disposition"))
	}
	evs := h.sink.all() // export is synchronous
	if len(evs) != 1 || evs[0].Category != CategoryExport || evs[0].Action != "download" || evs[0].Details["bytes"] != len(content) {
		t.Fatalf("export event: %+v", evs)
	}
}

func TestMiddlewareLeavesTheRequestBodyAlone(t *testing.T) {
	var got []byte
	h := newHarness(t, Options{}, func(e *gin.Engine) {
		e.POST("/api/employees/import", func(c *gin.Context) {
			got, _ = io.ReadAll(c.Request.Body)
			c.JSON(200, gin.H{})
		})
	})
	payload := bytes.Repeat([]byte("x"), 5<<20)
	h.do("POST", "/api/employees/import", bytes.NewReader(payload), "X-User", "u1", "Content-Type", "multipart/form-data; boundary=x")
	if !bytes.Equal(got, payload) {
		t.Fatalf("handler read %d of %d bytes", len(got), len(payload))
	}
	if evs := h.events(t); len(evs) != 1 || evs[0].Action != "import" {
		t.Fatalf("%+v", evs)
	}
}

func TestMiddlewareWorksWithoutARecorder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(Middleware(nil, nil, Options{}))
	e.GET("/api/x", func(c *gin.Context) {
		SetActor(c, Actor{UserID: "u"})
		Detail(c, "k", "v")
		SetSummary(c, "s")
		c.JSON(200, gin.H{})
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest("GET", "/api/x", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	// annotations outside the middleware are harmless
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	SetActor(c, Actor{})
	Detail(c, "k", "v")
	SetSummary(c, "s")
}

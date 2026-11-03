//go:build integration

package apitest

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/testutil"
)

func TestAuditWritesRecordWhatChanged(t *testing.T) {
	env := testutil.New(t)
	created := env.Do(t, testutil.Admin, "POST", "/api/clients", map[string]any{"name": "Audit Client"})
	want(t, created, 201)
	id := strconv.Itoa(idOf(created.Map(t)))
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/clients/"+id, map[string]any{"name": "Audit Client 2"}), 200)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/clients/"+id, nil), 204)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/clients", map[string]any{}), 400) // a failed write is recorded too

	rows := auditRows(t, env, "category = 'write'")
	if len(rows) != 4 {
		t.Fatalf("want 4 write rows, got %d: %+v", len(rows), rows)
	}
	type exp struct {
		method, action, resourceID, outcome string
		status                              int
	}
	for i, e := range []exp{
		{"POST", "create", "", "success", 201},
		{"PUT", "update", id, "success", 200},
		{"DELETE", "delete", id, "success", 204},
		{"POST", "create", "", "failure", 400},
	} {
		r := rows[i]
		if r.Method != e.method || r.Action != e.action || r.Resource != "clients" || r.Outcome != e.outcome || r.Status != e.status ||
			(e.resourceID != "" && s(r.ResourceID) != e.resourceID) {
			t.Errorf("row %d: %+v, want %+v", i, r, e)
		}
		if s(r.UserID) != "dev_user" || s(r.UserName) != "Developer" {
			t.Errorf("row %d: who? %s / %s", i, s(r.UserID), s(r.UserName))
		}
	}
	if rows[1].Route != "/api/clients/:id" || rows[1].Path != "/api/clients/"+id {
		t.Errorf("route/path: %q %q", rows[1].Route, rows[1].Path)
	}
	// the audit rows do not stand in for the business change: it really happened
	if n := env.QueryInt(t, `SELECT count(*) FROM clients WHERE id = $1 AND deleted_at IS NOT NULL`, id); n != 1 {
		t.Error("the client should be soft-deleted")
	}
	// and the request body (the new name) is not in the trail
	for _, r := range rows {
		if strings.Contains(r.Text, "Audit Client") {
			t.Errorf("request body leaked: %s", r.Text)
		}
	}
}

func TestAuditReadsAreRecordedMergedAndNoiseIsSkipped(t *testing.T) {
	env := testutil.New(t)
	id := env.Client(t, "C1")
	for i := 0; i < 3; i++ {
		want(t, env.Do(t, testutil.Admin, "GET", "/api/clients", nil), 200)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/clients/"+strconv.Itoa(id), nil), 200)
	for _, noise := range []string{"/api/auth/me/menus", "/api/auth/me/permissions", "/api/auth/me", "/api/departments/tree",
		"/api/employees/options", "/api/projects/options", "/api/companies", "/api/menus", "/api/permissions", "/health", "/api/ping",
		"/api/workplaces", "/api/base-cities", "/api/position-configs/active", "/api/no-such-route"} {
		env.Do(t, testutil.Admin, "GET", noise, nil)
	}

	rows := auditRows(t, env, "true")
	if len(rows) != 2 {
		t.Fatalf("want a merged list row and a view row only, got %d: %+v", len(rows), rows)
	}
	list, view := rows[0], rows[1]
	if list.Action != "list" || list.Category != "read" || list.RepeatCount != 3 || list.Resource != "clients" {
		t.Errorf("list row: %+v", list)
	}
	if view.Action != "view" || s(view.ResourceID) != strconv.Itoa(id) || view.RepeatCount != 1 {
		t.Errorf("view row: %+v", view)
	}
}

func TestAuditRefusalsAreRecorded(t *testing.T) {
	env := testutil.New(t)
	for i := 0; i < 4; i++ {
		want(t, env.Do(t, testutil.Anonymous, "GET", "/api/employees", nil), 401)
	}
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/employees", map[string]any{"name": "x"}), 401)
	want(t, env.Do(t, testutil.User("t-none"), "GET", "/api/employees", nil), 403)
	want(t, env.Do(t, testutil.User("t-none"), "POST", "/api/employees", map[string]any{"name": "x"}), 403)
	// a skipped bootstrap route is still recorded when it is refused
	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/auth/me/menus", nil), 401)

	rows := auditRows(t, env, "outcome = 'denied'")
	got := map[string]auditRow{}
	for _, r := range rows {
		got[r.Method+" "+s(r.UserID)+" "+r.Route] = r
	}
	if len(rows) != 5 {
		t.Fatalf("want 5 denied rows (anonymous GETs merge into one), got %d: %v", len(rows), got)
	}
	if r := got["GET <NULL> /api/employees"]; r.RepeatCount != 4 || r.Status != 401 || r.IP == nil || r.Category != "read" {
		t.Errorf("anonymous GET: %+v", r)
	}
	if r := got["POST <NULL> /api/employees"]; r.Status != 401 || r.Category != "write" || r.Action != "create" {
		t.Errorf("anonymous POST: %+v", r)
	}
	if r := got["GET t-none /api/employees"]; r.Status != 403 || r.Category != "read" || s(r.UserName) != "Test None" {
		t.Errorf("t-none GET: %+v", r)
	}
	if r := got["POST t-none /api/employees"]; r.Status != 403 || r.Category != "write" {
		t.Errorf("t-none POST: %+v", r)
	}
	if _, ok := got["GET <NULL> /api/auth/me/menus"]; !ok {
		t.Error("a refused request on a skipped route is still recorded")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees`); n != 0 {
		t.Errorf("a refused write created an employee")
	}
}

func TestAuditRecordsWhoAndWithWhatScope(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "D", 0)
	emp := env.Employee(t, "Scoped", dept)
	env.CreateUser(t, "scoped-user", emp, "t_dept")
	want(t, env.Do(t, testutil.User("scoped-user"), "GET", "/api/employees", nil), 200)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/employees", nil), 200)

	r := auditOne(t, env, "user_id = 'scoped-user'")
	if s(r.DataScope) != "department" || r.EmployeeID == nil || *r.EmployeeID != emp || len(r.Roles) != 1 || r.Roles[0] != "t_dept" {
		t.Errorf("scope/employee/roles: %+v", r)
	}
	a := auditOne(t, env, "user_id = 'dev_user'")
	if s(a.DataScope) != "all" || len(a.Roles) != 1 || a.Roles[0] != "admin" {
		t.Errorf("admin: %+v", a)
	}
}

func TestAuditSearchesAreKeptWithPhoneNumbersMasked(t *testing.T) {
	env := testutil.New(t)
	cand := env.Candidate(t, "李雷", 0, "")
	env.Exec(t, `UPDATE candidates SET resume_text = 'TOPSECRETRESUMEBODY 13812345678' WHERE id = $1`, cand)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?keyword="+url.QueryEscape("李雷")+"&page=2", nil), 200)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?keyword=13812345678", nil), 200)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/candidates/"+strconv.Itoa(cand), nil), 200)

	rows := auditRows(t, env, "resource = 'candidates'")
	if len(rows) != 3 {
		t.Fatalf("got %d rows", len(rows))
	}
	if q, _ := url.ParseQuery(rows[0].Query); q.Get("keyword") != "李雷" || q.Get("page") != "2" {
		t.Errorf("the keyword is meant to be kept: %q", rows[0].Query)
	}
	if q, _ := url.ParseQuery(rows[1].Query); q.Get("keyword") != "138****5678" {
		t.Errorf("a phone number in a search is masked: %q", rows[1].Query)
	}
	if rows[2].Action != "view" || s(rows[2].ResourceID) != strconv.Itoa(cand) {
		t.Errorf("a candidate's detail is a view of that candidate: %+v", rows[2])
	}
	for _, r := range rows {
		if strings.Contains(r.Text, "13812345678") || strings.Contains(r.Text, "TOPSECRETRESUMEBODY") {
			t.Errorf("a phone number or resume text is stored: %s", r.Text)
		}
	}
}

func TestAuditSalaryRecordsAccessIsAView(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "Someone")
	want(t, env.Do(t, testutil.Admin, "GET", "/api/employees/"+strconv.Itoa(emp)+"/salary-records", nil), 200)
	r := auditOne(t, env, "route = '/api/employees/:id/salary-records'")
	if r.Action != "view" || r.Resource != "employees" || s(r.ResourceID) != strconv.Itoa(emp) || r.Category != "read" {
		t.Errorf("%+v", r)
	}
}

func TestAuditNeverStoresSecrets(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "secretive", "wx-secretive")
	env.CreateUser(t, "u-secret", 0, "t_full")

	secrets := []string{"SEKRET-TOKEN", "SEKRET-PASSWORD", "SEKRET-CODE", "SEKRET-SIG", "SEKRET-STATE", "SEKRET-ECHO", "SEKRET-KEY", "SEKRET-AUTH"}
	q := "?token=SEKRET-TOKEN&password=SEKRET-PASSWORD&code=SEKRET-CODE&msg_signature=SEKRET-SIG&state=SEKRET-STATE&echostr=SEKRET-ECHO&api_key=SEKRET-KEY&authorization=SEKRET-AUTH&page=1"
	env.Do(t, testutil.Admin, "GET", "/api/clients"+q, nil)
	env.Do(t, testutil.User("u-secret"), "GET", "/api/clients"+q, nil)
	env.Do(t, testutil.Anonymous, "GET", "/api/clients"+q, nil)
	env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/SEKRET-TOKEN/finish"+q, map[string]any{"credential": map[string]any{"password": "SEKRET-PASSWORD"}})
	env.Do(t, testutil.Admin, "POST", "/api/clients"+q, map[string]any{"name": "SEKRET-BODY", "password": "SEKRET-PASSWORD"})
	env.DoWithToken(t, d.AccessToken, "GET", "/api/clients"+q)

	all := auditRows(t, env, "true")
	if len(all) < 6 {
		t.Fatalf("only %d rows", len(all))
	}
	secrets = append(secrets, "SEKRET-BODY", d.AccessToken, d.RefreshToken, "mock-dev-token")
	for _, r := range all {
		for _, sec := range secrets {
			if strings.Contains(r.Text, sec) {
				t.Errorf("%q stored in %s", sec, r.Text)
			}
		}
		if strings.Contains(r.Text, "eyJ") { // any JWT
			t.Errorf("a JWT is stored: %s", r.Text)
		}
	}
	checked := false
	for _, r := range all {
		if r.Route == "/api/clients" && r.Method == "GET" && s(r.UserID) == "dev_user" {
			checked = true
			if !strings.Contains(r.Query, "page=1") || strings.Count(r.Query, "%5Bredacted%5D") != 8 {
				t.Errorf("harmless parameters stay, the 8 secret ones are redacted: %q", r.Query)
			}
		}
	}
	if !checked {
		t.Error("the admin's read was not recorded")
	}
}

func TestAuditExportsAreStoredSynchronouslyWithSize(t *testing.T) {
	env := testutil.New(t)
	exp := env.Do(t, testutil.Admin, "POST", "/api/reports/export", map[string]any{"report_type": "project_summary", "format": "csv"})
	want(t, exp, 200)
	m := exp.Map(t)
	dl := env.Do(t, testutil.Admin, "GET", "/api"+m["file_path"].(string), nil)
	want(t, dl, 200)
	if len(dl.Body) == 0 || float64(len(dl.Body)) != m["file_size"].(float64) {
		t.Fatalf("the download is corrupted by the middleware: %d bytes, want %v", len(dl.Body), m["file_size"])
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/admin/export", nil), 200)

	rows := auditRowsNow(t, env, "category = 'export'") // synchronous: no flush
	if len(rows) != 3 {
		t.Fatalf("want 3 export rows, got %d: %+v", len(rows), rows)
	}
	for _, r := range rows {
		if b, _ := r.Details["bytes"].(float64); b <= 0 {
			t.Errorf("%s: bytes missing %v", r.Route, r.Details)
		}
	}
	if rows[0].Action != "export" || rows[0].Resource != "reports" || rows[1].Action != "download" || rows[2].Resource != "admin/export" {
		t.Errorf("%+v / %+v / %+v", rows[0], rows[1], rows[2])
	}
	if !strings.Contains(rows[1].Query, "name=") {
		t.Errorf("the download names the file: %q", rows[1].Query)
	}
}

func TestAuditSecurityWritesAreStoredSynchronously(t *testing.T) {
	env := testutil.New(t)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/users", map[string]any{"username": "sec-user", "name": "Sec"}), 201)
	rows := auditRowsNow(t, env, "category = 'security'") // no flush
	if len(rows) != 1 || rows[0].Resource != "users" || rows[0].Action != "create" || rows[0].Status != 201 {
		t.Fatalf("a user change is a security event stored before the response: %+v", rows)
	}
	cleanup := func() { env.Exec(t, `DELETE FROM roles WHERE code = 'sec_role'`) } // roles survive the harness reset
	cleanup()
	t.Cleanup(cleanup)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/roles", map[string]any{"code": "sec_role", "name": "Sec role", "data_scope": "all", "recruit_data_scope": "all", "menu_codes": []string{}}), 201)
	if n := len(auditRowsNow(t, env, "category = 'security' AND resource = 'roles'")); n != 1 {
		t.Errorf("role creation: %d security rows", n)
	}
}

// Whatever a client sends, the insert must not fail: invalid UTF-8, NUL bytes, huge values.
func TestAuditHostileInputIsStoredSafely(t *testing.T) {
	env := testutil.New(t)
	ua := strings.Repeat("浏览器", 200) + "\xff\xfe\x00tail"
	resp := env.DoHeader(t, testutil.Admin, "GET", "/api/clients?q=%ff%fe%00x&long="+strings.Repeat("a", 5000)+"&"+strings.Repeat("k=v&", 100), nil,
		map[string]string{"User-Agent": ua})
	want(t, resp, 200)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/clients/%00abc", nil), 400)

	rows := auditRows(t, env, "true")
	if len(rows) != 2 {
		t.Fatalf("both requests must be recorded, got %d", len(rows))
	}
	for _, r := range rows {
		if !utf8.ValidString(r.Text) || strings.ContainsRune(r.Text, 0) {
			t.Errorf("invalid text stored: %q", r.Text)
		}
	}
	if utf8.RuneCountInString(s(rows[0].UserAgent)) > 255 || len(rows[0].Query) > 1000*3 {
		t.Errorf("values are cut to their columns: ua %d chars, query %d bytes", utf8.RuneCountInString(s(rows[0].UserAgent)), len(rows[0].Query))
	}
}

// A big request body is not read or held by the audit middleware: the handler gets all of it.
func TestAuditDoesNotConsumeALargeRequestBody(t *testing.T) {
	env := testutil.New(t)
	resume := strings.Repeat("简历内容", 300000) // about 3.6 MB
	r := env.Do(t, testutil.Admin, "POST", "/api/candidates", map[string]any{"name": "Big", "phone": "13911112222", "resume_text": resume})
	want(t, r, 201)
	id := idOf(r.Map(t))
	if n := env.QueryInt(t, `SELECT length(resume_text) FROM candidates WHERE id = $1`, id); n != utf8.RuneCountInString(resume) {
		t.Fatalf("the handler saw %d of %d characters", n, utf8.RuneCountInString(resume))
	}
	row := auditOne(t, env, "resource = 'candidates'")
	if len(row.Text) > 4096 || strings.Contains(row.Text, "简历内容") || strings.Contains(row.Text, "13911112222") {
		t.Errorf("the body leaks into the row (%d bytes): %.200s", len(row.Text), row.Text)
	}
}

func TestAuditEachResponseGetsItsOwnRequestID(t *testing.T) {
	env := testutil.New(t)
	a := env.Do(t, testutil.Admin, "GET", "/api/clients", nil).Header.Get("X-Request-ID")
	b := env.Do(t, testutil.Admin, "GET", "/api/clients/1", nil).Header.Get("X-Request-ID")
	if len(a) != 32 || len(b) != 32 || a == b {
		t.Fatalf("request ids %q %q", a, b)
	}
	// even a request that no rule records (health check) carries one
	if env.Do(t, testutil.Anonymous, "GET", "/health", nil).Header.Get("X-Request-ID") == "" {
		t.Error("no request id on /health")
	}
}

// ---- the recorder under a failing or stalled database ----

type flakySink struct{ err error }

func (f *flakySink) Write(context.Context, []audit.Event) error { return f.err }

func TestAuditRecorderSurvivesADatabaseOutage(t *testing.T) {
	env := testutil.New(t)
	healthy := env.Audit.SwapSink(&flakySink{err: errors.New("audit database is down")})
	defer env.Audit.SwapSink(healthy)
	before := env.Audit.Stats()

	// every kind of event: async write, async read, sync security, sync auth
	want(t, env.Do(t, testutil.Admin, "POST", "/api/clients", map[string]any{"name": "during outage"}), 201)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/clients", nil), 200)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/users", map[string]any{"username": "outage-user", "name": "O"}), 201)
	env.CreateUser(t, "outage-login", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-outage' WHERE id = 'outage-login'`)
	env.WeComLoginCode("code-outage", "wx-outage")
	want(t, wecomLogin(t, env, "qr", "code-outage"), 200)

	deadline := time.Now().Add(10 * time.Second)
	for env.Audit.Stats().FailedBatches <= before.FailedBatches && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if env.Audit.Stats().FailedBatches <= before.FailedBatches {
		t.Fatal("failed writes are counted")
	}
	// the business changes happened regardless
	if env.QueryInt(t, `SELECT count(*) FROM clients WHERE name = 'during outage'`) != 1 ||
		env.QueryInt(t, `SELECT count(*) FROM users WHERE id = 'local_outage-user'`) != 1 {
		t.Fatal("a request must not fail or roll back because auditing failed")
	}

	// the database comes back: nothing that was queued is lost
	env.Audit.SwapSink(healthy)
	rows := auditRows(t, env, "true")
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Method+" "+r.Route] = true
	}
	for _, k := range []string{"POST /api/clients", "GET /api/clients", "POST /api/users", "POST /api/auth/login"} {
		if !seen[k] {
			t.Errorf("%s was lost during the outage; have %v", k, seen)
		}
	}
}

type gateSink struct {
	gate chan struct{}
	next audit.Sink
}

func (g *gateSink) Write(ctx context.Context, evs []audit.Event) error {
	select {
	case <-g.gate:
		return g.next.Write(ctx, evs)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestAuditQueueFullNeverBlocksCallers(t *testing.T) {
	env := testutil.New(t)
	gate := make(chan struct{})
	stalled := &gateSink{gate: gate} // stands in for the database until the gate opens, then passes events through
	real := env.Audit.SwapSink(stalled)
	stalled.next = real
	var once sync.Once
	release := func() { once.Do(func() { close(gate); env.Audit.SwapSink(real) }) }
	defer release()

	// pin the worker inside a write that never finishes (a full batch is written at once)
	for i := 0; i < 200; i++ {
		env.Audit.Record(audit.Event{OccurredAt: time.Now(), Category: audit.CategoryWrite, Action: "pin", Outcome: audit.OutcomeSuccess, UserID: "pin"})
	}
	deadline := time.Now().Add(5 * time.Second)
	for env.Audit.Stats().QueueDepth != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	before := env.Audit.Stats()

	start := time.Now()
	for i := 0; i < 12000; i++ {
		env.Audit.Record(audit.Event{OccurredAt: time.Now(), Category: audit.CategoryRead, Action: "list", Outcome: audit.OutcomeSuccess,
			UserID: "flood", Method: "GET", Route: "/api/x", Path: "/api/x/" + strconv.Itoa(i), Status: 200})
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("12000 Record calls against a stalled database took %v", d)
	}
	st := env.Audit.Stats()
	if st.DroppedRead-before.DroppedRead < 1000 {
		t.Errorf("reads must be dropped under pressure, dropped %d", st.DroppedRead-before.DroppedRead)
	}
	if st.QueueDepth > 10000 {
		t.Errorf("queue depth %d", st.QueueDepth)
	}
	// a request still completes at once while the audit database stalls
	reqStart := time.Now()
	want(t, env.Do(t, testutil.Admin, "GET", "/api/clients", nil), 200)
	if d := time.Since(reqStart); d > 2*time.Second {
		t.Errorf("a read request took %v with the audit queue full", d)
	}
}

func TestAuditCloseWritesEverythingQueued(t *testing.T) {
	env := testutil.New(t)
	rec := audit.NewRecorder(&audit.PoolSink{Pool: env.Pool}, audit.Config{FlushInterval: time.Hour}, nil)
	for i := 0; i < 1000; i++ {
		cat, outcome := audit.CategoryRead, audit.OutcomeSuccess
		if i%3 == 0 {
			cat = audit.CategoryWrite
		}
		rec.Record(audit.Event{OccurredAt: time.Now(), Category: cat, Action: "x", Outcome: outcome, UserID: "close-test",
			Method: "GET", Route: "/api/x", Path: "/api/x/" + strconv.Itoa(i), Status: 200})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rec.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE user_id = 'close-test'`); n != 1000 {
		t.Fatalf("Close must write everything that was queued, found %d of 1000", n)
	}
}

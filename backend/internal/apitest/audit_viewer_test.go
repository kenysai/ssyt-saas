//go:build integration

package apitest

import (
	"context"
	"encoding/csv"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

var auditViewer = testutil.User("t-audit") // audit:view and nothing else

type seedEvent struct {
	At                                time.Time
	Category, Action, Outcome         string
	UserID, UserName, IP              string
	Resource, ResourceID, Path, Query string
	Summary                           string
}

// seedAudit inserts an audit row directly (the viewer is tested on known data, not on what the API happened to write).
func seedAudit(t *testing.T, env *testutil.Env, e seedEvent) int {
	t.Helper()
	if e.At.IsZero() {
		e.At = time.Now()
	}
	if e.Category == "" {
		e.Category = "read"
	}
	if e.Action == "" {
		e.Action = "list"
	}
	if e.Outcome == "" {
		e.Outcome = "success"
	}
	var ip, uid, uname, rid, summary any
	if e.IP != "" {
		ip = e.IP
	}
	if e.UserID != "" {
		uid = e.UserID
	}
	if e.UserName != "" {
		uname = e.UserName
	}
	if e.ResourceID != "" {
		rid = e.ResourceID
	}
	if e.Summary != "" {
		summary = e.Summary
	}
	return env.QueryInt(t, `INSERT INTO audit_events (occurred_at, category, action, outcome, user_id, user_name, ip, method, route,
			path, query, resource, resource_id, status, summary, user_agent, roles, details)
		VALUES ($1,$2,$3,$4,$5,$6,$7::inet,'GET','/api/x',$8,$9,$10,$11,200,$12,'seed-agent','{admin}','{"k":"v"}') RETURNING id`,
		e.At, e.Category, e.Action, e.Outcome, uid, uname, ip, e.Path, e.Query, e.Resource, rid, summary)
}

type viewerPage struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor"`
	HasMore    bool             `json:"has_more"`
}

func viewerList(t *testing.T, env *testutil.Env, query string) viewerPage {
	t.Helper()
	r := env.Do(t, auditViewer, "GET", "/api/audit/events"+query, nil)
	want(t, r, 200)
	var p viewerPage
	r.Decode(t, &p)
	return p
}

func ids(p viewerPage) []int {
	out := []int{}
	for _, it := range p.Items {
		out = append(out, idOf(it))
	}
	return out
}

func sameIDs(got, wantIDs []int) bool {
	if len(got) != len(wantIDs) {
		return false
	}
	m := map[int]bool{}
	for _, g := range got {
		m[g] = true
	}
	for _, w := range wantIDs {
		if !m[w] {
			return false
		}
	}
	return true
}

func TestAuditViewerPermissions(t *testing.T) {
	env := testutil.New(t)
	id := seedAudit(t, env, seedEvent{UserID: "x"})
	paths := []string{"/api/audit/events", "/api/audit/events/" + strconv.Itoa(id), "/api/audit/export", "/api/audit/status"}
	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			want(t, env.Do(t, testutil.Anonymous, "GET", p, nil), 401)
			want(t, env.Do(t, testutil.User("t-none"), "GET", p, nil), 403)
			want(t, env.Do(t, testutil.User("t-full"), "GET", p, nil), 403) // every business permission, but not this one
			want(t, env.Do(t, auditViewer, "GET", p, nil), 200)
			want(t, env.Do(t, testutil.Admin, "GET", p, nil), 200)
		})
	}
	// the permission is grantable in the role editor: a role given audit:view can read, taking it away stops it
	env.CreateUser(t, "grantee", 0, "t_none")
	want(t, env.Do(t, testutil.User("grantee"), "GET", "/api/audit/events", nil), 403)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p WHERE r.code='t_none' AND p.code='audit:view'`)
	t.Cleanup(func() {
		env.Exec(t, `DELETE FROM role_permissions WHERE role_id = (SELECT id FROM roles WHERE code='t_none') AND permission_id = (SELECT id FROM permissions WHERE code='audit:view')`)
	})
	want(t, env.Do(t, testutil.User("grantee"), "GET", "/api/audit/events", nil), 200)
}

func TestAuditViewerAdminHoldsThePermissionByMigration(t *testing.T) {
	env := testutil.New(t)
	if n := env.QueryInt(t, `SELECT count(*) FROM role_permissions rp JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id
		WHERE r.code = 'admin' AND p.code = 'audit:view'`); n != 1 {
		t.Errorf("the admin role must hold audit:view (migration), found %d", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id
		JOIN roles r ON r.id = rp.role_id WHERE p.code = 'audit:view' AND r.code NOT IN ('admin', 't_audit')`); n != 0 {
		t.Errorf("no other role gets audit:view by default, found %d", n)
	}
}

// audit:view is a group of its own, like the other view permissions added since menus stopped being permissions
// (dashboard:view, report:view, recruit:view): its parent is NULL, not the menu code "menu:system-settings" that
// has no row in permissions.
func TestAuditViewPermissionHasNoDanglingParent(t *testing.T) {
	env := testutil.New(t)
	if n := env.QueryInt(t, `SELECT count(*) FROM permissions WHERE code = 'audit:view' AND parent_code IS NULL`); n != 1 {
		t.Errorf("audit:view must be a top-level permission (parent_code NULL)")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM permissions p WHERE p.resource = 'audit' AND p.parent_code IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM permissions q WHERE q.code = p.parent_code)`); n != 0 {
		t.Errorf("%d audit permissions point at a parent that does not exist", n)
	}
}

func TestAuditViewerHasNoWriteRoutes(t *testing.T) {
	env := testutil.New(t)
	id := seedAudit(t, env, seedEvent{UserID: "keep", Summary: "original"})
	for _, p := range []string{"/api/audit/events", "/api/audit/events/" + strconv.Itoa(id), "/api/audit/export", "/api/audit/status", "/api/audit"} {
		for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			r := env.Do(t, testutil.Admin, m, p, map[string]any{"summary": "tampered"})
			if r.Status != 404 && r.Status != 405 {
				t.Errorf("%s %s = %s, want 404 or 405: there is no way to change an event", m, p, r)
			}
		}
	}
	for _, e := range env.Engine.Routes() {
		if strings.HasPrefix(e.Path, "/api/audit") && e.Method != "GET" {
			t.Errorf("route %s %s must not exist", e.Method, e.Path)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE id = $1 AND summary = 'original'`, id); n != 1 {
		t.Error("the event changed")
	}
}

func TestAuditViewerRejectsBadParameters(t *testing.T) {
	env := testutil.New(t)
	now := time.Now().UTC()
	rfc := func(d time.Duration) string { return url.QueryEscape(now.Add(d).Format(time.RFC3339)) }
	bad := map[string]string{
		"from after to":         "?from=" + rfc(0) + "&to=" + rfc(-time.Hour),
		"range over 92 days":    "?from=" + rfc(-93*24*time.Hour) + "&to=" + rfc(0),
		"from not a time":       "?from=yesterday",
		"to not a time":         "?to=2026-13-45",
		"page_size 0":           "?page_size=0",
		"page_size 501":         "?page_size=501",
		"page_size text":        "?page_size=abc",
		"page_size negative":    "?page_size=-5",
		"broken cursor":         "?cursor=not-a-cursor",
		"cursor wrong content":  "?cursor=" + "YWJj", // "abc"
		"unknown category":      "?category=bogus",
		"unknown outcome":       "?outcome=bogus",
		"ip not an address":     "?ip=999.1.1.1",
		"user far too long":     "?user=" + strings.Repeat("a", 101),
		"q far too long":        "?q=" + strings.Repeat("a", 101),
		"only from, over range": "?from=" + rfc(-200*24*time.Hour),
	}
	for name, q := range bad {
		t.Run(name, func(t *testing.T) {
			want(t, env.Do(t, auditViewer, "GET", "/api/audit/events"+q, nil), 400)
			want(t, env.Do(t, auditViewer, "GET", "/api/audit/export"+q, nil), 400)
		})
	}
	// exactly 92 days is allowed
	want(t, env.Do(t, auditViewer, "GET", "/api/audit/events?from="+rfc(-92*24*time.Hour)+"&to="+rfc(0), nil), 200)
	want(t, env.Do(t, auditViewer, "GET", "/api/audit/events?page_size=100", nil), 200)
	for _, bad := range []string{"abc", "0", "-1"} {
		want(t, env.Do(t, auditViewer, "GET", "/api/audit/events/"+bad, nil), 400)
	}
	want(t, env.Do(t, auditViewer, "GET", "/api/audit/events/1?occurred_at=garbage", nil), 400)
	want(t, env.Do(t, auditViewer, "GET", "/api/audit/events/99999999", nil), 404)
}

func TestAuditViewerFilters(t *testing.T) {
	env := testutil.New(t)
	ago := func(m int) time.Time { return time.Now().Add(-time.Duration(m) * time.Minute) }
	a := seedAudit(t, env, seedEvent{At: ago(1), UserID: "u-alice", UserName: "Alice Wong", Category: "write", Action: "update", Resource: "employees", ResourceID: "7", IP: "10.0.0.1", Path: "/api/employees/7"})
	b := seedAudit(t, env, seedEvent{At: ago(2), UserID: "u-bob", UserName: "Bob", Category: "read", Action: "list", Resource: "candidates", IP: "10.0.0.2", Query: "keyword=%E5%BC%A0%E4%B8%89"})
	c := seedAudit(t, env, seedEvent{At: ago(3), UserID: "u-bob", UserName: "Bob", Category: "read", Action: "view", Resource: "candidates/trash", IP: "10.0.0.2", Outcome: "denied"})
	d := seedAudit(t, env, seedEvent{At: ago(4), Category: "auth", Action: "login_failed", Outcome: "failure", IP: "203.0.113.9", Summary: "attempted 100% of the time"})
	e := seedAudit(t, env, seedEvent{At: ago(5), UserID: "u-eve", UserName: "Eve_x", Category: "export", Action: "export", Resource: "reports", IP: "2001:db8::1"})

	cases := []struct {
		name, q string
		want    []int
	}{
		{"no filter", "", []int{a, b, c, d, e}},
		{"category", "?category=read", []int{b, c}},
		{"action", "?action=update", []int{a}},
		{"outcome", "?outcome=denied", []int{c}},
		{"outcome failure", "?outcome=failure", []int{d}},
		{"user id exact", "?user=u-alice", []int{a}},
		{"user name part, any case", "?user=bOb", []int{b, c}},
		{"resource exact", "?resource=employees", []int{a}},
		{"resource also finds sub-resources", "?resource=candidates", []int{b, c}},
		{"resource sub-resource only", "?resource=candidates/trash", []int{c}},
		{"ip v4", "?ip=10.0.0.2", []int{b, c}},
		{"ip v6", "?ip=2001:db8::1", []int{e}},
		{"q in path", "?q=employees/7", []int{a}},
		{"q in query", "?q=keyword", []int{b}},
		{"q in summary", "?q=attempted", []int{d}},
		{"q percent is literal", "?q=" + url.QueryEscape("100%"), []int{d}},
		{"q percent alone is a literal, not a wildcard", "?q=" + url.QueryEscape("%"), []int{b, d}}, // only the rows that contain a '%' character
		{"q underscore is literal", "?q=" + url.QueryEscape("_"), []int{}},
		{"user underscore is literal", "?user=" + url.QueryEscape("Eve_"), []int{e}},
		{"combined", "?category=read&user=u-bob&outcome=denied", []int{c}},
		{"no match", "?user=nobody-at-all", []int{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ids(viewerList(t, env, tc.q)); !sameIDs(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	// SQL-looking input is only ever a value
	if got := ids(viewerList(t, env, "?user="+url.QueryEscape("x' OR '1'='1"))); len(got) != 0 {
		t.Errorf("injection matched %v", got)
	}
	// newest first
	got := ids(viewerList(t, env, ""))
	for i, want := range []int{a, b, c, d, e} {
		if got[i] != want {
			t.Errorf("order: %v", got)
			break
		}
	}
}

func TestAuditViewerDefaultsToTheLastSevenDays(t *testing.T) {
	env := testutil.New(t)
	recent := seedAudit(t, env, seedEvent{At: time.Now().Add(-3 * 24 * time.Hour)})
	old := seedAudit(t, env, seedEvent{At: time.Now().Add(-10 * 24 * time.Hour)})
	if got := ids(viewerList(t, env, "")); !sameIDs(got, []int{recent}) {
		t.Errorf("default range: %v", got)
	}
	from := url.QueryEscape(time.Now().Add(-30 * 24 * time.Hour).UTC().Format(time.RFC3339))
	if got := ids(viewerList(t, env, "?from="+from)); !sameIDs(got, []int{recent, old}) {
		t.Errorf("explicit from: %v", got)
	}
	// "to" bounds it too: an event after it is not shown
	to := url.QueryEscape(time.Now().Add(-5 * 24 * time.Hour).UTC().Format(time.RFC3339))
	if got := ids(viewerList(t, env, "?from="+from+"&to="+to)); !sameIDs(got, []int{old}) {
		t.Errorf("explicit to: %v", got)
	}
}

// Keyset pagination: no event twice, none missing, even when many share one timestamp.
func TestAuditViewerPagination(t *testing.T) {
	env := testutil.New(t)
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	var all []int
	for i := 0; i < 120; i++ {
		at := base.Add(time.Duration(i/4) * time.Second) // four events per timestamp
		all = append(all, seedAudit(t, env, seedEvent{At: at, UserID: "pager"}))
	}
	seen := map[int]bool{}
	var order []int
	cursor, pages := "", 0
	for {
		q := "?page_size=50"
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		p := viewerList(t, env, q)
		pages++
		if len(p.Items) > 50 {
			t.Fatalf("page of %d", len(p.Items))
		}
		for _, id := range ids(p) {
			if seen[id] {
				t.Fatalf("event %d appears twice", id)
			}
			seen[id] = true
			order = append(order, id)
		}
		if !p.HasMore {
			if p.NextCursor != "" {
				t.Error("the last page has no next cursor")
			}
			break
		}
		if p.NextCursor == "" {
			t.Fatal("more pages but no cursor")
		}
		cursor = p.NextCursor
		if pages > 5 {
			t.Fatal("too many pages")
		}
	}
	if pages != 3 || len(seen) != 120 {
		t.Fatalf("pages=%d seen=%d, want 3 pages and 120 events", pages, len(seen))
	}
	for _, id := range all {
		if !seen[id] {
			t.Errorf("event %d missing", id)
		}
	}
	// strictly newest first, ties broken by id descending
	for i := 1; i < len(order); i++ {
		var prevAt, at time.Time
		env.Pool.QueryRow(context.Background(), `SELECT occurred_at FROM audit_events WHERE id=$1`, order[i-1]).Scan(&prevAt)
		env.Pool.QueryRow(context.Background(), `SELECT occurred_at FROM audit_events WHERE id=$1`, order[i]).Scan(&at)
		if at.After(prevAt) || (at.Equal(prevAt) && order[i] > order[i-1]) {
			t.Fatalf("order broken at %d: %d then %d", i, order[i-1], order[i])
		}
	}
	// an exactly full last page does not promise more
	p := viewerList(t, env, "?page_size=100&user=pager")
	if !p.HasMore || len(p.Items) != 100 {
		t.Errorf("100 of 120: %+v", p.HasMore)
	}
	p = viewerList(t, env, "?page_size=100&user=pager&cursor="+url.QueryEscape(p.NextCursor))
	if p.HasMore || len(p.Items) != 20 {
		t.Errorf("the rest: has_more=%v items=%d", p.HasMore, len(p.Items))
	}
}

func TestAuditViewerListShape(t *testing.T) {
	env := testutil.New(t)
	seedAudit(t, env, seedEvent{UserID: "u1", UserName: "N", IP: "10.1.1.1", Resource: "employees", ResourceID: "3", Path: "/api/employees/3", Summary: "s"})
	anon := seedAudit(t, env, seedEvent{Outcome: "denied"})
	p := viewerList(t, env, "")
	for _, it := range p.Items {
		for _, k := range []string{"id", "occurred_at", "category", "action", "outcome", "user_id", "user_name", "ip", "method", "route",
			"resource", "resource_id", "status", "duration_ms", "repeat_count", "summary"} {
			if _, ok := it[k]; !ok {
				t.Errorf("item lacks %q: %v", k, it)
			}
		}
		if idOf(it) == anon && (it["user_id"] != nil || it["ip"] != nil) {
			t.Errorf("an anonymous event has null user and ip: %v", it)
		}
	}
	if _, has := p.Items[0]["details"]; has {
		t.Error("the list stays compact; details are in the detail view")
	}
}

func TestAuditViewerDetail(t *testing.T) {
	env := testutil.New(t)
	at := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	id := seedAudit(t, env, seedEvent{At: at, UserID: "u1", UserName: "N", IP: "10.1.1.1", Resource: "employees", ResourceID: "3", Path: "/api/employees/3", Query: "a=b"})
	r := env.Do(t, auditViewer, "GET", "/api/audit/events/"+strconv.Itoa(id), nil)
	want(t, r, 200)
	m := r.Map(t)
	if int(m["id"].(float64)) != id || m["user_agent"] != "seed-agent" || m["path"] != "/api/employees/3" || m["query"] != "a=b" {
		t.Errorf("%v", m)
	}
	if d, _ := m["details"].(map[string]any); d["k"] != "v" {
		t.Errorf("details: %v", m["details"])
	}
	if roles, _ := m["roles"].([]any); len(roles) != 1 || roles[0] != "admin" {
		t.Errorf("roles: %v", m["roles"])
	}
	// the partition hint finds it too; a wrong time does not
	hint := url.QueryEscape(at.UTC().Format(time.RFC3339Nano))
	want(t, env.Do(t, auditViewer, "GET", "/api/audit/events/"+strconv.Itoa(id)+"?occurred_at="+hint, nil), 200)
	wrong := url.QueryEscape(at.Add(-time.Hour).UTC().Format(time.RFC3339Nano))
	want(t, env.Do(t, auditViewer, "GET", "/api/audit/events/"+strconv.Itoa(id)+"?occurred_at="+wrong, nil), 404)
}

func parseCSV(t *testing.T, body []byte) [][]string {
	t.Helper()
	if !strings.HasPrefix(string(body), "\xEF\xBB\xBF") {
		t.Fatalf("the CSV must start with a UTF-8 BOM (Excel), starts with %q", body[:min(10, len(body))])
	}
	recs, err := csv.NewReader(strings.NewReader(string(body[3:]))).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	return recs
}

func TestAuditViewerExportCSV(t *testing.T) {
	env := testutil.New(t)
	seedAudit(t, env, seedEvent{At: time.Now().Add(-1 * time.Minute), UserID: "u1", UserName: "=HYPERLINK(\"http://evil\")", Resource: "employees", Query: "q=@sum"})
	seedAudit(t, env, seedEvent{At: time.Now().Add(-2 * time.Minute), UserID: "u2", UserName: "Zhang, \"San\"\nLine2", Resource: "clients"})
	seedAudit(t, env, seedEvent{At: time.Now().Add(-3 * time.Minute), UserID: "u2", UserName: "中文名", Resource: "clients"})

	r := env.Do(t, auditViewer, "GET", "/api/audit/export", nil)
	want(t, r, 200)
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("content type %q", ct)
	}
	if cd := r.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Errorf("content disposition %q", cd)
	}
	if r.Header.Get("X-Audit-Truncated") != "" {
		t.Error("not truncated")
	}
	recs := parseCSV(t, r.Body)
	if len(recs) != 4 || recs[0][0] != "id" || recs[0][3] != "action" {
		t.Fatalf("header + 3 rows expected, got %d records: %v", len(recs), recs[0])
	}
	if !strings.HasPrefix(recs[1][6], "'=") || !strings.HasPrefix(recs[1][17], "'q=") && recs[1][17] != "q=@sum" {
		t.Errorf("a cell that starts like a formula is neutralised: %q / %q", recs[1][6], recs[1][17])
	}
	if recs[2][6] != "Zhang, \"San\"\nLine2" || recs[3][6] != "中文名" {
		t.Errorf("quoting and unicode must survive: %q %q", recs[2][6], recs[3][6])
	}

	// the filter applies to the export
	r = env.Do(t, auditViewer, "GET", "/api/audit/export?resource=clients", nil)
	if recs := parseCSV(t, r.Body); len(recs) != 3 {
		t.Errorf("filtered export has %d records", len(recs))
	}
}

func TestAuditViewerExportIsCappedAndSaysSo(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO audit_events (occurred_at, category, action, outcome, user_id, route, path, status)
		SELECT now() - (g || ' milliseconds')::interval, 'read', 'list', 'success', 'bulk', '/api/x', '/api/x', 200
		FROM generate_series(1, 50001) g`)
	r := env.Do(t, auditViewer, "GET", "/api/audit/export", nil)
	want(t, r, 200)
	if r.Header.Get("X-Audit-Truncated") != "true" {
		t.Error("an export cut at the cap says so in X-Audit-Truncated")
	}
	if recs := parseCSV(t, r.Body); len(recs) != 50001 { // header + 50000
		t.Fatalf("got %d records, want 50001", len(recs))
	}
}

func TestAuditViewingIsItselfAudited(t *testing.T) {
	env := testutil.New(t)
	seedAudit(t, env, seedEvent{UserID: "x"})
	viewerList(t, env, "?q=anything")
	want(t, env.Do(t, auditViewer, "GET", "/api/audit/export", nil), 200)
	want(t, env.Do(t, testutil.User("t-full"), "GET", "/api/audit/events", nil), 403) // an attempt is recorded too

	rows := auditRows(t, env, "resource LIKE 'audit%' AND user_id IS NOT NULL")
	got := map[string]auditRow{}
	for _, r := range rows {
		got[r.Route+" "+r.Outcome] = r
	}
	if r, ok := got["/api/audit/events success"]; !ok || r.Category != "read" || r.Action != "list" || s(r.UserID) != "t-audit" || !strings.Contains(r.Query, "q=anything") {
		t.Errorf("viewing the log is a read of audit/events: %+v", got)
	}
	if r, ok := got["/api/audit/export success"]; !ok || r.Category != "export" || r.Action != "export" {
		t.Errorf("the CSV is an export: %+v", got)
	}
	if r, ok := got["/api/audit/events denied"]; !ok || s(r.UserID) != "t-full" {
		t.Errorf("a refused attempt is recorded: %+v", got)
	}
}

func TestAuditViewerStatus(t *testing.T) {
	env := testutil.New(t)
	seedAudit(t, env, seedEvent{At: time.Now().Add(-2 * time.Hour)})
	r := env.Do(t, auditViewer, "GET", "/api/audit/status", nil)
	want(t, r, 200)
	m := r.Map(t)
	if m["enabled"] != true || m["log_reads"] != true || m["retention_days"].(float64) != 365 {
		t.Errorf("%v", m)
	}
	if m["oldest_event_at"] == nil {
		t.Error("oldest_event_at")
	}
	c := m["counters"].(map[string]any)
	for _, k := range []string{"enqueued", "written", "dropped_read", "failed_batches", "spilled_to_log"} {
		if _, ok := c[k]; !ok {
			t.Errorf("counter %q missing: %v", k, c)
		}
	}
	if _, ok := m["queue_depth"]; !ok {
		t.Error("queue_depth")
	}
}

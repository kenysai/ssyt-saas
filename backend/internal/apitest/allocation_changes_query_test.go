//go:build integration

package apitest

import (
	"net/url"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// seedLog inserts a log row directly (the tests of the query do not make their data through the writers).
type seedRow struct {
	action, employee, no, project, toProject, remark, operator, source, occurred, effective string
	employeeID, projectID, toProjectID                                                      int
}

func (f *allocFixture) seed(t *testing.T, r seedRow) {
	t.Helper()
	nz := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	nzi := func(n int) any {
		if n == 0 {
			return nil
		}
		return n
	}
	if r.source == "" {
		r.source = "live"
	}
	f.env.Exec(t, `INSERT INTO assignment_change_logs (occurred_at, action, employee_id, employee_name, employee_no,
			project_id, project_name, to_project_id, to_project_name, effective_date, remark, operator_name, source)
		VALUES ($1::timestamptz, $2, $3, $4, $5, $6, $7, $8, $9, $10::date, $11, $12, $13)`,
		r.occurred, r.action, r.employeeID, r.employee, nz(r.no), nzi(r.projectID), nz(r.project), nzi(r.toProjectID), nz(r.toProject),
		nz(r.effective), nz(r.remark), nz(r.operator), r.source)
}

func (f *allocFixture) changes(t *testing.T, who testutil.Identity, query string) page {
	t.Helper()
	return listPage(t, f.env.Do(t, who, "GET", "/api/allocations/changes?"+query, nil))
}

// changeEmployees returns the "<employee>/<action>" of each row, in order, to compare lists compactly.
func rowKeys(p page) []string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it["employee_name"].(string)+"/"+it["action"].(string))
	}
	return out
}

func sameKeys(t *testing.T, label string, p page, want ...string) {
	t.Helper()
	got := rowKeys(p)
	if len(got) != len(want) || p.Total != len(want) {
		t.Fatalf("%s: got %v (total %d), want %v", label, got, p.Total, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: got %v, want %v", label, got, want)
		}
	}
}

// Five rows with edges that tell the filters apart (times are Beijing times, +08).
func seedFive(t *testing.T, f *allocFixture) {
	f.seed(t, seedRow{action: "join", employee: "张三", no: "S1", employeeID: 1, projectID: 10, project: "Alpha_核心", operator: "Ann", occurred: "2024-03-01 00:30+08", effective: "2024-03-01"})
	f.seed(t, seedRow{action: "transfer", employee: "李四", no: "S2", employeeID: 2, projectID: 11, project: "Beta", toProjectID: 12, toProject: "Gamma 100%", operator: "Ann", occurred: "2024-03-31 23:30+08", effective: "2024-03-15"})
	f.seed(t, seedRow{action: "leave", employee: "张三", no: "S1", employeeID: 1, projectID: 10, project: "Alpha_核心", operator: "Bob", remark: "合同到期 100%", occurred: "2024-04-01 00:30+08", effective: "2024-04-01"})
	f.seed(t, seedRow{action: "join", employee: "王五", no: "S3", employeeID: 3, projectID: 13, project: "AlphaX", remark: "1000 units", source: "backfill", occurred: "2023-01-01 10:00+08", effective: "2023-01-01"})
	f.seed(t, seedRow{action: "remark", employee: "张三", no: "S1", employeeID: 1, remark: "note only", operator: "Ann", occurred: "2024-05-01 10:00+08"})
}

func TestChangeQueryFilters(t *testing.T) {
	f := newAlloc(t)
	seedFive(t, f)
	admin := testutil.Admin
	q := func(label, query string, want ...string) {
		t.Helper()
		sameKeys(t, label, f.changes(t, admin, query), want...)
	}

	q("default order is newest first", "", "张三/remark", "张三/leave", "李四/transfer", "张三/join", "王五/join")
	q("project, case-insensitive and partial", "project=alpha", "张三/leave", "张三/join", "王五/join")
	q("an underscore in the text is not a wildcard", "project="+url.QueryEscape("alpha_"), "张三/leave", "张三/join")
	q("project matches the target of a transfer", "project=gamma", "李四/transfer")
	q("a percent sign is not a wildcard", "project="+url.QueryEscape("100%"), "李四/transfer")
	q("remark text, % literal", "remark="+url.QueryEscape("100%"), "张三/leave")
	q("employee by name", "employee="+url.QueryEscape("张"), "张三/remark", "张三/leave", "张三/join")
	q("employee by number, any case", "employee=s2", "李四/transfer")
	q("project_id also matches the target project", "project_id=12", "李四/transfer")
	q("project_id", "project_id=10", "张三/leave", "张三/join")
	q("employee_id", "employee_id=3", "王五/join")
	q("several actions", "action=join,leave", "张三/leave", "张三/join", "王五/join")
	q("one action", "action=transfer", "李四/transfer")
	q("operator", "operator=bob", "张三/leave")
	q("only rows with a remark", "has_remark=true", "张三/remark", "张三/leave", "王五/join")
	q("has_remark=false means no restriction", "has_remark=false", "张三/remark", "张三/leave", "李四/transfer", "张三/join", "王五/join")
	q("source backfill", "source=backfill", "王五/join")
	q("source live", "source=live", "张三/remark", "张三/leave", "李四/transfer", "张三/join")
	// 03-01 .. 03-31 Beijing: includes 00:30 on the 1st and 23:30 on the 31st, not 00:30 on April 1st
	q("date range is by Beijing day", "start_date=2024-03-01&end_date=2024-03-31", "李四/transfer", "张三/join")
	q("only a start date", "start_date=2024-04-01", "张三/remark", "张三/leave")
	q("only an end date", "end_date=2023-12-31", "王五/join")
	q("filters combine", "project=alpha&action=leave&operator=bob", "张三/leave")
	q("nothing matches", "project=nothing-like-this")

	q("sort by effective date, newest first, undated last", "sort=effective_date", "张三/leave", "李四/transfer", "张三/join", "王五/join", "张三/remark")
	q("sort by effective date, oldest first, undated still last", "sort=effective_date&order=asc", "王五/join", "张三/join", "李四/transfer", "张三/leave", "张三/remark")
	q("oldest first by time", "order=asc", "王五/join", "张三/join", "李四/transfer", "张三/leave", "张三/remark")

	p := f.changes(t, admin, "page_size=2&page=2")
	if p.Total != 5 || p.Page != 2 || p.PageSize != 2 || len(p.Items) != 2 || rowKeys(p)[0] != "李四/transfer" || rowKeys(p)[1] != "张三/join" {
		t.Fatalf("page 2: %v total=%d page=%d size=%d", rowKeys(p), p.Total, p.Page, p.PageSize)
	}
	if p = f.changes(t, admin, "page_size=5000"); p.PageSize != 1000 || len(p.Items) != 5 {
		t.Fatalf("page size is capped at 1000: %d", p.PageSize)
	}
	if p = f.changes(t, admin, "page=9"); len(p.Items) != 0 || p.Total != 5 {
		t.Fatalf("a page past the end is empty: %v", p)
	}

	for _, bad := range []string{
		"action=join,fly", "start_date=2024-3-1", "end_date=tomorrow", "start_date=2024-04-02&end_date=2024-04-01",
		"project_id=abc", "employee_id=-1", "has_remark=maybe", "source=other", "sort=id", "order=sideways",
	} {
		want(t, f.env.Do(t, admin, "GET", "/api/allocations/changes?"+bad, nil), 400)
	}
}

func TestChangeQueryItemShape(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))
	p := f.changes(t, testutil.Admin, "")
	if len(p.Items) != 1 {
		t.Fatalf("items: %v", p.Items)
	}
	it := p.Items[0]
	for _, k := range []string{"id", "occurred_at", "action", "employee_id", "employee_name", "employee_no", "project_id", "project_name",
		"to_project_id", "to_project_name", "assignment_id", "related_assignment_ids", "batch_id", "effective_date", "before", "after",
		"remark", "operator_id", "operator_name", "source"} {
		if _, ok := it[k]; !ok {
			t.Errorf("missing field %q in %v", k, it)
		}
	}
	if it["assignment_id"] != float64(a) || it["source"] != "live" || it["effective_date"] != "2024-01-01" || it["employee_name"] != "E" {
		t.Fatalf("item: %v", it)
	}
	if rel, ok := it["related_assignment_ids"].([]any); !ok || len(rel) != 0 {
		t.Fatalf("related_assignment_ids must be an empty list, not null: %v", it["related_assignment_ids"])
	}
}

// What was recorded stays findable and readable under the names of that time.
func TestChangeQuerySurvivesRenamesAndDeletes(t *testing.T) {
	f := newAlloc(t)
	f.join(t, f.p1, "2024-01-01", 100, nil)
	f.env.Exec(t, `UPDATE projects SET name='Renamed', deleted_at=NOW() WHERE id=$1`, f.p1)
	f.env.Exec(t, `UPDATE employees SET name='Renamed Person', deleted_at=NOW() WHERE id=$1`, f.emp)

	for _, query := range []string{"project=p1", "employee=e", "employee_id=" + itoa(f.emp), "project_id=" + itoa(f.p1)} {
		p := f.changes(t, testutil.Admin, query)
		if p.Total != 1 || p.Items[0]["project_name"] != "P1" || p.Items[0]["employee_name"] != "E" {
			t.Fatalf("%s: %v", query, p.Items)
		}
	}
	if p := f.changes(t, testutil.Admin, "project=renamed"); p.Total != 0 {
		t.Fatal("the new name is not what the row was recorded under")
	}
}

func TestChangePermissions(t *testing.T) {
	f := newAlloc(t)
	f.env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_alloc_view','t_alloc_view','',false,'all')
		ON CONFLICT (code) DO NOTHING`)
	f.env.Exec(t, `DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code='t_alloc_view')`)
	f.env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code='t_alloc_view' AND p.code='allocation:view'`)
	viewer := f.env.CreateUser(t, "u-viewer", 0, "t_alloc_view")
	body := map[string]any{"employee_id": f.emp, "remark": "hello"}

	get := func(who testutil.Identity) *testutil.Resp {
		return f.env.Do(t, who, "GET", "/api/allocations/changes", nil)
	}
	post := func(who testutil.Identity) *testutil.Resp {
		return f.env.Do(t, who, "POST", "/api/allocations/changes/remarks", body)
	}
	want(t, get(testutil.Anonymous), 401)
	want(t, get(testutil.User("t-none")), 403)
	want(t, get(viewer), 200)
	want(t, get(testutil.User("t-full")), 200)
	want(t, get(testutil.Admin), 200)

	want(t, post(testutil.Anonymous), 401)
	want(t, post(testutil.User("t-none")), 403)
	want(t, post(viewer), 403) // may read, may not write
	if f.logCount(t) != 0 {
		t.Fatal("refused remarks must not be stored")
	}
	want(t, post(testutil.User("t-full")), 201)
	want(t, post(testutil.Admin), 201)
}

func TestChangeAddRemark(t *testing.T) {
	f := newAlloc(t)
	a := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	otherEmp := f.env.Employee(t, "Other")
	otherAssignment := f.env.Assignment(t, otherEmp, f.p2, 100, "2024-01-01", "")
	post := func(body map[string]any) *testutil.Resp {
		return f.env.Do(t, testutil.User("t-full"), "POST", "/api/allocations/changes/remarks", body)
	}

	// a remark on a person, no project
	r := post(map[string]any{"employee_id": f.emp, "remark": "  customer asked for two more weeks  "})
	want(t, r, 201)
	m := r.Map(t)
	if m["action"] != "remark" || m["remark"] != "customer asked for two more weeks" || m["employee_name"] != "E" ||
		m["project_id"] != nil || m["assignment_id"] != nil || m["operator_id"] != "t-full" || m["operator_name"] != "Test Full" || m["source"] != "live" {
		t.Fatalf("created item: %v", m)
	}
	l := oneLog(t, f.logs(t, "action = 'remark'"), "remark")
	if str(l.Remark) != "customer asked for two more weeks" || l.ProjectID != nil || l.Before != nil || l.After != nil || l.ID != int64(m["id"].(float64)) {
		t.Fatalf("row: %+v", l)
	}

	// on a project, and on an assignment (the project follows from it)
	r = post(map[string]any{"employee_id": f.emp, "project_id": f.p2, "remark": "p2 note"})
	want(t, r, 201)
	if m = r.Map(t); m["project_name"] != "P2" || m["assignment_id"] != nil {
		t.Fatalf("project remark: %v", m)
	}
	r = post(map[string]any{"employee_id": f.emp, "assignment_id": a, "remark": "assignment note"})
	want(t, r, 201)
	if m = r.Map(t); m["project_name"] != "P1" || m["assignment_id"] != float64(a) {
		t.Fatalf("assignment remark: %v", m)
	}
	want(t, post(map[string]any{"employee_id": f.emp, "assignment_id": a, "project_id": f.p1, "remark": "both, consistent"}), 201)
	// 500 characters is the limit, counted in characters
	want(t, post(map[string]any{"employee_id": f.emp, "remark": strings.Repeat("备", 500)}), 201)
	base := f.logCount(t)

	cases := []struct {
		name   string
		body   map[string]any
		status int
	}{
		{"blank remark", map[string]any{"employee_id": f.emp, "remark": "   "}, 400},
		{"no remark", map[string]any{"employee_id": f.emp}, 400},
		{"too long", map[string]any{"employee_id": f.emp, "remark": strings.Repeat("备", 501)}, 400},
		{"no employee", map[string]any{"remark": "x"}, 400},
		{"assignment of another employee", map[string]any{"employee_id": f.emp, "assignment_id": otherAssignment, "remark": "x"}, 400},
		{"assignment of another project", map[string]any{"employee_id": f.emp, "assignment_id": a, "project_id": f.p2, "remark": "x"}, 400},
		{"unknown employee", map[string]any{"employee_id": 99999, "remark": "x"}, 404},
		{"unknown project", map[string]any{"employee_id": f.emp, "project_id": 99999, "remark": "x"}, 404},
		{"unknown assignment", map[string]any{"employee_id": f.emp, "assignment_id": 99999, "remark": "x"}, 404},
	}
	for _, c := range cases {
		if r := post(c.body); r.Status != c.status {
			t.Errorf("%s: want %d, got %s", c.name, c.status, r)
		}
	}
	f.env.Exec(t, `UPDATE employees SET deleted_at=NOW() WHERE id=$1`, otherEmp)
	want(t, post(map[string]any{"employee_id": otherEmp, "remark": "x"}), 404)
	if f.logCount(t) != base {
		t.Fatalf("refused remarks must store nothing: %d -> %d", base, f.logCount(t))
	}

	// remarks are append-only: there is no way to change or remove one
	id := itoa(int(l.ID))
	for _, method := range []string{"PUT", "PATCH", "DELETE"} {
		for _, path := range []string{"/api/allocations/changes/remarks/" + id, "/api/allocations/changes/" + id} {
			if s := f.env.Do(t, testutil.Admin, method, path, map[string]any{"remark": "edited"}).Status; s != 404 && s != 405 {
				t.Errorf("%s %s answered %d; remarks must not be editable or deletable", method, path, s)
			}
		}
	}
	if got := f.logs(t, "id = $1", l.ID); len(got) != 1 || str(got[0].Remark) != "customer asked for two more weeks" {
		t.Fatal("the remark must be unchanged")
	}
}

// A history row stays on record when its project is deleted later, and a remark can still be added to it (as to a
// row of a withdrawn assignment). Each "not found" says which of the three was not found, so the screen can say so.
func TestChangeAddRemarkOnADeletedProject(t *testing.T) {
	f := newAlloc(t)
	a := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	f.env.Exec(t, `UPDATE projects SET deleted_at=NOW() WHERE id=$1`, f.p1)
	post := func(body map[string]any) *testutil.Resp {
		return f.env.Do(t, testutil.User("t-full"), "POST", "/api/allocations/changes/remarks", body)
	}

	r := post(map[string]any{"employee_id": f.emp, "project_id": f.p1, "assignment_id": a, "remark": "after the project closed"})
	want(t, r, 201)
	if m := r.Map(t); m["project_id"] != float64(f.p1) || m["project_name"] != "P1" || m["assignment_id"] != float64(a) {
		t.Fatalf("created item: %v", m)
	}
	want(t, post(map[string]any{"employee_id": f.emp, "project_id": f.p1, "remark": "project only"}), 201)
	if rows := f.logs(t, "action = 'remark' AND project_id = $1", f.p1); len(rows) != 2 || str(rows[0].ProjectName) != "P1" {
		t.Fatalf("stored rows: %+v", rows)
	}

	// what was not found is told apart by the code
	gone := f.env.Employee(t, "Gone")
	f.env.Exec(t, `UPDATE employees SET deleted_at=NOW() WHERE id=$1`, gone)
	base := f.logCount(t)
	for _, c := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"unknown employee", map[string]any{"employee_id": 99999, "remark": "x"}, "ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND"},
		{"deleted employee", map[string]any{"employee_id": gone, "remark": "x"}, "ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND"},
		{"unknown project", map[string]any{"employee_id": f.emp, "project_id": 99999, "remark": "x"}, "ALLOCATION_CHANGE_PROJECT_NOT_FOUND"},
		{"unknown assignment", map[string]any{"employee_id": f.emp, "assignment_id": 99999, "remark": "x"}, "ALLOCATION_CHANGE_ASSIGNMENT_NOT_FOUND"},
	} {
		r := post(c.body)
		if r.Status != 404 || errCode(t, r) != c.code {
			t.Errorf("%s: want 404 %s, got %s", c.name, c.code, r)
		}
	}
	if f.logCount(t) != base {
		t.Fatalf("refused remarks must store nothing: %d -> %d", base, f.logCount(t))
	}
	// out of scope is "employee not found" too: nothing is told about people the account may not see
	s := newScopeFixture(t)
	r = s.env.Do(t, s.scoped, "POST", "/api/allocations/changes/remarks", map[string]any{"employee_id": s.outsideRoot, "remark": "x"})
	if r.Status != 404 || errCode(t, r) != "ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND" {
		t.Fatalf("out of scope: %s", r)
	}
	if n := s.env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs`); n != 0 {
		t.Fatalf("a refused remark must store nothing (%d rows)", n)
	}
}

func TestChangeDepartmentScope(t *testing.T) {
	s := newScopeFixture(t)
	f := &allocFixture{env: s.env}
	for _, e := range []struct {
		id   int
		name string
	}{{s.me, "me"}, {s.sub, "sub"}, {s.outsideRoot, "root"}, {s.outsideSibling, "sibling"}} {
		f.seed(t, seedRow{action: "join", employee: e.name, employeeID: e.id, projectID: s.project, project: "P1", occurred: "2024-03-01 10:00+08", effective: "2024-03-01"})
	}
	nodept := s.env.CreateUser(t, "u-nodept", 0, "t_alloc_dept")

	// the people of its departments, plus the history of the projects in its reach: P1 is in the BU, so the two
	// people of another department on it come with it (doc/data-scope-design.md §3.3)
	if p := f.changes(t, s.scoped, ""); p.Total != 4 || !sameKeySet(rowKeys(p), "me/join", "sub/join", "root/join", "sibling/join") {
		t.Fatalf("a scoped account sees its own department and below, and its projects: %v total=%d", rowKeys(p), p.Total)
	}
	if p := f.changes(t, s.everyone, ""); p.Total != 4 {
		t.Fatalf("an account with scope all sees everybody: %d", p.Total)
	}
	if p := f.changes(t, nodept, ""); p.Total != 0 || len(p.Items) != 0 {
		t.Fatalf("an account without a department sees nobody: %v", p)
	}
	// a person of another department on another BU's project is outside both dimensions: no filter finds them
	otherBU := s.env.Department(t, "T-OtherBU", 0)
	ghost := s.env.Employee(t, "ghost", otherBU)
	otherProj := s.env.Project(t, s.env.Client(t, "C2"), "P2", "P2")
	s.env.Exec(t, `UPDATE projects SET bu_id = $1 WHERE id = $2`, otherBU, otherProj)
	f.seed(t, seedRow{action: "join", employee: "ghost", employeeID: ghost, projectID: otherProj, project: "P2", occurred: "2024-03-01 10:00+08", effective: "2024-03-01"})
	for _, q := range []string{"employee_id=" + itoa(ghost), "employee=ghost", "project=P2"} {
		if p := f.changes(t, s.scoped, q); p.Total != 0 {
			t.Fatalf("%s: %v", q, rowKeys(p))
		}
	}
	// while the history of a project in reach is theirs, lent people included
	if p := f.changes(t, s.scoped, "employee_id="+itoa(s.outsideSibling)); p.Total != 1 || !sameKeySet(rowKeys(p), "sibling/join") {
		t.Fatalf("the history of a project in reach: %v", rowKeys(p))
	}

	post := func(emp int) *testutil.Resp {
		return s.env.Do(t, s.scoped, "POST", "/api/allocations/changes/remarks", map[string]any{"employee_id": emp, "remark": "x"})
	}
	base := f.logCount(t)
	want(t, post(s.outsideRoot), 404)
	want(t, post(s.outsideSibling), 404)
	want(t, s.env.Do(t, nodept, "POST", "/api/allocations/changes/remarks", map[string]any{"employee_id": s.me, "remark": "x"}), 404)
	if f.logCount(t) != base {
		t.Fatal("a remark outside the scope must not be stored")
	}
	want(t, post(s.me), 201)
	want(t, post(s.sub), 201)
	want(t, s.env.Do(t, s.everyone, "POST", "/api/allocations/changes/remarks", map[string]any{"employee_id": s.outsideRoot, "remark": "x"}), 201) // scope all: anybody
}

func sameKeySet(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, g := range got {
		seen[g] = true
	}
	for _, w := range want {
		if !seen[w] {
			return false
		}
	}
	return true
}

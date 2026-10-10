//go:build integration

package apitest

import (
	"fmt"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type reportFixture struct {
	env                    *testutil.Env
	root, child            int
	alice, bob, carol      int
	p1, p2                 int
	job1, job2             int
	reports, dashboardOnly testutil.Identity
}

// newReportFixture builds: departments Root>Child; Alice (Root, parallel P1+P2 => 200), Bob (Child
// primary, also a secondary Root membership; P1 100), Carol (Root, hired 2025-03-15, P1 100);
// P1 active, P2 completed; two jobs with candidates; one pending approval.
func newReportFixture(t *testing.T) *reportFixture {
	env := testutil.New(t)
	f := &reportFixture{env: env}
	f.root = env.Department(t, "R-Root", 0)
	f.child = env.Department(t, "R-Child", f.root)
	f.alice = env.Employee(t, "Alice", f.root)
	f.bob = env.Employee(t, "Bob", f.child, f.root) // primary = Child, secondary = Root
	f.carol = env.Employee(t, "Carol", f.root)
	env.Exec(t, `UPDATE employees SET hire_date='2025-03-15' WHERE id=$1`, f.carol)

	c := env.Client(t, "Client")
	f.p1 = env.Project(t, c, "P1", "P1")
	f.p2 = env.Project(t, c, "P2", "P2")
	env.Exec(t, `UPDATE projects SET status='completed' WHERE id=$1`, f.p2)
	env.Assignment(t, f.alice, f.p1, 100, "2025-01-01", "")
	env.Assignment(t, f.alice, f.p2, 100, "2025-01-01", "")
	env.Assignment(t, f.bob, f.p1, 100, "2025-01-01", "")
	env.Assignment(t, f.carol, f.p1, 100, "2025-03-15", "")

	f.job1 = env.QueryInt(t, `INSERT INTO jobs (title, department_id, employment_type, status, headcount, filled_count)
		VALUES ('Job1',$1,'full_time','open',3,1) RETURNING id`, f.root)
	f.job2 = env.QueryInt(t, `INSERT INTO jobs (title, department_id, employment_type, status, headcount)
		VALUES ('Job2',$1,'full_time','closed',1) RETURNING id`, f.child)
	cand := func(name, status, created string, job int) int {
		id := env.QueryInt(t, `INSERT INTO candidates (name, phone, source, status, created_at, updated_at)
			VALUES ($1,'1','other',$2,$3,$3) RETURNING id`, name, status, created)
		if job > 0 {
			env.Exec(t, `INSERT INTO applications (candidate_id, job_id, status) VALUES ($1,$2,$3)`, id, job, status)
		}
		return id
	}
	cand("c-new1", "resume_uploaded", "2025-06-10", f.job1)
	cand("c-new2", "resume_uploaded", "2025-06-20", f.job1)
	cand("c-screen", "screening", "2025-05-15", f.job1)
	cand("c-hr", "hr_intview", "2025-05-15", f.job1)
	cand("c-proj", "project_intview", "2025-05-15", f.job1)
	cand("c-offer", "offer", "2025-05-15", f.job1)
	hired := cand("c-hired", "hired", "2025-05-15", f.job1)
	env.Exec(t, `UPDATE candidates SET updated_at='2025-06-05' WHERE id=$1`, hired)
	cand("c-rej", "rejected", "2025-05-15", f.job1)
	cand("c-job2", "screening", "2025-05-15", f.job2)
	deleted := cand("c-deleted", "resume_uploaded", "2025-06-12", f.job1)
	env.Exec(t, `UPDATE candidates SET deleted_at=now() WHERE id=$1`, deleted)

	env.Exec(t, `INSERT INTO approval_instances (business_type, business_id, approval_status) VALUES ('offer',1,'pending')`)

	grant := func(role, perm string) {
		env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ($1,$1,'',false,'all') ON CONFLICT (code) DO NOTHING`, role)
		env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id)
			SELECT r.id, p.id FROM roles r, permissions p WHERE r.code=$1 AND p.code=$2
			AND NOT EXISTS (SELECT 1 FROM role_permissions x WHERE x.role_id=r.id AND x.permission_id=p.id)`, role, perm)
	}
	// The report and dashboard APIs check data permissions (report:view, dashboard:view), not menu codes.
	grant("t_reports", "report:view")
	grant("t_dashboard", "dashboard:view")
	f.reports = env.CreateUser(t, "t-reports", 0, "t_reports")
	f.dashboardOnly = env.CreateUser(t, "t-dashboard", 0, "t_dashboard")
	return f
}

func (f *reportFixture) get(t *testing.T, id testutil.Identity, path string) *testutil.Resp {
	return f.env.Do(t, id, "GET", path, nil)
}

func (f *reportFixture) ok(t *testing.T, path string) map[string]any {
	t.Helper()
	r := f.get(t, testutil.Admin, path)
	want(t, r, 200)
	return r.Map(t)
}

func hasKeys(t *testing.T, m map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing field %q in %v", k, m)
		}
	}
}

func items(t *testing.T, m map[string]any) []map[string]any {
	t.Helper()
	hasKeys(t, m, "items", "total", "page", "page_size", "total_pages")
	var out []map[string]any
	for _, it := range m["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func byName(its []map[string]any, key, name string) map[string]any {
	for _, it := range its {
		if it[key] == name {
			return it
		}
	}
	return nil
}

func TestReportPermissionMatrix(t *testing.T) {
	f := newReportFixture(t)
	reportPaths := []string{
		"/api/reports/employee-allocation?month=2025-06",
		"/api/reports/project-summary",
		"/api/reports/department-summary",
		"/api/reports/recruitment-funnel",
	}
	dashPaths := []string{
		"/api/reports/dashboard",
		"/api/reports/monthly-trend?metric=active_employees&start_month=2025-05&end_month=2025-06",
	}
	all := append(append([]string{}, reportPaths...), dashPaths...)
	for _, p := range all {
		want(t, f.get(t, testutil.Anonymous, p), 401)
		want(t, f.get(t, testutil.User("t-none"), p), 403)
		want(t, f.get(t, testutil.Admin, p), 200)
		want(t, f.get(t, f.reports, p), 200)
	}
	for _, p := range dashPaths {
		want(t, f.get(t, f.dashboardOnly, p), 200)
	}
	for _, p := range reportPaths {
		want(t, f.get(t, f.dashboardOnly, p), 403)
	}
	// reports are read-only
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/reports/dashboard", nil), 404)
}

func TestReportDashboard(t *testing.T) {
	f := newReportFixture(t)
	d := f.ok(t, "/api/reports/dashboard")
	hasKeys(t, d, "stats", "allocation_summary", "project_status_distribution", "recruitment_pipeline")
	stats := d["stats"].(map[string]any)
	hasKeys(t, stats, "total_employees", "active_employees", "total_projects", "active_projects",
		"total_clients", "open_positions", "pending_approvals", "allocation_issues")
	exp := map[string]float64{"total_employees": 3, "active_employees": 3, "total_projects": 2, "active_projects": 1,
		"total_clients": 1, "open_positions": 1, "pending_approvals": 1, "allocation_issues": 1}
	for k, v := range exp {
		if stats[k].(float64) != v {
			t.Errorf("stats.%s = %v, want %v", k, stats[k], v)
		}
	}
	summary := d["allocation_summary"].([]any)
	if len(summary) == 0 {
		t.Fatal("allocation_summary empty")
	}
	hasKeys(t, summary[0].(map[string]any), "name", "employee_count", "avg_allocation")

	count := func(key, status string) float64 {
		for _, x := range d[key].([]any) {
			m := x.(map[string]any)
			hasKeys(t, m, "status", "count")
			if m["status"] == status {
				return m["count"].(float64)
			}
		}
		return -1
	}
	if count("project_status_distribution", "active") != 1 || count("project_status_distribution", "completed") != 1 {
		t.Errorf("project distribution wrong: %v", d["project_status_distribution"])
	}
	// the soft-deleted candidate is not counted: 2 resume_uploaded
	if count("recruitment_pipeline", "resume_uploaded") != 2 || count("recruitment_pipeline", "hired") != 1 {
		t.Errorf("pipeline wrong: %v", d["recruitment_pipeline"])
	}
}

func TestReportEmployeeAllocation(t *testing.T) {
	f := newReportFixture(t)
	m := f.ok(t, "/api/reports/employee-allocation?month=2025-06")
	its := items(t, m)
	if len(its) != 3 || m["total"].(float64) != 3 || m["total_pages"].(float64) != 1 {
		t.Fatalf("want 3 employees, got %v", m)
	}
	// sorted by employee name
	if its[0]["employee_name"] != "Alice" || its[1]["employee_name"] != "Bob" || its[2]["employee_name"] != "Carol" {
		t.Fatalf("not sorted by name: %v", its)
	}
	alice := its[0]
	hasKeys(t, alice, "employee_id", "employee_name", "employee_no", "department_name", "total_allocation",
		"project_count", "projects", "is_valid", "month", "period_start", "period_end", "months", "abnormal_months")
	if alice["total_allocation"].(float64) != 200 || alice["is_valid"] != false || alice["project_count"].(float64) != 2 {
		t.Fatalf("over-allocated Alice must show 200 / invalid: %v", alice)
	}
	if alice["department_name"] != "R-Root" || alice["month"] != "2025-06" || alice["period_start"] != "2025-06" ||
		alice["period_end"] != "2025-06" || alice["months"].(float64) != 1 || alice["employee_no"] == "" {
		t.Fatalf("meta wrong: %v", alice)
	}
	proj := alice["projects"].([]any)[0].(map[string]any)
	hasKeys(t, proj, "project_id", "project_name", "allocation")
	ab := alice["abnormal_months"].([]any)
	if len(ab) != 1 || ab[0].(map[string]any)["month"] != "2025-06" || ab[0].(map[string]any)["total_allocation"].(float64) != 200 {
		t.Fatalf("abnormal_months wrong: %v", ab)
	}
	bob := its[1]
	if bob["total_allocation"].(float64) != 100 || bob["is_valid"] != true || bob["department_name"] != "R-Child" ||
		len(bob["abnormal_months"].([]any)) != 0 {
		t.Fatalf("Bob wrong (primary dept must be Child): %v", bob)
	}

	// range: Carol (hired 2025-03-15) is only counted from March => 2 of 4 months; her first
	// month is partial (17/31 days = 55%), so the period is flagged abnormal for March
	m = f.ok(t, "/api/reports/employee-allocation?start_month=2025-01&end_month=2025-04")
	its = items(t, m)
	carol, alice := byName(its, "employee_name", "Carol"), byName(its, "employee_name", "Alice")
	if carol == nil || carol["months"].(float64) != 2 || carol["is_valid"] != false ||
		len(carol["abnormal_months"].([]any)) != 1 || carol["abnormal_months"].([]any)[0].(map[string]any)["month"] != "2025-03" {
		t.Fatalf("hire-date rule broken for Carol: %v", carol)
	}
	if alice["months"].(float64) != 4 || alice["total_allocation"].(float64) != 200 ||
		alice["period_start"] != "2025-01" || alice["period_end"] != "2025-04" || len(alice["abnormal_months"].([]any)) != 4 {
		t.Fatalf("Alice range wrong: %v", alice)
	}
	// a range ending before the hire month omits Carol entirely
	its = items(t, f.ok(t, "/api/reports/employee-allocation?start_month=2025-01&end_month=2025-02"))
	if byName(its, "employee_name", "Carol") != nil || len(its) != 2 {
		t.Fatalf("Carol must be absent before hire: %v", its)
	}
}

func TestReportEmployeeAllocationFiltersAndPaging(t *testing.T) {
	f := newReportFixture(t)
	base := "/api/reports/employee-allocation?month=2025-06"

	its := items(t, f.ok(t, fmt.Sprintf("%s&department_id=%d", base, f.child)))
	if len(its) != 1 || its[0]["employee_name"] != "Bob" {
		t.Fatalf("department filter (primary dept only): %v", its)
	}
	its = items(t, f.ok(t, fmt.Sprintf("%s&department_id=%d", base, f.root)))
	if len(its) != 2 { // Bob's secondary Root membership does not count
		t.Fatalf("root filter: %v", its)
	}
	its = items(t, f.ok(t, fmt.Sprintf("%s&employee_id=%d", base, f.carol)))
	if len(its) != 1 || its[0]["employee_name"] != "Carol" {
		t.Fatalf("employee filter: %v", its)
	}

	m := f.ok(t, base+"&page=2&page_size=2")
	if len(items(t, m)) != 1 || m["total"].(float64) != 3 || m["total_pages"].(float64) != 2 || m["page"].(float64) != 2 {
		t.Fatalf("paging: %v", m)
	}
	m = f.ok(t, base+"&page_size=500")
	if m["page_size"].(float64) != 100 {
		t.Fatalf("page_size must be clamped to 100: %v", m["page_size"])
	}
}

func TestReportRangeValidation(t *testing.T) {
	f := newReportFixture(t)
	for _, p := range []string{
		"/api/reports/employee-allocation?start_month=2025-01&end_month=2026-01", // 13 months
		"/api/reports/employee-allocation?start_month=2025-06&end_month=2025-01", // reversed
		"/api/reports/employee-allocation?start_month=2025-06",                   // half range
		"/api/reports/employee-allocation?month=2025-6",                          // bad format
		"/api/reports/employee-allocation",                                       // nothing
		"/api/reports/employee-allocation?month=2025-06&page=abc",
		"/api/reports/monthly-trend?metric=active_employees&start_month=2025-01&end_month=2026-01",
		"/api/reports/monthly-trend?metric=active_employees&start_month=2025-06&end_month=2025-01",
		"/api/reports/monthly-trend?metric=active_employees&start_month=2025-06",
		"/api/reports/monthly-trend?start_month=2025-01&end_month=2025-02",
		"/api/reports/monthly-trend?metric=bogus&start_month=2025-01&end_month=2025-02",
	} {
		want(t, f.get(t, testutil.Admin, p), 400)
	}
	// exactly 12 months is allowed
	want(t, f.get(t, testutil.Admin, "/api/reports/employee-allocation?start_month=2025-01&end_month=2025-12"), 200)
}

func TestReportProjectSummary(t *testing.T) {
	f := newReportFixture(t)
	its := items(t, f.ok(t, "/api/reports/project-summary"))
	if len(its) != 2 {
		t.Fatalf("want 2 projects: %v", its)
	}
	hasKeys(t, its[0], "project_id", "project_name", "project_code", "client_name", "status", "phase", "owner_name",
		"start_date", "end_date", "contract_amount", "employee_count", "total_allocation")
	p1, p2 := byName(its, "project_name", "P1"), byName(its, "project_name", "P2")
	if its[0]["project_name"] != "P1" { // ordered by name
		t.Fatalf("order: %v", its)
	}
	if p1["employee_count"].(float64) != 3 || p1["total_allocation"].(float64) != 300 || p1["client_name"] != "Client" ||
		p1["start_date"] != "2024-01-01" {
		t.Fatalf("P1: %v", p1)
	}
	if p2["employee_count"].(float64) != 1 || p2["total_allocation"].(float64) != 100 || p2["status"] != "completed" {
		t.Fatalf("P2: %v", p2)
	}
	its = items(t, f.ok(t, "/api/reports/project-summary?status=completed"))
	if len(its) != 1 || its[0]["project_name"] != "P2" {
		t.Fatalf("status filter: %v", its)
	}
	m := f.ok(t, "/api/reports/project-summary?page_size=1000")
	if m["page_size"].(float64) != 100 {
		t.Fatalf("clamp: %v", m["page_size"])
	}
	m = f.ok(t, "/api/reports/project-summary?page=2&page_size=1")
	if len(items(t, m)) != 1 || m["total_pages"].(float64) != 2 {
		t.Fatalf("paging: %v", m)
	}
	// soft-deleted projects disappear
	f.env.Exec(t, `UPDATE projects SET deleted_at=now() WHERE id=$1`, f.p2)
	if its = items(t, f.ok(t, "/api/reports/project-summary")); len(its) != 1 {
		t.Fatalf("deleted project listed: %v", its)
	}
}

func TestReportDepartmentSummary(t *testing.T) {
	f := newReportFixture(t)
	its := items(t, f.ok(t, "/api/reports/department-summary"))
	if len(its) != 2 {
		t.Fatalf("want 2 departments: %v", its)
	}
	hasKeys(t, its[0], "department_id", "department_name", "depth", "employee_count", "active_project_count",
		"total_allocation", "avg_allocation")
	root, child := its[0], its[1]
	if root["department_name"] != "R-Root" || root["depth"].(float64) != 0 || child["department_name"] != "R-Child" || child["depth"].(float64) != 1 {
		t.Fatalf("hierarchy order/depth: %v", its)
	}
	// PRIMARY department only: Root = Alice + Carol (Bob's secondary membership is ignored), Child = Bob
	if root["employee_count"].(float64) != 2 || child["employee_count"].(float64) != 1 {
		t.Fatalf("employee counts: %v", its)
	}
	if root["active_project_count"].(float64) != 1 || child["active_project_count"].(float64) != 1 {
		t.Fatalf("active_project_count: %v", its)
	}
	if root["total_allocation"].(float64) != 300 || child["total_allocation"].(float64) != 100 {
		t.Fatalf("total_allocation: %v", its)
	}
	m := f.ok(t, "/api/reports/department-summary?page_size=1")
	if len(items(t, m)) != 1 || m["total"].(float64) != 2 || m["total_pages"].(float64) != 2 {
		t.Fatalf("paging: %v", m)
	}
	if f.ok(t, "/api/reports/department-summary?page_size=999")["page_size"].(float64) != 100 {
		t.Fatal("clamp")
	}
}

func TestReportRecruitmentFunnel(t *testing.T) {
	f := newReportFixture(t)
	its := items(t, f.ok(t, "/api/reports/recruitment-funnel"))
	if len(its) != 2 {
		t.Fatalf("want 2 jobs: %v", its)
	}
	hasKeys(t, its[0], "job_id", "job_title", "department_name", "status", "headcount", "filled_count",
		"candidates_new", "candidates_screening", "candidates_interview", "candidates_offered",
		"candidates_hired", "candidates_rejected", "conversion_rate")
	j1 := byName(its, "job_title", "Job1")
	num := func(k string) float64 { return j1[k].(float64) }
	// deleted candidate excluded; interview = hr_intview + project_intview
	if num("candidates_new") != 2 || num("candidates_screening") != 1 || num("candidates_interview") != 2 ||
		num("candidates_offered") != 1 || num("candidates_hired") != 1 || num("candidates_rejected") != 1 ||
		num("conversion_rate") != 50 || num("headcount") != 3 || num("filled_count") != 1 || j1["department_name"] != "R-Root" {
		t.Fatalf("Job1 counts: %v", j1)
	}
	j2 := byName(its, "job_title", "Job2")
	if j2["candidates_screening"].(float64) != 1 || j2["conversion_rate"].(float64) != 0 {
		t.Fatalf("Job2: %v", j2)
	}
	its = items(t, f.ok(t, "/api/reports/recruitment-funnel?status=closed"))
	if len(its) != 1 || its[0]["job_title"] != "Job2" {
		t.Fatalf("status filter: %v", its)
	}
	its = items(t, f.ok(t, fmt.Sprintf("/api/reports/recruitment-funnel?department_id=%d", f.root)))
	if len(its) != 1 || its[0]["job_title"] != "Job1" {
		t.Fatalf("department filter: %v", its)
	}
	m := f.ok(t, "/api/reports/recruitment-funnel?page_size=1")
	if len(items(t, m)) != 1 || m["total_pages"].(float64) != 2 {
		t.Fatalf("paging: %v", m)
	}
	if f.ok(t, "/api/reports/recruitment-funnel?page_size=300")["page_size"].(float64) != 100 {
		t.Fatal("clamp")
	}
}

func TestReportMonthlyTrend(t *testing.T) {
	f := newReportFixture(t)
	trend := func(metric, start, end string) (vals []float64, m map[string]any) {
		m = f.ok(t, fmt.Sprintf("/api/reports/monthly-trend?metric=%s&start_month=%s&end_month=%s", metric, start, end))
		hasKeys(t, m, "metric", "data", "total", "average", "trend")
		for _, p := range m["data"].([]any) {
			pm := p.(map[string]any)
			hasKeys(t, pm, "month", "value")
			vals = append(vals, pm["value"].(float64))
		}
		if m["metric"] != metric {
			t.Fatalf("metric echo: %v", m)
		}
		return
	}
	eq := func(got []float64, want ...float64) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	v, m := trend("active_employees", "2025-05", "2025-06")
	eq(v, 3, 3)
	if m["total"].(float64) != 6 || m["average"].(float64) != 3 || m["trend"] != "stable" {
		t.Fatalf("agg: %v", m)
	}
	v, _ = trend("active_projects", "2025-06", "2025-06")
	eq(v, 1)
	// new_candidates: May=6 (incl. hired/offer/...), June=2 (soft-deleted excluded)
	v, m = trend("new_candidates", "2025-05", "2025-06")
	eq(v, 7, 2)
	if m["trend"] != "down" {
		t.Fatalf("trend: %v", m)
	}
	v, m = trend("hired_count", "2025-05", "2025-06")
	eq(v, 0, 1)
	if m["trend"] != "up" || m["average"].(float64) != 0.5 {
		t.Fatalf("hired trend: %v", m)
	}
	// allocation_issues uses the allocation module's per-month validation:
	// Feb: Alice(200) only (Carol not yet hired); Mar: Carol is partial (55%) as well
	v, _ = trend("allocation_issues", "2025-02", "2025-03")
	eq(v, 1, 2)
	v, _ = trend("allocation_issues", "2025-04", "2025-04")
	eq(v, 1)
	// before Alice's assignments start every employee is under-allocated (0)
	v, _ = trend("allocation_issues", "2024-12", "2024-12")
	eq(v, 2) // Alice, Bob (Carol not hired yet)
}

// A role that shows the dashboard or reports menu must be able to read what the page loads: the migration gives
// the data permission to every role that held the menu, in either of the two places it used to live.
func TestRolesThatShowTheMenuCanReadItsData(t *testing.T) {
	env := testutil.New(t)
	dashboard := "/api/reports/dashboard"
	report := "/api/reports/project-summary"
	cases := []struct {
		role       string
		dash, rept int
	}{
		{"manager", 200, 200},         // both menus
		{"hr", 200, 200},              // both menus
		{"project_manager", 200, 200}, // both menus
		{"employee", 200, 403},        // dashboard only
		{"administration", 200, 403},  // dashboard only: the menu showed but the data was refused before
		{"finance", 200, 403},         // dashboard only: same
	}
	for _, c := range cases {
		who := env.CreateUser(t, "u-"+c.role, 0, c.role)
		if r := env.Do(t, who, "GET", dashboard, nil); r.Status != c.dash {
			t.Errorf("%s dashboard: want %d, got %s", c.role, c.dash, r)
		}
		if r := env.Do(t, who, "GET", report, nil); r.Status != c.rept {
			t.Errorf("%s reports: want %d, got %s", c.role, c.rept, r)
		}
	}
}

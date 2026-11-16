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
	env.Exec(t, `UPDATE clients SET short_name='CL' WHERE id=$1`, c) // the pages name a client by its short name
	f.p1 = env.Project(t, c, "P1", "P1")
	f.p2 = env.Project(t, c, "P2", "P2")
	env.Exec(t, `UPDATE projects SET status='completed' WHERE id=$1`, f.p2)
	env.Assignment(t, f.alice, f.p1, 100, "2025-01-01", "")
	env.Assignment(t, f.alice, f.p2, 100, "2025-01-01", "")
	env.Assignment(t, f.bob, f.p1, 100, "2025-01-01", "")
	env.Assignment(t, f.carol, f.p1, 100, "2025-03-15", "")

	team := env.ProjectTeam(t, "R-Team")
	f.job1 = env.Job(t, "Job1", team)
	f.job2 = env.Job(t, "Job2", team)
	env.Exec(t, `UPDATE job_vacancies SET status='已结束' WHERE id=$1`, f.job2)
	cand := func(name, status, created string, job int) int {
		id := env.Candidate(t, name, job, "")
		// a rejected candidate must carry its reason (chk_candidates_rejection)
		env.Exec(t, `UPDATE candidates SET current_status=$2, created_at=$3, updated_at=$3,
			rejection_reason = CASE WHEN $2 = '淘汰' THEN '其他' END WHERE id=$1`, id, status, created)
		return id
	}
	cand("c-new1", "待审", "2025-06-10", f.job1)
	cand("c-new2", "待审", "2025-06-20", f.job1)
	cand("c-screen", "待约面", "2025-05-15", f.job1)
	cand("c-hr", "面试中", "2025-05-15", f.job1)
	cand("c-proj", "面试中", "2025-05-15", f.job1)
	cand("c-offer", "待录用", "2025-05-15", f.job1)
	hired := cand("c-hired", "已入职", "2025-05-15", f.job1)
	env.Exec(t, `INSERT INTO candidate_timeline_events (candidate_id, event_type, from_value, to_value, created_at)
		VALUES ($1,'状态变更','待入职','已入职','2025-06-05'), ($1,'状态变更','已入职','待入职','2025-06-06'),
		       ($1,'状态变更','待入职','已入职','2025-06-07')`, hired)
	cand("c-rej", "淘汰", "2025-05-15", f.job1)
	cand("c-job2", "待约面", "2025-05-15", f.job2)
	deleted := cand("c-deleted", "待审", "2025-06-12", f.job1)
	env.Exec(t, `UPDATE candidates SET deleted_at=now() WHERE id=$1`, deleted)
	env.Exec(t, `INSERT INTO candidate_timeline_events (candidate_id, event_type, to_value, created_at)
		VALUES ($1,'状态变更','已入职','2025-06-08')`, deleted) // a deleted person's hire is not counted
	// a talent-pool person: counts as a resume added in May (event) but stands in no funnel stage (stock)
	pooled := cand("c-pool", "待审", "2025-05-20", 0)
	env.Exec(t, `UPDATE candidates SET candidate_scope='pool', reserved_at=now() WHERE id=$1`, pooled)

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
	hasKeys(t, d, "stats", "position_structure", "level_structure", "unit_structure", "client_share", "recruitment_pipeline")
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
	units := d["unit_structure"].([]any)
	if len(units) == 0 {
		t.Fatal("unit_structure empty")
	}
	hasKeys(t, units[0].(map[string]any), "name", "busy", "idle", "other")
	hasKeys(t, d["client_share"].([]any)[0].(map[string]any), "name", "short_name", "fte")
	// the chart names the client by its short name; the full name stays available for the tooltip
	if share := d["client_share"].([]any)[0].(map[string]any); share["name"] != "Client" || share["short_name"] != "CL" {
		t.Errorf("client_share[0] = %v, want name Client and short_name CL", share)
	}

	// a stock figure: the recycle bin and the talent pool are not counted, so 待审 is 2 (not 4), and the
	// stages come in the pipeline's order, not alphabetically
	wantCounts := map[string]float64{"待审": 2, "待约面": 2, "面试中": 2, "待录用": 1, "已入职": 1, "淘汰": 1}
	order := []string{"待审", "待约面", "面试中", "待录用", "已入职", "淘汰"}
	got := d["recruitment_pipeline"].([]any)
	if len(got) != len(order) {
		t.Fatalf("pipeline wrong: %v", got)
	}
	for i, st := range order {
		m := got[i].(map[string]any)
		if m["status"] != st || m["count"].(float64) != wantCounts[st] {
			t.Errorf("pipeline[%d] = %v, want %s=%v (all: %v)", i, m, st, wantCounts[st], got)
		}
	}
}

// The dashboard counts the company marked as ours beside the whole roster, so "how many of these people are ours"
// is a figure rather than a list to count by hand. While no company wears the marker both figures stay empty and
// the card is not shown at all.
func TestReportDashboardOwnCompany(t *testing.T) {
	f := newReportFixture(t)
	stats := f.ok(t, "/api/reports/dashboard")["stats"].(map[string]any)
	if stats["own_company_id"].(float64) != 0 || stats["own_company_name"] != "" || stats["own_company_employees"].(float64) != 0 {
		t.Fatalf("no company is ours yet: %v", stats)
	}

	own := f.env.DefaultCompanyID(t)
	f.env.Exec(t, `UPDATE companies SET is_own=TRUE WHERE id=$1`, own)
	// somebody else's company, so the two figures have to differ
	other := f.env.Company(t, "Another", "AN", 3, 1)
	f.env.Exec(t, `INSERT INTO employees (name, employee_no, status, company_id, hire_date)
		VALUES ('Outsider','TST99001','active',$1,'2024-01-01')`, other)

	stats = f.ok(t, "/api/reports/dashboard")["stats"].(map[string]any)
	// with no display name the company is named by its name; the three people of the fixture are employed in it
	if stats["own_company_id"].(float64) != float64(own) || stats["own_company_name"] != "我司" {
		t.Fatalf("own company: %v", stats)
	}
	if stats["total_employees"].(float64) != 4 || stats["own_company_employees"].(float64) != 3 {
		t.Fatalf("roster against our company: %v", stats)
	}
	// and the card wears the display name when the company has one
	f.env.Exec(t, `UPDATE companies SET display_name='云图科技' WHERE id=$1`, own)
	stats = f.ok(t, "/api/reports/dashboard")["stats"].(map[string]any)
	if stats["own_company_name"] != "云图科技" {
		t.Fatalf("display name: %v", stats)
	}
}

// The chart reads by short name, and the front end cuts the list off after the top few, so the order has to come
// from the effort itself — not from the name now standing where the effort used to be.
func TestReportDashboardClientShareOrder(t *testing.T) {
	f := newReportFixture(t)
	// a smaller client whose short name would sort last: taken in name order it would come first
	zebra := f.env.Client(t, "Zebra Client")
	f.env.Exec(t, `UPDATE clients SET short_name='Zebra' WHERE id=$1`, zebra)
	p9 := f.env.Project(t, zebra, "P9", "P9")
	dan := f.env.Employee(t, "Dan", f.root)
	f.env.Assignment(t, dan, p9, 100, "2025-01-01", "")

	share := f.ok(t, "/api/reports/dashboard")["client_share"].([]any)
	if len(share) != 2 {
		t.Fatalf("want 2 clients: %v", share)
	}
	first, other := share[0].(map[string]any), share[1].(map[string]any)
	// Client holds Alice, Bob and Carol on P1 and Alice on P2 => 4.0 FTE; Zebra Client holds Dan => 1.0
	if first["name"] != "Client" || first["short_name"] != "CL" || first["fte"].(float64) != 4 {
		t.Errorf("share[0] = %v, want Client/CL/4 first", first)
	}
	if other["name"] != "Zebra Client" || other["short_name"] != "Zebra" || other["fte"].(float64) != 1 {
		t.Errorf("share[1] = %v, want Zebra Client/Zebra/1 last", other)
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
	hasKeys(t, its[0], "project_id", "project_name", "project_code", "client_name", "client_short_name", "status", "phase", "owner_name",
		"start_date", "end_date", "contract_amount", "employee_count", "total_allocation")
	p1, p2 := byName(its, "project_name", "P1"), byName(its, "project_name", "P2")
	if its[0]["project_name"] != "P1" { // client, then status: P1 is in progress, P2 is over
		t.Fatalf("order: %v", its)
	}
	if p1["employee_count"].(float64) != 3 || p1["total_allocation"].(float64) != 300 || p1["client_name"] != "Client" ||
		p1["client_short_name"] != "CL" || p1["start_date"] != "2024-01-01" {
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

// The default order is the order of the columns — client, owner, status, project name, start date — so the table
// can be read down its left side. The fixture's own client reads as "CL" (its short name).
func TestReportProjectSummaryDefaultOrder(t *testing.T) {
	f := newReportFixture(t)
	mm := f.env.Client(t, "MM Ltd") // no short name: read by its full name, which sorts before a short one
	zz := f.env.Client(t, "ZZ Ltd")
	f.env.Exec(t, `UPDATE clients SET short_name='ZZ' WHERE id=$1`, zz) // read by a short name that sorts last

	// Two projects of one name, client and owner: the earlier start comes first.
	early := f.env.Project(t, mm, "Same", "S1")
	late := f.env.Project(t, mm, "Same", "S2")
	f.env.Exec(t, `UPDATE projects SET start_date='2025-01-01', owner_id=$2 WHERE id=$1`, early, f.alice)
	f.env.Exec(t, `UPDATE projects SET start_date='2025-03-01', owner_id=$2 WHERE id=$1`, late, f.alice)
	// A finished one, same client and owner: the status comes before the name ("Alpha" would be first by name).
	done := f.env.Project(t, mm, "Alpha", "A1")
	f.env.Exec(t, `UPDATE projects SET status='completed', owner_id=$2 WHERE id=$1`, done, f.alice)
	// And one of another owner of the same client: the owner comes before the status.
	bob := f.env.Project(t, mm, "Beta", "B1")
	f.env.Exec(t, `UPDATE projects SET owner_id=$2 WHERE id=$1`, bob, f.bob)
	// A third client, read by a short name that sorts after the other two.
	f.env.Project(t, zz, "Any", "Y1")

	var names []string
	for _, it := range items(t, f.ok(t, "/api/reports/project-summary")) {
		names = append(names, it["project_name"].(string))
	}
	// CL (the fixture's two: the one in progress, then the finished one; neither has an owner) / MM Ltd, Alice's
	// two by start date, then Alice's finished one, then Bob's / ZZ
	order := []string{"P1", "P2", "Same", "Same", "Alpha", "Beta", "Any"}
	if len(names) != len(order) {
		t.Fatalf("want %d projects: %v", len(order), names)
	}
	for i := range order {
		if names[i] != order[i] {
			t.Fatalf("order: %v, want %v", names, order)
		}
	}
}

func TestReportProjectSummaryFilters(t *testing.T) {
	f := newReportFixture(t)
	other := f.env.Client(t, "Other")
	f.env.Project(t, other, "P3", "P3")
	clientID := f.env.QueryInt(t, `SELECT id FROM clients WHERE name='Client'`)
	// One project answers to Alice as its owner, the other as its manager: the filter asks for either.
	f.env.Exec(t, `UPDATE projects SET owner_id=$2 WHERE id=$1`, f.p1, f.alice)
	f.env.Exec(t, `UPDATE projects SET project_manager_id=$2 WHERE id=$1`, f.p2, f.alice)

	n := func(path string) int { return len(items(t, f.ok(t, path))) }
	if got := n("/api/reports/project-summary"); got != 3 {
		t.Fatalf("unfiltered: %d", got)
	}
	if got := n(fmt.Sprintf("/api/reports/project-summary?client_id=%d", clientID)); got != 2 {
		t.Fatalf("client: %d", got)
	}
	if got := n(fmt.Sprintf("/api/reports/project-summary?owner_id=%d", f.alice)); got != 2 {
		t.Fatalf("owner or manager: %d", got)
	}
	if got := n(fmt.Sprintf("/api/reports/project-summary?owner_id=%d", f.bob)); got != 0 {
		t.Fatalf("owner without projects: %d", got)
	}
	// Both, together: the client's one project of this owner, and the other client's none.
	if got := n(fmt.Sprintf("/api/reports/project-summary?client_id=%d&owner_id=%d", clientID, f.alice)); got != 2 {
		t.Fatalf("client and owner: %d", got)
	}
	if got := n(fmt.Sprintf("/api/reports/project-summary?client_id=%d&owner_id=%d", other, f.alice)); got != 0 {
		t.Fatalf("another client of this owner: %d", got)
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

// The summaries follow the request's data scope: a department-scoped manager counts only the people of its own
// departments and lists the projects of its BU, and a person-scoped employee only sees the projects it is on. The
// two dimensions are separate (doc/data-scope-design.md): the manager's role carries project_data_scope 'bu', the
// employee's carries 'own'.
func TestReportSummariesFollowTheDataScope(t *testing.T) {
	f := newReportFixture(t)
	scopedRole := func(code, scope, projects string) string {
		f.env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, project_data_scope)
			VALUES ($1,$1,'',false,$2,$3)
			ON CONFLICT (code) DO UPDATE SET data_scope = EXCLUDED.data_scope, project_data_scope = EXCLUDED.project_data_scope`,
			code, scope, projects)
		f.env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id)
			SELECT r.id, p.id FROM roles r, permissions p WHERE r.code=$1 AND p.code='report:view'
			AND NOT EXISTS (SELECT 1 FROM role_permissions x WHERE x.role_id=r.id AND x.permission_id=p.id)`, code)
		return code
	}
	// the manager sits in R-Root (with its sub-department Child): an unrelated department's person is not counted
	sibling := f.env.Department(t, "R-Sibling", 0)
	dave := f.env.Employee(t, "Dave", sibling)
	p3 := f.env.Project(t, f.env.QueryInt(t, `SELECT client_id FROM projects WHERE id = $1`, f.p1), "P3", "P3")
	f.env.Exec(t, `UPDATE projects SET bu_id = $2 WHERE id = $1`, p3, sibling) // P3 is R-Sibling's, not R-Root's
	f.env.Assignment(t, dave, p3, 100, "2025-01-01", "")
	manager := f.env.CreateUser(t, "t-rep-dept", f.carol, scopedRole("t_rep_dept", "department", "bu"))
	got := items(t, func() map[string]any {
		r := f.env.Do(t, manager, "GET", "/api/reports/department-summary", nil)
		want(t, r, 200)
		return r.Map(t)
	}())
	if len(got) != 3 {
		t.Fatalf("the tree keeps all departments: %v", got)
	}
	root, child, other := byName(got, "department_name", "R-Root"), byName(got, "department_name", "R-Child"), byName(got, "department_name", "R-Sibling")
	if root["employee_count"].(float64) != 2 || root["total_allocation"].(float64) != 300 {
		t.Fatalf("R-Root: %v", root)
	}
	if child["employee_count"].(float64) != 1 || child["total_allocation"].(float64) != 100 {
		t.Fatalf("R-Child: %v", child)
	}
	if other["employee_count"].(float64) != 0 || other["total_allocation"].(float64) != 0 || other["avg_allocation"].(float64) != 0 {
		t.Fatalf("another department's people were counted: %v", other)
	}

	// Carol (person-scoped) is on P1 only, and P2 is somebody else's
	self := f.env.CreateUser(t, "t-rep-own", f.carol, scopedRole("t_rep_own", "own", "own"))
	r := f.env.Do(t, self, "GET", "/api/reports/project-summary", nil)
	want(t, r, 200)
	projects := items(t, r.Map(t))
	if len(projects) != 1 || projects[0]["project_name"] != "P1" {
		t.Fatalf("a person-scoped report listed other projects: %v", projects)
	}
	// so the department-scoped manager lists the projects of its BU, and only those: P3 is R-Sibling's
	projects = items(t, f.ok(t, "/api/reports/project-summary"))
	if len(projects) != 3 {
		t.Fatalf("the company has three projects: %v", projects)
	}
	r = f.env.Do(t, manager, "GET", "/api/reports/project-summary", nil)
	want(t, r, 200)
	scoped := items(t, r.Map(t))
	if len(scoped) != 2 || byName(scoped, "project_name", "P3") != nil {
		t.Fatalf("a department-scoped report listed another department's project: %v", scoped)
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
	// new_candidates is an event figure: May=8 (7 in the pipeline + 1 in the talent pool), June=2 (the
	// soft-deleted one is not counted)
	v, m = trend("new_candidates", "2025-05", "2025-06")
	eq(v, 8, 2)
	if m["trend"] != "down" {
		t.Fatalf("trend: %v", m)
	}
	// hired_count: people whose status became 已入职 in the month, once each (three events for one person in
	// June, and a deleted person's, count 1)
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
		{"bu_leader", 200, 200},       // both menus
		{"hr", 200, 200},              // both menus
		{"project_manager", 200, 200}, // both menus
		{"employee", 200, 403},        // dashboard only
		{"administration", 200, 403},  // dashboard only: the menu showed but the data was refused before
		{"finance", 200, 200},         // both menus: the finance director reads the reports (000208)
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

func TestReportBenchOverload(t *testing.T) {
	f := newReportFixture(t)
	m := f.ok(t, "/api/reports/bench-overload?month=2025-06")
	its := items(t, m)
	// Alice is over-allocated (200%), Bob and Carol are 100%
	if len(its) != 1 || its[0]["employee_name"] != "Alice" || its[0]["category"] != "over" || its[0]["total_allocation"].(float64) != 200 {
		t.Fatalf("want only Alice (over): %v", its)
	}
	// Filter by category=idle returns 0 in June
	its = items(t, f.ok(t, "/api/reports/bench-overload?month=2025-06&category=idle"))
	if len(its) != 0 {
		t.Fatalf("want 0 idle in June: %v", its)
	}
	// In 2024-12 before Alice's assignment starts, Alice and Bob have 0% (idle)
	its = items(t, f.ok(t, "/api/reports/bench-overload?month=2024-12&category=idle"))
	if len(its) != 2 {
		t.Fatalf("want 2 idle in 2024-12: %v", its)
	}
}

func TestReportClientManmonth(t *testing.T) {
	f := newReportFixture(t)
	m := f.ok(t, "/api/reports/client-manmonth?start_month=2025-05&end_month=2025-06")
	its := items(t, m)
	if len(its) != 2 {
		t.Fatalf("want 2 projects: %v", its)
	}
	p1, p2 := byName(its, "project_name", "P1"), byName(its, "project_name", "P2")
	// P1 has Alice(100%), Bob(100%), Carol(100%) in both May and June => 3.0 per month, 6.0 total
	if p1["total_man_months"].(float64) != 6 || p1["employee_count"].(float64) != 3 {
		t.Fatalf("P1 man-months wrong: %v", p1)
	}
	if p1["client_short_name"] != "CL" {
		t.Errorf("P1 client_short_name = %v, want CL", p1["client_short_name"])
	}
	mm1 := p1["monthly_man_months"].(map[string]any)
	if mm1["2025-05"].(float64) != 3 || mm1["2025-06"].(float64) != 3 {
		t.Fatalf("P1 monthly man-months wrong: %v", mm1)
	}
	// P2 has Alice(100%) in both May and June => 1.0 per month, 2.0 total
	if p2["total_man_months"].(float64) != 2 || p2["employee_count"].(float64) != 1 {
		t.Fatalf("P2 man-months wrong: %v", p2)
	}
}

func TestReportHeadcountStructure(t *testing.T) {
	f := newReportFixture(t)
	// Carol was hired 2025-03-15 in R-Root
	m := f.ok(t, "/api/reports/headcount-structure?start_month=2025-01&end_month=2025-06")
	its := items(t, m)
	if len(its) != 2 {
		t.Fatalf("want 2 departments: %v", its)
	}
	root := byName(its, "department_name", "R-Root")
	child := byName(its, "department_name", "R-Child")
	if root["active_headcount"].(float64) != 2 || root["new_hires"].(float64) != 1 {
		t.Fatalf("R-Root headcount/hires wrong: %v", root)
	}
	if child["active_headcount"].(float64) != 1 || child["new_hires"].(float64) != 0 {
		t.Fatalf("R-Child headcount/hires wrong: %v", child)
	}
}

func TestReportCertificationCoverage(t *testing.T) {
	f := newReportFixture(t)
	// Configure cert_levels on P1 and add a project certification for Alice
	f.env.Exec(t, `UPDATE projects SET cert_levels = ARRAY['L1', 'L2'] WHERE id = $1`, f.p1)
	f.env.Exec(t, `INSERT INTO employee_project_certifications (employee_id, project_id, level, certified_at) VALUES ($1, $2, 'L1', '2025-01-10')`, f.alice, f.p1)

	m := f.ok(t, "/api/reports/certification-coverage")
	its := items(t, m)
	p1 := byName(its, "project_name", "P1")
	if p1 == nil {
		t.Fatalf("P1 missing: %v", its)
	}
	// P1 has 3 active members (Alice, Bob, Carol), 1 certified (Alice), 2 uncertified (Bob, Carol) => 33.33%
	if p1["active_member_count"].(float64) != 3 || p1["certified_count"].(float64) != 1 || p1["uncertified_count"].(float64) != 2 || p1["coverage_rate"].(float64) != 33.33 {
		t.Fatalf("P1 certification coverage wrong: %v", p1)
	}
	if p1["client_short_name"] != "CL" {
		t.Errorf("P1 client_short_name = %v, want CL", p1["client_short_name"])
	}
}

func TestReportProjectChurn(t *testing.T) {
	f := newReportFixture(t)
	// Insert assignment change logs for P1 in June 2025
	f.env.Exec(t, `
		INSERT INTO assignment_change_logs (action, employee_id, employee_name, employee_no, project_id, project_name, effective_date, occurred_at)
		VALUES
			('join', $1, 'Alice', 'E1', $2, 'P1', '2025-06-05', '2025-06-05T10:00:00Z'),
			('leave', $3, 'Bob', 'E2', $2, 'P1', '2025-06-15', '2025-06-15T10:00:00Z'),
			('rebalance', $1, 'Alice', 'E1', $2, 'P1', '2025-06-20', '2025-06-20T10:00:00Z')
	`, f.alice, f.p1, f.bob)

	m := f.ok(t, "/api/reports/project-churn?month=2025-06")
	its := items(t, m)
	p1 := byName(its, "project_name", "P1")
	if p1 == nil {
		t.Fatalf("P1 missing: %v", its)
	}
	if p1["current_members"].(float64) != 3 || p1["joined_count"].(float64) != 1 || p1["left_count"].(float64) != 1 || p1["rebalanced_count"].(float64) != 1 {
		t.Fatalf("P1 churn wrong: %v", p1)
	}
	// churn_rate = 1 / (3 + 1) * 100 = 25%
	if p1["churn_rate"].(float64) != 25 {
		t.Fatalf("P1 churn_rate want 25, got %v", p1["churn_rate"])
	}
	if p1["client_short_name"] != "CL" {
		t.Errorf("P1 client_short_name = %v, want CL", p1["client_short_name"])
	}
}

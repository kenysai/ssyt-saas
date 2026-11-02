//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/testutil"
)

type dashboardBody struct {
	Scoped bool `json:"scoped"`
	Stats  struct {
		ActiveEmployees  int `json:"active_employees"`
		TotalProjects    int `json:"total_projects"`
		ActiveProjects   int `json:"active_projects"`
		TotalClients     int `json:"total_clients"`
		AllocationIssues int `json:"allocation_issues"`
		AllocationOver   int `json:"allocation_over"`
		AllocationIdle   int `json:"allocation_idle"`
		AllocationUnder  int `json:"allocation_under"`
	} `json:"stats"`
	Attention struct {
		ProjectsEndingSoon  int `json:"projects_ending_30d"`
		AssetsBorrowOverdue int `json:"assets_borrow_overdue"`
	} `json:"attention"`
	AllocationSummary         []struct{ Name string }   `json:"allocation_summary"`
	ProjectStatusDistribution []struct{ Status string } `json:"project_status_distribution"`
	RecruitmentPipeline       []struct{ Status string } `json:"recruitment_pipeline"`
}

func getDashboard(t *testing.T, env *testutil.Env, who testutil.Identity) dashboardBody {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/reports/dashboard", nil)
	want(t, r, 200)
	var b dashboardBody
	r.Decode(t, &b)
	return b
}

// grantDashboard makes a role that may read the dashboard, with the given data scope.
func grantDashboard(t *testing.T, env *testutil.Env, role, scope string) {
	t.Helper()
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ($1,$1,'',false,$2) ON CONFLICT (code) DO NOTHING`, role, scope)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id)
		SELECT r.id, p.id FROM roles r, permissions p WHERE r.code=$1 AND p.code='dashboard:view'
		AND NOT EXISTS (SELECT 1 FROM role_permissions x WHERE x.role_id=r.id AND x.permission_id=p.id)`, role)
}

func TestDashboardSplitsTheAllocationIssues(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	p1, p2 := env.Project(t, client, "P1", "P1"), env.Project(t, client, "P2", "P2")
	full := env.Employee(t, "full")
	over := env.Employee(t, "over")
	under := env.Employee(t, "under")
	env.Employee(t, "idle")
	env.Assignment(t, full, p1, 100, "2024-01-01", "")
	env.Assignment(t, over, p1, 60, "2024-01-01", "")
	env.Assignment(t, over, p2, 60, "2024-01-01", "")
	env.Assignment(t, under, p1, 40, "2024-01-01", "")
	// an employee who has left is nobody's issue
	gone := env.Employee(t, "gone")
	env.Exec(t, `UPDATE employees SET status='resigned' WHERE id=$1`, gone)

	s := getDashboard(t, env, testutil.Admin).Stats
	if s.AllocationOver != 1 || s.AllocationIdle != 1 || s.AllocationUnder != 1 {
		t.Fatalf("over/idle/under = %d/%d/%d, want 1/1/1", s.AllocationOver, s.AllocationIdle, s.AllocationUnder)
	}
	if s.AllocationIssues != 3 {
		t.Fatalf("allocation_issues = %d, the sum of the three, want 3", s.AllocationIssues)
	}
}

// The dashboard links "idle" to the allocation page with ?state=idle, and that page lists project resources only. Counting
// the people who are not staffing projects at all (HR, finance) would promise a list that never shows them.
func TestDashboardIdleLeavesOutNonProjectStaff(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	p := env.Project(t, client, "P", "P")
	busy := env.Employee(t, "busy")
	env.Assignment(t, busy, p, 100, "2024-01-01", "")
	env.Employee(t, "idle-project") // a project resource with nothing assigned: the one the page can show
	office := env.Employee(t, "office")
	env.Exec(t, `UPDATE employees SET is_project_resource=FALSE WHERE id=$1`, office)

	s := getDashboard(t, env, testutil.Admin).Stats
	if s.AllocationIdle != 1 {
		t.Fatalf("allocation_idle = %d, want 1 (only the project resource; the office staffer is not an idle consultant)", s.AllocationIdle)
	}
}

// A project someone joins later is not an allocation yet: until its join date they have nothing to work on, and the
// allocation page's monthly view shows them at 0%.
func TestDashboardCountsAFutureJoinAsIdle(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	p := env.Project(t, client, "P", "P")
	later := env.Employee(t, "later")
	starts := bizdate.Today(time.Now()).AddDate(0, 3, 0).Format("2006-01-02")
	env.Assignment(t, later, p, 100, starts, "")

	s := getDashboard(t, env, testutil.Admin).Stats
	if s.AllocationIdle != 1 || s.AllocationUnder != 0 {
		t.Fatalf("idle/under = %d/%d, want 1/0 (a join date three months out is not an allocation yet)", s.AllocationIdle, s.AllocationUnder)
	}
}

func TestDashboardAttentionCountsProjectsEndingSoon(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	// The dashboard reads the Beijing business day; the database container runs in UTC, where CURRENT_DATE is still
	// yesterday between 00:00 and 08:00 Beijing time. The project dates are written from the business day too.
	day := bizdate.Today(time.Now()).Format("2006-01-02")
	mk := func(name, status string, inDays int) {
		env.Exec(t, `INSERT INTO projects (client_id, name, status, start_date, estimated_end_date)
			VALUES ($1,$2,$3,'2024-01-01',$4::date + $5::int)`, client, name, status, day, inDays)
	}
	mk("in-10-days", "active", 10)
	mk("in-30-days", "active", 30)
	mk("today", "active", 0)
	mk("in-60-days", "active", 60) // not yet
	mk("yesterday", "active", -1)  // already past: not "ending soon"
	env.Exec(t, `INSERT INTO projects (client_id, name, status, start_date) VALUES ($1,'no-date','active','2024-01-01')`, client)
	mk("done", "completed", 5) // not running any more
	deleted := env.Project(t, client, "deleted", "")
	env.Exec(t, `UPDATE projects SET estimated_end_date = $2::date + 5, deleted_at = now() WHERE id=$1`, deleted, day)

	if got := getDashboard(t, env, testutil.Admin).Attention.ProjectsEndingSoon; got != 3 {
		t.Fatalf("projects_ending_30d = %d, want 3 (in 10 days, in 30 days, today)", got)
	}
}

func TestDashboardAttentionCountsOverdueBorrowedAssets(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "borrower")
	asset := func(name, status string) int {
		return env.QueryInt(t, `INSERT INTO assets (name, asset_type, status, assigned_to) VALUES ($1,'laptop',$2,$3) RETURNING id`, name, status, emp)
	}
	assign := func(assetID int, kind, due string) {
		env.Exec(t, `INSERT INTO asset_lifecycle_events (asset_id, event_type, employee_id, assign_type, borrow_due_date)
			VALUES ($1,'assign',$2,$3,`+due+`)`, assetID, emp, kind)
	}
	late := asset("late", "assigned")
	assign(late, "borrow", "CURRENT_DATE - 3")
	ontime := asset("on-time", "assigned")
	assign(ontime, "borrow", "CURRENT_DATE + 3")
	owned := asset("given-out", "assigned") // handed over for good: no due date to miss
	assign(owned, "assign", "NULL")
	returned := asset("returned", "in_stock") // borrowed late but back in stock
	assign(returned, "borrow", "CURRENT_DATE - 9")
	reborrowed := asset("re-borrowed", "assigned") // the latest loan is the one that counts
	assign(reborrowed, "borrow", "CURRENT_DATE - 20")
	env.Exec(t, `UPDATE asset_lifecycle_events SET occurred_at = now() - interval '10 days' WHERE asset_id=$1`, reborrowed)
	assign(reborrowed, "borrow", "CURRENT_DATE + 7")

	if got := getDashboard(t, env, testutil.Admin).Attention.AssetsBorrowOverdue; got != 1 {
		t.Fatalf("assets_borrow_overdue = %d, want 1 (only the asset out on a loan past its due date)", got)
	}
}

func TestDashboardForADepartmentScopedUserShowsOnlyTheirPeople(t *testing.T) {
	env := testutil.New(t)
	root, child, _ := env.DeptTree(t)
	client := env.Client(t, "C")
	p := env.Project(t, client, "P", "P")
	env.Exec(t, `UPDATE projects SET estimated_end_date = CURRENT_DATE + 5 WHERE id=$1`, p)
	me := env.Employee(t, "me", child)
	env.Assignment(t, me, p, 100, "2024-01-01", "")
	env.Employee(t, "idle-in-my-dept", child) // idle, mine
	env.Employee(t, "idle-elsewhere", root)   // idle, not mine
	env.Employee(t, "also-elsewhere", root)

	grantDashboard(t, env, "t_dash_dept", "department")
	scoped := env.CreateUser(t, "t-dash-dept", me, "t_dash_dept")

	b := getDashboard(t, env, scoped)
	if !b.Scoped {
		t.Fatal("the answer must say it is limited to a department")
	}
	if b.Stats.ActiveEmployees != 2 || b.Stats.AllocationIdle != 1 || b.Stats.AllocationIssues != 1 {
		t.Fatalf("scoped people figures: %+v", b.Stats)
	}
	// what has no department cannot be limited to one: it is left out, not shown company-wide
	if b.Stats.TotalProjects != 0 || b.Stats.ActiveProjects != 0 || b.Stats.TotalClients != 0 ||
		b.Attention.ProjectsEndingSoon != 0 || b.Attention.AssetsBorrowOverdue != 0 ||
		len(b.ProjectStatusDistribution) != 0 || len(b.RecruitmentPipeline) != 0 {
		t.Fatalf("company-wide figures leaked to a scoped user: %+v", b)
	}
	for _, d := range b.AllocationSummary {
		if d.Name == "T-Root" {
			t.Fatalf("the department summary shows a department outside the scope: %v", b.AllocationSummary)
		}
	}

	all := getDashboard(t, env, testutil.Admin)
	if all.Scoped || all.Stats.ActiveEmployees != 4 || all.Attention.ProjectsEndingSoon != 1 {
		t.Fatalf("an unrestricted user sees everything: %+v", all)
	}
}

func TestMonthlyTrendForADepartmentScopedUser(t *testing.T) {
	env := testutil.New(t)
	root, child, _ := env.DeptTree(t)
	me := env.Employee(t, "me", child)
	env.Employee(t, "elsewhere", root)
	grantDashboard(t, env, "t_dash_dept", "department")
	scoped := env.CreateUser(t, "t-dash-dept", me, "t_dash_dept")

	month := time.Now().In(bizdate.Zone).Format("2006-01")
	q := "?metric=active_employees&start_month=" + month + "&end_month=" + month
	r := env.Do(t, scoped, "GET", "/api/reports/monthly-trend"+q, nil)
	want(t, r, 200)
	var trend struct {
		Data []struct{ Value float64 } `json:"data"`
	}
	r.Decode(t, &trend)
	if len(trend.Data) != 1 || trend.Data[0].Value != 1 {
		t.Fatalf("a scoped user's headcount counts only their department: %s", r.Body)
	}
	// the company-wide measures cannot be limited to a department
	for _, metric := range []string{"active_projects", "new_candidates", "hired_count", "allocation_issues"} {
		want(t, env.Do(t, scoped, "GET", "/api/reports/monthly-trend?metric="+metric+"&start_month="+month+"&end_month="+month, nil), 403)
	}
}

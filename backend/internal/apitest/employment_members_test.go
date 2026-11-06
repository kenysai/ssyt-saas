//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// employmentMembersFixture builds a project P-Members with four people around today:
//
//	Held     active, assignment running since 2024 — a member
//	Also     active, assignment running since 2024 — a member, and there so that a count which
//	         drops a member cannot land on the right number by accident
//	Leaving  resigned with a future resign date, its last day still ahead — a member
//	Ended    active, its assignment left yesterday — not a member
//
// and a second project P-Members-2 whose only member stopped holding it today:
//
//	Planned  active, but the assignment's planned leave date has come — not a member
//
// Leaving, Planned and Ended are the ones the plain status tests got wrong: a 'resigned' status
// is not "gone today" (Leaving works another month, and its assignment is only 'left' from its
// future last day), a planned leave date that has come ends the assignment (Planned), and a
// 'left' assignment whose day has come is over (Ended).
type employmentMembersFixture struct {
	env                                 *testutil.Env
	project, other                      int
	held, also, leaving, planned, ended int
}

func newEmploymentMembersFixture(t *testing.T) *employmentMembersFixture {
	t.Helper()
	env := testutil.New(t)
	f := &employmentMembersFixture{env: env}
	client := env.Client(t, "C-Members")
	f.project = env.Project(t, client, "P-Members", "PM-1")
	f.other = env.Project(t, client, "P-Members-2", "PM-2")
	f.held = env.Employee(t, "Held")
	f.also = env.Employee(t, "Also")
	f.leaving = env.Employee(t, "Leaving")
	f.planned = env.Employee(t, "Planned")
	f.ended = env.Employee(t, "Ended")
	for _, id := range []int{f.held, f.also, f.leaving, f.ended} {
		env.Assignment(t, id, f.project, 100, "2024-01-01", "")
	}
	env.Assignment(t, f.planned, f.other, 100, "2024-01-01", "")
	// Leaving announced their resignation: both the employee and the assignment carry the future last day.
	env.Exec(t, `UPDATE employees SET status = 'resigned', resign_date = business_today() + 30 WHERE id = $1`, f.leaving)
	env.Exec(t, `UPDATE project_assignments SET status = 'left', leave_date = business_today() + 30 WHERE employee_id = $1`, f.leaving)
	env.Exec(t, `UPDATE project_assignments SET planned_leave = business_today() - 1 WHERE employee_id = $1`, f.planned)
	env.Exec(t, `UPDATE project_assignments SET status = 'left', leave_date = business_today() - 1 WHERE employee_id = $1`, f.ended)
	return f
}

func (f *employmentMembersFixture) counts(t *testing.T) map[int]int {
	t.Helper()
	out := map[int]int{}
	for _, it := range listPage(t, f.env.Do(t, testutil.Admin, "GET", "/api/projects", nil)).Items {
		out[int(it["id"].(float64))] = int(it["member_count"].(float64))
	}
	return out
}

func TestProjectMemberCountIsWhoHoldsItToday(t *testing.T) {
	f := newEmploymentMembersFixture(t)
	counts := f.counts(t)
	if counts[f.project] != 3 {
		t.Fatalf("member_count = %d, want 3 (Held, Also and Leaving)", counts[f.project])
	}
	// the only person on the second project stopped holding it: it is running, and nobody is on it
	if counts[f.other] != 0 {
		t.Fatalf("member_count of the project Planned left = %d, want 0", counts[f.other])
	}
}

func TestEmployeeProjectFilterAndRowProjectsFollowHeldOn(t *testing.T) {
	f := newEmploymentMembersFixture(t)
	env := f.env

	got := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?project_id="+itoa(f.project), nil)))
	if len(got) != 3 || !sameSet(got, []string{"Held", "Also", "Leaving"}) {
		t.Fatalf("project_id filter: got %v, want Held, Also and Leaving", got)
	}
	// the unassigned filter is its inverse
	got = names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?project_id=-1", nil)))
	if len(got) != 2 || !sameSet(got, []string{"Planned", "Ended"}) {
		t.Fatalf("project_id=-1: got %v, want Planned and Ended", got)
	}

	// the row's own project list agrees with the filter
	projects := make(map[string]int)
	for _, it := range listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees", nil)).Items {
		list, _ := it["projects"].([]any)
		projects[it["name"].(string)] = len(list)
	}
	if projects["Held"] != 1 || projects["Also"] != 1 || projects["Leaving"] != 1 || projects["Planned"] != 0 || projects["Ended"] != 0 {
		t.Fatalf("row projects = %v, want Held 1, Also 1, Leaving 1, Planned 0, Ended 0", projects)
	}
}

func TestReportMemberCountsFollowHeldOn(t *testing.T) {
	f := newEmploymentMembersFixture(t)
	env := f.env

	r := env.Do(t, testutil.Admin, "GET", "/api/reports/certification-coverage", nil)
	want(t, r, 200)
	cov := byName(items(t, r.Map(t)), "project_name", "P-Members")
	if cov == nil {
		t.Fatal("P-Members missing from the certification coverage report")
	}
	if cov["active_member_count"].(float64) != 3 || cov["uncertified_count"].(float64) != 3 {
		t.Fatalf("certification coverage counted the wrong members: %v", cov)
	}

	r = env.Do(t, testutil.Admin, "GET", "/api/reports/project-churn?month="+time.Now().Format("2006-01"), nil)
	want(t, r, 200)
	churn := byName(items(t, r.Map(t)), "project_name", "P-Members")
	if churn == nil {
		t.Fatal("P-Members missing from the project churn report")
	}
	if churn["current_members"].(float64) != 3 {
		t.Fatalf("current_members = %v, want 2", churn["current_members"])
	}
}

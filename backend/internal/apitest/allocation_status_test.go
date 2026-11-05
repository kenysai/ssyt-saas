//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/testutil"
)

// monthlyStates reads the allocation page's rows of month: who is listed, and the state today puts each of them in.
func monthlyStates(t *testing.T, env *testutil.Env, month string) map[string]string {
	t.Helper()
	r := env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?month="+month, nil)
	want(t, r, 200)
	var rows []struct {
		EmployeeName string `json:"employee_name"`
		TodayState   string `json:"today_state"`
	}
	r.Decode(t, &rows)
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.EmployeeName] = row.TodayState
	}
	return out
}

func stateCounts(states map[string]string) map[string]int {
	counts := map[string]int{}
	for _, state := range states {
		if state != "" {
			counts[state]++
		}
	}
	return counts
}

// The dashboard counts who is over, idle and under, and the allocation page lists the same people under ?state=. The two
// figures have to agree, or the link promises rows the page cannot show, so both read one day status.
func TestDashboardStatesAreTheRowsTheAllocationPageLists(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	p1, p2 := env.Project(t, client, "P1", "P1"), env.Project(t, client, "P2", "P2")
	full, over, under := env.Employee(t, "full"), env.Employee(t, "over"), env.Employee(t, "under")
	env.Employee(t, "idle")
	office := env.Employee(t, "office")
	env.Exec(t, `UPDATE employees SET is_project_resource=FALSE WHERE id=$1`, office)
	env.Assignment(t, full, p1, 100, "2024-01-01", "")
	env.Assignment(t, over, p1, 60, "2024-01-01", "")
	env.Assignment(t, over, p2, 60, "2024-01-01", "")
	env.Assignment(t, under, p1, 40, "2024-01-01", "")
	// a project someone joins later is not an allocation yet: they are idle today, not missing
	later := env.Employee(t, "later")
	env.Assignment(t, later, p1, 100, bizdate.Today(time.Now()).AddDate(0, 3, 0).Format("2006-01-02"), "")

	month := bizdate.Today(time.Now()).Format("2006-01")
	states := monthlyStates(t, env, month)
	want := map[string]string{"full": "", "over": "over", "under": "under", "idle": "idle", "later": "idle"}
	for name, state := range want {
		if got, ok := states[name]; !ok || got != state {
			t.Fatalf("%s: today_state = %q (listed %v), want %q", name, got, ok, state)
		}
	}
	if _, listed := states["office"]; listed {
		t.Fatalf("office staff are on the page: %v", states)
	}

	s := getDashboard(t, env, testutil.Admin).Stats
	if s.AllocationOver != 1 || s.AllocationIdle != 2 || s.AllocationUnder != 1 || s.AllocationIssues != 4 {
		t.Fatalf("dashboard over/idle/under/issues = %d/%d/%d/%d, want 1/2/1/4",
			s.AllocationOver, s.AllocationIdle, s.AllocationUnder, s.AllocationIssues)
	}
	counts := stateCounts(states)
	if counts["over"] != s.AllocationOver || counts["idle"] != s.AllocationIdle || counts["under"] != s.AllocationUnder {
		t.Fatalf("the page's rows count %v, the dashboard %d/%d/%d: the two must agree",
			counts, s.AllocationOver, s.AllocationIdle, s.AllocationUnder)
	}
}

// A range that does not include today carries no state: nothing listed on that page was counted by the dashboard.
func TestAllocationStatesAreOnlyOnTheRangeThatIncludesToday(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "past")
	env.Assignment(t, emp, env.Project(t, env.Client(t, "C"), "P", "P"), 40, "2024-01-01", "")

	if state, ok := monthlyStates(t, env, "2024-06")["past"]; !ok || state != "" {
		t.Fatalf("a past month: %q (listed %v), want no state", state, ok)
	}
	if state := monthlyStates(t, env, bizdate.Today(time.Now()).Format("2006-01"))["past"]; state != "under" {
		t.Fatalf("the month of today: %q, want under", state)
	}
}

// A person who left is in no state, and one still serving their notice still holds the project until the last day:
// the day decides, not the status a resignation wrote.
func TestAllocationStatesFollowTheDayNotTheStatus(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	p := env.Project(t, client, "P", "P")
	today := bizdate.Today(time.Now())

	gone := env.Employee(t, "gone")
	env.Assignment(t, gone, p, 100, "2024-01-01", "")
	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(gone)+"/resign",
		map[string]any{"resign_date": today.AddDate(0, -1, 0).Format("2006-01-02")}), 200)

	notice := env.Employee(t, "notice")
	env.Assignment(t, notice, p, 100, "2024-01-01", "")
	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(notice)+"/resign",
		map[string]any{"resign_date": today.AddDate(0, 1, 0).Format("2006-01-02")}), 200)

	states := monthlyStates(t, env, today.Format("2006-01"))
	if _, listed := states["gone"]; listed {
		t.Fatalf("someone who left last month is on this month's page: %v", states)
	}
	if state, listed := states["notice"]; !listed || state != "" {
		t.Fatalf("someone resigning next month: %q (listed %v), want listed at no state (they still hold 100%%)", state, listed)
	}
	if s := getDashboard(t, env, testutil.Admin).Stats; s.AllocationIssues != 0 {
		t.Fatalf("allocation_issues = %d, want 0: neither a person gone nor one in their notice is an issue", s.AllocationIssues)
	}
}

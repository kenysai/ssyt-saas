package allocation

import (
	"testing"

	"github.com/dgt-saas/backend/internal/modules/posting"
)

// span is a recorded posting as the calculation reads it: a primary department from a day, maybe until another.
func span(dept int, from string, to string) posting.Span {
	sp := posting.Span{DepartmentID: dept, IsPrimary: true, From: d(from)}
	if to != "" {
		sp.To = dp(to)
	}
	return sp
}

// secondary is a department the person is in but not the main one: it decides nothing about where a month is
// reported.
func secondary(dept int, from string, to string) posting.Span {
	sp := span(dept, from, to)
	sp.IsPrimary = false
	return sp
}

func factsBy(t *testing.T, facts []fact) map[[2]int]float64 {
	t.Helper()
	out := map[[2]int]float64{}
	for _, f := range facts {
		out[[2]int{f.ProjectID, f.DepartmentID}] = f.Percentage
	}
	return out
}

// A month that spans a transfer is two facts: the days before it belong to the department that was left, the days
// after to the one joined. The project total is untouched.
func TestMonthFactsSplitAtATransfer(t *testing.T) {
	month := d("2026-04-01")
	assignments := []*ProjectAssignment{{
		ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive,
		JoinDate: d("2026-04-01"), AllocationPct: 100,
	}}
	spans := []posting.Span{span(7, "2026-04-01", "2026-04-16"), span(9, "2026-04-16", "")}

	allocs, facts := (&Service{}).calculateMonthly(assignments, spans, month)

	if len(allocs) != 1 || allocs[0].ProjectID != 100 || allocs[0].Percentage != 100 {
		t.Fatalf("project allocation changed by a transfer: %+v", allocs)
	}
	got := factsBy(t, facts)
	if len(facts) != 2 || got[[2]int{100, 7}] != 50 || got[[2]int{100, 9}] != 50 {
		t.Fatalf("want 15 days in each department (50/50), got %+v", facts)
	}
}

// A month nobody recorded a department for is one fact with no department: the split never invents one, and the
// numbers stay exactly what they were before the record existed.
func TestMonthFactsWithoutARecordKeepTheNumbers(t *testing.T) {
	month := d("2026-04-01")
	assignments := []*ProjectAssignment{
		{ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 60},
		{ID: 2, EmployeeID: 1, ProjectID: 200, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 40},
	}

	allocs, facts := (&Service{}).calculateMonthly(assignments, nil, month)

	want := (&Service{}).CalculateMonthlyAllocation(assignments, month)
	if len(allocs) != len(want) || allocationTotal(allocs) != allocationTotal(want) {
		t.Fatalf("without a posting the numbers must not move: %+v vs %+v", allocs, want)
	}
	got := factsBy(t, facts)
	if len(facts) != 2 || got[[2]int{100, 0}] != 60 || got[[2]int{200, 0}] != 40 {
		t.Fatalf("want the work kept with no department, got %+v", facts)
	}
}

// A transfer and a change of project on the same day are one breakpoint: neither day is counted twice.
func TestMonthFactsSplitProjectsAndTransferOnTheSameDay(t *testing.T) {
	month := d("2026-04-01")
	assignments := []*ProjectAssignment{
		{ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusLeft, JoinDate: d("2026-04-01"), LeaveDate: dp("2026-04-16"), AllocationPct: 100},
		{ID: 2, EmployeeID: 1, ProjectID: 200, Status: AssignmentStatusActive, JoinDate: d("2026-04-16"), AllocationPct: 100},
	}
	spans := []posting.Span{span(7, "2026-04-01", "2026-04-16"), span(9, "2026-04-16", "")}

	allocs, facts := (&Service{}).calculateMonthly(assignments, spans, month)

	if len(allocs) != 2 || allocs[0].Percentage != 50 || allocs[1].Percentage != 50 {
		t.Fatalf("want 50/50 across the two projects, got %+v", allocs)
	}
	got := factsBy(t, facts)
	if len(facts) != 2 || got[[2]int{100, 7}] != 50 || got[[2]int{200, 9}] != 50 {
		t.Fatalf("want the old project in the old department only, got %+v", facts)
	}
}

// A day before the record starts takes the first department on it: the record begins at the hiring date, and the
// departments before that are the ones a person is taken to have been in. A day after the last record ends has no
// department - nothing is recorded, and nothing is guessed.
func TestPrimaryDepartmentOn(t *testing.T) {
	spans := []posting.Span{span(7, "2026-04-01", "2026-04-16"), span(9, "2026-04-16", "2026-05-01")}
	cases := []struct {
		day  string
		want int
	}{
		{"2026-01-10", 7}, // before the record: the first one on it
		{"2026-04-01", 7}, // the first day is in
		{"2026-04-15", 7}, // the last day before the move
		{"2026-04-16", 9}, // the day of the move belongs to the new one
		{"2026-04-30", 9},
		{"2026-05-01", 0}, // the record ended and nothing replaced it
	}
	for _, c := range cases {
		if got := primaryDepartmentOn(spans, d(c.day)); got != c.want {
			t.Errorf("%s: department %d, want %d", c.day, got, c.want)
		}
	}
}

// A department a person is in but not the main one is not where the month is reported, and does not cut it.
func TestMonthFactsIgnoreSecondaryDepartments(t *testing.T) {
	month := d("2026-04-01")
	assignments := []*ProjectAssignment{{
		ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive,
		JoinDate: d("2026-04-01"), AllocationPct: 100,
	}}
	spans := []posting.Span{secondary(7, "2026-04-01", ""), span(9, "2026-04-01", "")}

	_, facts := (&Service{}).calculateMonthly(assignments, spans, month)

	got := factsBy(t, facts)
	if len(facts) != 1 || got[[2]int{100, 9}] != 100 {
		t.Fatalf("want the whole month in the main department, got %+v", facts)
	}
}

// The invariant the whole change rests on: a department boundary says where the time went, never how much of it
// there was. Move the person on each day of months that already stress the arithmetic - a join mid-month, an
// over-allocated month, a split that rounds to 99 and is topped up to 100 - and the percentages never move.
func TestDepartmentBoundariesDoNotChangeThePercentages(t *testing.T) {
	month := d("2026-04-01")
	fixtures := []struct {
		name        string
		assignments []*ProjectAssignment
	}{
		{"a month with joins and leaves", []*ProjectAssignment{
			{ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 40},
			{ID: 2, EmployeeID: 1, ProjectID: 200, Status: AssignmentStatusLeft, JoinDate: d("2026-04-01"), LeaveDate: dp("2026-04-11"), AllocationPct: 60},
			{ID: 3, EmployeeID: 1, ProjectID: 300, Status: AssignmentStatusActive, JoinDate: d("2026-04-16"), AllocationPct: 30},
		}},
		{"a joined person", []*ProjectAssignment{
			{ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive, JoinDate: d("2026-04-16"), AllocationPct: 100},
		}},
		{"an over-allocated month", []*ProjectAssignment{
			{ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 100},
			{ID: 2, EmployeeID: 1, ProjectID: 200, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 50},
		}},
		{"a split that rounds up to 101", []*ProjectAssignment{
			{ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 34},
			{ID: 2, EmployeeID: 1, ProjectID: 200, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 33},
			{ID: 3, EmployeeID: 1, ProjectID: 300, Status: AssignmentStatusActive, JoinDate: d("2026-04-01"), AllocationPct: 33},
		}},
	}

	for _, f := range fixtures {
		want := (&Service{}).CalculateMonthlyAllocation(f.assignments, month)
		for day := 1; day <= 30; day++ {
			moved := d("2026-04-01").AddDate(0, 0, day-1)
			spans := []posting.Span{{DepartmentID: 7, IsPrimary: true, From: d("2026-04-01"), To: &moved},
				{DepartmentID: 9, IsPrimary: true, From: moved}}
			allocs, _ := (&Service{}).calculateMonthly(f.assignments, spans, month)
			if len(allocs) != len(want) {
				t.Fatalf("%s, moved on the %dth: %d projects, want %d", f.name, day, len(allocs), len(want))
			}
			for i := range want {
				if allocs[i].ProjectID != want[i].ProjectID || allocs[i].Percentage != want[i].Percentage {
					t.Fatalf("%s, moved on the %dth: %+v, want %+v (the days must not be counted twice or lost)",
						f.name, day, allocs, want)
				}
			}
		}
	}
}

// Every day of the month goes to exactly one department: the facts add up to the month, and each department gets its
// share of the days.
func TestMonthFactsCoverEveryDayOnce(t *testing.T) {
	spans := []posting.Span{span(7, "2026-04-01", "2026-04-11"), span(9, "2026-04-11", "2026-04-21"), span(11, "2026-04-21", "")}
	assignments := []*ProjectAssignment{{
		ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive,
		JoinDate: d("2026-04-01"), AllocationPct: 100,
	}}

	_, facts := (&Service{}).calculateMonthly(assignments, spans, d("2026-04-01"))

	got := factsBy(t, facts)
	if len(facts) != 3 {
		t.Fatalf("want one fact per department, got %+v", facts)
	}
	sum := 0.0
	for _, f := range facts {
		sum += f.Percentage
	}
	if sum < 100-rawTotalEpsilon || sum > 100+rawTotalEpsilon {
		t.Errorf("the facts cover %.4f%% of the month, want 100", sum)
	}
	for _, dept := range []int{7, 9, 11} {
		if pct := got[[2]int{100, dept}]; pct < 100.0/3-0.01 || pct > 100.0/3+0.01 {
			t.Errorf("department %d: %.2f%%, want a third of the month (ten days)", dept, pct)
		}
	}
}

// A planned leave mid-month cuts the fact at the day it starts, and the month is reported at the half that was worked
// - exactly what the app said before the record existed.
func TestMonthFactsStopAtAPlannedLeave(t *testing.T) {
	planned := d("2026-04-16")
	assignments := []*ProjectAssignment{{
		ID: 1, EmployeeID: 1, ProjectID: 100, Status: AssignmentStatusActive,
		JoinDate: d("2026-04-01"), PlannedLeave: &planned, AllocationPct: 100,
	}}
	spans := []posting.Span{span(7, "2026-04-01", "")}

	_, facts := (&Service{}).calculateMonthly(assignments, spans, d("2026-04-01"))

	got := factsBy(t, facts)
	if len(facts) != 1 || got[[2]int{100, 7}] != 50 {
		t.Fatalf("want half of the month in department 7, got %+v", facts)
	}
	if total := allocationTotal((&Service{}).CalculateMonthlyAllocation(assignments, d("2026-04-01"))); total != 50 {
		t.Fatalf("the month of a planned leave is the days worked, got %d", total)
	}
}

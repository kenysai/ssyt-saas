package allocation

import "testing"

// The three states are the only division of a total the dashboard and the allocation page share, so the boundaries are
// pinned here: 0 is idle rather than under, 100 is no state rather than over or under.
func TestStateOf(t *testing.T) {
	cases := []struct {
		total int
		want  AllocationState
	}{
		{0, StateIdle},
		{1, StateUnder},
		{99, StateUnder},
		{100, ""},
		{101, StateOver},
		{200, StateOver},
	}
	for _, c := range cases {
		if got := StateOf(c.total); got != c.want {
			t.Errorf("StateOf(%d) = %q, want %q", c.total, got, c.want)
		}
		if got := (EmployeeStatus{TotalPct: c.total}).State(); got != c.want {
			t.Errorf("EmployeeStatus{TotalPct: %d}.State() = %q, want %q", c.total, got, c.want)
		}
	}
}

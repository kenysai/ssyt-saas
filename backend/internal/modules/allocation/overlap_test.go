package allocation

import (
	"errors"
	"testing"
	"time"
)

func d(s string) time.Time   { t, _ := time.Parse("2006-01-02", s); return t }
func dp(s string) *time.Time { t := d(s); return &t }

func TestOverlappingAssignments(t *testing.T) {
	open := &ProjectAssignment{ID: 1, Status: AssignmentStatusActive, JoinDate: d("2026-01-01")}
	planned := &ProjectAssignment{ID: 2, Status: AssignmentStatusActive, JoinDate: d("2026-01-01"), PlannedLeave: dp("2026-03-01")}
	left := &ProjectAssignment{ID: 3, Status: AssignmentStatusLeft, JoinDate: d("2026-01-01"), LeaveDate: dp("2026-02-01")}
	future := &ProjectAssignment{ID: 4, Status: AssignmentStatusActive, JoinDate: d("2026-06-01")}
	all := []*ProjectAssignment{open, planned, left, future}

	ids := func(r []*ProjectAssignment) []int {
		var o []int
		for _, a := range r {
			o = append(o, a.ID)
		}
		return o
	}
	cases := []struct {
		name  string
		join  time.Time
		leave *time.Time
		want  []int
	}{
		{"open-ended new", d("2026-02-15"), nil, []int{1, 2, 4}},
		{"touching planned end and left end", d("2026-03-01"), nil, []int{1, 4}},
		{"new ends exactly when future starts", d("2026-04-01"), dp("2026-06-01"), []int{1}},
		{"bounded new overlaps left", d("2026-01-15"), dp("2026-01-20"), []int{1, 2, 3}},
		{"after left ended", d("2026-02-01"), dp("2026-02-10"), []int{1, 2}},
	}
	for _, c := range cases {
		got := ids(overlappingAssignments(all, c.join, c.leave))
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v want %v", c.name, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s: got %v want %v", c.name, got, c.want)
			}
		}
	}
}

func TestValidateShares(t *testing.T) {
	sh := func(p ...int) []AssignmentShare {
		var r []AssignmentShare
		for i, v := range p {
			r = append(r, AssignmentShare{AssignmentID: i + 1, AllocationPct: v})
		}
		return r
	}
	ip := func(v int) *int { return &v }
	cases := []struct {
		name   string
		req    []int
		shares []AssignmentShare
		newPct *int
		want   error
	}{
		{"ok with new", []int{1, 2}, sh(30, 30), ip(40), nil},
		{"sum 99", []int{1, 2}, sh(30, 30), ip(39), ErrSharesSum},
		{"sum 101", []int{1, 2}, sh(30, 30), ip(41), ErrSharesSum},
		{"missing id", []int{1, 2}, sh(60), ip(40), ErrSharesMismatch},
		{"wrong id", []int{1, 5}, sh(60, 0), ip(40), ErrSharesMismatch},
		{"duplicate id", []int{1, 2}, []AssignmentShare{{1, 30}, {1, 30}}, ip(40), ErrSharesMismatch},
		{"zero pct", []int{1, 2}, sh(0, 60), ip(40), ErrSharesRange},
		{"new 100 with others", []int{1}, sh(1), ip(100), ErrSharesRange},
		{"rebalance ok", []int{1, 2}, sh(60, 40), nil, nil},
		{"single must be 100", []int{1}, sh(90), nil, ErrSharesSum},
		{"single 100", []int{1}, sh(100), nil, nil},
		{"pct over 100", []int{1}, sh(101), nil, ErrSharesRange},
	}
	for _, c := range cases {
		err := validateShares(c.req, c.shares, c.newPct)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", c.name, err, c.want)
		}
	}
}

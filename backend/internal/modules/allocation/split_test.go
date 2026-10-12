package allocation

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func asg(id int, join string, pct int, leave string) *ProjectAssignment {
	a := &ProjectAssignment{ID: id, ProjectID: id, JoinDate: day(join), AllocationPct: pct, Status: AssignmentStatusActive}
	if leave != "" {
		l := day(leave)
		a.LeaveDate, a.Status = &l, AssignmentStatusLeft
	}
	return a
}

func splitIDs(m map[int]bool) []int {
	var out []int
	for id := 1; id <= 10; id++ {
		if m[id] {
			out = append(out, id)
		}
	}
	return out
}

func TestSharesToSplit(t *testing.T) {
	from := day("2024-06-01")
	cases := []struct {
		name   string
		all    []*ProjectAssignment
		shares []AssignmentShare
		want   []int
	}{
		{
			name:   "alone until the date: takes the new share as it is",
			all:    []*ProjectAssignment{asg(1, "2024-01-01", 100, "")},
			shares: []AssignmentShare{{1, 50}},
			want:   nil,
		},
		{
			name:   "shared its earlier days with another: must be cut in two (both of them)",
			all:    []*ProjectAssignment{asg(1, "2024-01-01", 50, ""), asg(2, "2024-03-01", 50, "")},
			shares: []AssignmentShare{{1, 40}, {2, 30}},
			want:   []int{1, 2},
		},
		{
			name:   "starts on the date: nothing earlier to protect",
			all:    []*ProjectAssignment{asg(1, "2024-06-01", 100, "")},
			shares: []AssignmentShare{{1, 50}},
			want:   nil,
		},
		{
			name:   "starts after the date",
			all:    []*ProjectAssignment{asg(1, "2024-07-01", 100, ""), asg(2, "2024-01-01", 100, "")},
			shares: []AssignmentShare{{1, 50}},
			want:   nil,
		},
		{
			name:   "an unchanged share needs no change at all",
			all:    []*ProjectAssignment{asg(1, "2024-01-01", 50, ""), asg(2, "2024-03-01", 50, "")},
			shares: []AssignmentShare{{1, 50}, {2, 30}},
			want:   []int{2},
		},
		{
			name:   "another that ended before this one began did not share its days",
			all:    []*ProjectAssignment{asg(1, "2024-03-01", 100, ""), asg(2, "2024-01-01", 100, "2024-03-01")},
			shares: []AssignmentShare{{1, 50}},
			want:   nil,
		},
		{
			name:   "another that ended after this one began did (an ended period still counts for the days it covered)",
			all:    []*ProjectAssignment{asg(1, "2024-03-01", 100, ""), asg(2, "2024-01-01", 100, "2024-04-01")},
			shares: []AssignmentShare{{1, 50}},
			want:   []int{1},
		},
		{
			name:   "another that only starts on or after the date is not an earlier day",
			all:    []*ProjectAssignment{asg(1, "2024-01-01", 100, ""), asg(2, "2024-06-01", 100, "")},
			shares: []AssignmentShare{{1, 50}},
			want:   nil,
		},
	}
	for _, c := range cases {
		got := splitIDs(sharesToSplit(c.all, c.shares, from))
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
			}
		}
	}
}

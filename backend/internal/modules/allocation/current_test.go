package allocation

import (
	"reflect"
	"testing"
	"time"
)

func TestCurrentAssignmentIDs_BeijingMidnight(t *testing.T) {
	day := func(d int) *time.Time { v := time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC); return &v }
	as := []*ProjectAssignment{
		{ID: 1, Status: AssignmentStatusActive},                        // open-ended
		{ID: 2, Status: AssignmentStatusActive, PlannedLeave: day(14)}, // leaves on the 14th: gone on the 14th
		{ID: 3, Status: AssignmentStatusActive, PlannedLeave: day(15)}, // leaves tomorrow
		{ID: 4, Status: AssignmentStatusLeft},                          // already left
	}
	cases := []struct {
		name string
		now  time.Time
		want []int
	}{
		// 2026-10-13 17:30 UTC is 2026-10-14 01:30 in Beijing: the 14th has begun.
		{"after Beijing midnight, before UTC midnight", time.Date(2026, 10, 13, 17, 30, 0, 0, time.UTC), []int{1, 3}},
		{"last second of the Beijing 13th", time.Date(2026, 10, 13, 15, 59, 59, 0, time.UTC), []int{1, 2, 3}},
		{"Beijing midnight", time.Date(2026, 10, 13, 16, 0, 0, 0, time.UTC), []int{1, 3}},
		{"midday Beijing", time.Date(2026, 10, 14, 4, 0, 0, 0, time.UTC), []int{1, 3}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := currentAssignmentIDs(as, c.now); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

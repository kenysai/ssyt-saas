package settlement

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

// A reader sees every pair, a BU leader only the pairs of their own BUs, and nobody is shown a pair with a side no
// BU could be named for.
func TestReachAllows(t *testing.T) {
	cases := []struct {
		name           string
		reach          Reach
		supply, demand int
		want           bool
	}{
		{"everything", Reach{All: true}, 7, 9, true},
		{"everything, unresolved side", Reach{All: true}, 0, 9, true},
		{"lends", Reach{BUs: []int{3}}, 3, 9, true},
		{"borrows", Reach{BUs: []int{3}}, 9, 3, true},
		{"both sides", Reach{BUs: []int{3}}, 3, 3, true},
		{"another pair", Reach{BUs: []int{3}}, 4, 9, false},
		{"several BUs", Reach{BUs: []int{3, 4}}, 9, 4, true},
		{"no BU at all", Reach{BUs: []int{3}}, 0, 0, false},
		{"empty reach", Reach{}, 3, 9, false},
	}
	for _, c := range cases {
		if got := c.reach.allows(c.supply, c.demand); got != c.want {
			t.Fatalf("%s: allows(%d, %d) = %v, want %v", c.name, c.supply, c.demand, got, c.want)
		}
	}
}

// The first close picks its month; every later one is the month after the latest closed one, so nothing is skipped
// and nothing is closed twice.
func TestNextCloseable(t *testing.T) {
	periods := func(months ...string) []Period {
		out := make([]Period, 0, len(months))
		for _, m := range months {
			out = append(out, Period{Month: day(m)})
		}
		return out
	}

	if next, ok := nextCloseable(nil, day("2026-09-01")); !ok || !next.Equal(day("2026-09-01")) {
		t.Fatalf("the first close may be any month, got %v %v", next, ok)
	}
	if next, ok := nextCloseable(periods("2026-09-01"), day("2026-10-01")); !ok || !next.Equal(day("2026-10-01")) {
		t.Fatalf("the month after the latest one, got %v %v", next, ok)
	}
	// a month that jumps over an open one, and a month behind a closed one, are both out of turn
	for _, target := range []string{"2026-11-01", "2026-08-01"} {
		next, ok := nextCloseable(periods("2026-09-01"), day(target))
		if ok || !next.Equal(day("2026-10-01")) {
			t.Fatalf("%s: got %v %v, want the refusal to name %v", target, next, ok, day("2026-10-01"))
		}
	}
	// December rolls over into the next year
	if next, ok := nextCloseable(periods("2026-11-01", "2026-12-01"), day("2027-01-01")); !ok ||
		!next.Equal(day("2027-01-01")) {
		t.Fatalf("a year boundary is a month like any other, got %v %v", next, ok)
	}
}

// A person is lent from the nearest BU above their department; a department no BU sits above lends nobody.
func TestBUOf(t *testing.T) {
	departments := map[int]deptRow{
		1: {name: "T-A", parentID: 0, kind: kindBU},
		2: {name: "T-A组", parentID: 1, kind: "delivery"},
		3: {name: "T-A组一班", parentID: 2, kind: "delivery"},
		4: {name: "T-无BU部门", parentID: 0, kind: "delivery"},
		5: {name: "T-无BU小组", parentID: 4, kind: "delivery"},
	}

	if bu, ok := buOf(departments, 3); !ok || bu.ID != 1 || bu.Name != "T-A" {
		t.Fatalf("a BU is its own answer at any depth, got %+v %v", bu, ok)
	}
	if bu, ok := buOf(departments, 1); !ok || bu.ID != 1 {
		t.Fatalf("a BU lends directly, got %+v %v", bu, ok)
	}
	if _, ok := buOf(departments, 5); ok {
		t.Fatal("a department with no BU above it lends nobody")
	}
	if _, ok := buOf(departments, 99); ok {
		t.Fatal("a department that is gone lends nobody")
	}
	if _, ok := buOf(departments, 0); ok {
		t.Fatal("nobody lends from department 0")
	}
}

// Money and man-months keep the precision their columns hold, so what a close writes reads back unchanged.
func TestRound(t *testing.T) {
	cases := []struct {
		in     float64
		places int
		want   float64
	}{
		{1.0 / 3, 3, 0.333},
		{2.0 / 3, 3, 0.667},
		{0.1235, 3, 0.124},
		{-0.4995, 3, -0.5},
		{12345.6789, 2, 12345.68},
		{0.005, 2, 0.01},
	}
	for _, c := range cases {
		if got := round(c.in, c.places); got != c.want {
			t.Fatalf("round(%v, %d) = %v, want %v", c.in, c.places, got, c.want)
		}
	}
}

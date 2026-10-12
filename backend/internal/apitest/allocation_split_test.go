//go:build integration

package apitest

import (
	"testing"
)

// A second project joining one that is running alone changes nothing about the earlier months, so the running one
// just takes its new share. A third joining later must not rewrite the months the first two shared.
func TestParallelJoinKeepsTheSharesOfEarlierMonths(t *testing.T) {
	f := newAlloc(t)
	p3 := f.env.Project(t, f.env.Client(t, "C3"), "P3", "P3")

	r := f.join(t, f.p1, "2024-01-01", 100, nil)
	want(t, r, 201)
	a1 := idOf(r.Map(t))
	r = f.join(t, f.p2, "2024-03-01", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 50}})
	want(t, r, 201)
	a2 := idOf(r.Map(t))

	// P1 had been alone: the row itself takes the 50, nothing is cut in two
	rows := f.rows(t)
	if len(rows) != 2 || rows[0] != (assignmentRow{a1, f.p1, 50, "active", "2024-01-01", ""}) {
		t.Fatalf("after the second project: %+v", rows)
	}

	// P3 joins in June and the three share it 40/30/30; P1 and P2 shared March to May at 50/50
	want(t, f.join(t, p3, "2024-06-01", 30, []map[string]any{
		{"assignment_id": a1, "allocation_pct": 40}, {"assignment_id": a2, "allocation_pct": 30},
	}), 201)

	rows = f.rows(t)
	if len(rows) != 5 ||
		rows[0] != (assignmentRow{a1, f.p1, 50, "left", "2024-01-01", "2024-06-01"}) ||
		rows[1] != (assignmentRow{a2, f.p2, 50, "left", "2024-03-01", "2024-06-01"}) {
		t.Fatalf("earlier periods must keep their shares and end on the join date: %+v", rows)
	}
	for _, r := range rows[2:] {
		if r.Status != "active" || r.Join != "2024-06-01" {
			t.Fatalf("new periods start on the join date: %+v", rows)
		}
	}
	got := map[int]int{}
	for _, r := range rows[2:] {
		got[r.Project] = r.Pct
	}
	if got[f.p1] != 40 || got[f.p2] != 30 || got[p3] != 30 {
		t.Fatalf("new shares: %v", got)
	}

	// the months as they were: Feb is P1 alone, Apr is still 50/50 (rewriting in place would have made it 57/43)
	if s, _ := f.shares(t, "2024-02"); len(s) != 1 || s[f.p1] != 100 {
		t.Fatalf("Feb: %v", s)
	}
	if s, row := f.shares(t, "2024-04"); s[f.p1] != 50 || s[f.p2] != 50 || len(s) != 2 || !row.IsValid {
		t.Fatalf("Apr: %v %+v", s, row)
	}
	if s, row := f.shares(t, "2024-07"); s[f.p1] != 40 || s[f.p2] != 30 || s[p3] != 30 || row.TotalPct != 100 || !row.IsValid {
		t.Fatalf("Jul: %v %+v", s, row)
	}

	// the person is still on each of the three projects once, and cannot be added to one again
	want(t, f.join(t, f.p1, "2024-08-01", 25, []map[string]any{
		{"assignment_id": rows[2].ID, "allocation_pct": 25}, {"assignment_id": rows[3].ID, "allocation_pct": 25}, {"assignment_id": rows[4].ID, "allocation_pct": 25},
	}), 400)
}

// Joining before an existing assignment began: the existing one has no earlier days to protect, so it takes its
// share as it is.
func TestParallelJoinBeforeAnExistingStartTakesTheShareInPlace(t *testing.T) {
	f := newAlloc(t)
	a1 := f.env.Assignment(t, f.emp, f.p1, 100, "2024-03-01", "")
	want(t, f.join(t, f.p2, "2024-02-01", 60, []map[string]any{{"assignment_id": a1, "allocation_pct": 40}}), 201)

	rows := f.rows(t)
	if len(rows) != 2 || rows[0] != (assignmentRow{a1, f.p1, 40, "active", "2024-03-01", ""}) {
		t.Fatalf("rows: %+v", rows)
	}
	if s, _ := f.shares(t, "2024-02"); len(s) != 1 || s[f.p2] != 100 {
		t.Fatalf("Feb (P2 alone): %v", s)
	}
	if s, row := f.shares(t, "2024-03"); s[f.p1] != 40 || s[f.p2] != 60 || !row.IsValid {
		t.Fatalf("Mar: %v %+v", s, row)
	}
}

// A refused join leaves the earlier assignments exactly as they were, even when some would have been cut in two.
func TestRefusedParallelJoinChangesNothing(t *testing.T) {
	f := newAlloc(t)
	p3 := f.env.Project(t, f.env.Client(t, "C3"), "P3", "P3")
	r := f.join(t, f.p1, "2024-01-01", 100, nil)
	want(t, r, 201)
	a1 := idOf(r.Map(t))
	r = f.join(t, f.p2, "2024-03-01", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 50}})
	want(t, r, 201)
	before := f.rows(t)

	// the shares do not add up to 100
	want(t, f.join(t, p3, "2024-06-01", 30, []map[string]any{
		{"assignment_id": a1, "allocation_pct": 40}, {"assignment_id": idOf(r.Map(t)), "allocation_pct": 20},
	}), 400)
	after := f.rows(t)
	if len(before) != len(after) || before[0] != after[0] || before[1] != after[1] {
		t.Fatalf("a refused join changed data:\n%+v\n%+v", before, after)
	}
}

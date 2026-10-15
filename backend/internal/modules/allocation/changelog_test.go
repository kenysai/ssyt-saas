package allocation

import (
	"reflect"
	"testing"
	"time"
)

func strPtr(s string) *string { return &s }

func dayPtr(s string) *time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return &t
}

func TestDiffAssignmentReturnsOnlyWhatChanged(t *testing.T) {
	base := func() *ProjectAssignment {
		return &ProjectAssignment{Role: strPtr("dev"), AllocationPct: 50, PlannedLeave: dayPtr("2025-01-01"), ProjectLevel: strPtr("L2"), Notes: strPtr("n")}
	}
	tests := []struct {
		name       string
		edit       func(a *ProjectAssignment)
		wantBefore map[string]any
		wantAfter  map[string]any
	}{
		{"nothing", func(a *ProjectAssignment) {}, map[string]any{}, map[string]any{}},
		{"role", func(a *ProjectAssignment) { a.Role = strPtr("qa") }, map[string]any{"role": "dev"}, map[string]any{"role": "qa"}},
		{"share", func(a *ProjectAssignment) { a.AllocationPct = 70 }, map[string]any{"allocation_pct": 50}, map[string]any{"allocation_pct": 70}},
		{"date moved", func(a *ProjectAssignment) { a.PlannedLeave = dayPtr("2025-02-01") },
			map[string]any{"planned_leave": "2025-01-01"}, map[string]any{"planned_leave": "2025-02-01"}},
		{"same date is no change", func(a *ProjectAssignment) { a.PlannedLeave = dayPtr("2025-01-01") }, map[string]any{}, map[string]any{}},
		{"empty text equals no text", func(a *ProjectAssignment) { a.Notes = strPtr("") },
			map[string]any{"notes": "n"}, map[string]any{"notes": nil}},
		{"several", func(a *ProjectAssignment) { a.ProjectLevel = strPtr("L3"); a.Notes = strPtr("m") },
			map[string]any{"project_level": "L2", "notes": "n"}, map[string]any{"project_level": "L3", "notes": "m"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			after := base()
			tc.edit(after)
			b, a := diffAssignment(base(), after)
			if !reflect.DeepEqual(b, tc.wantBefore) || !reflect.DeepEqual(a, tc.wantAfter) {
				t.Fatalf("before %v after %v, want %v / %v", b, a, tc.wantBefore, tc.wantAfter)
			}
		})
	}
}

func TestDiffAssignmentFieldWithoutValueIsNull(t *testing.T) {
	b, a := diffAssignment(&ProjectAssignment{AllocationPct: 100}, &ProjectAssignment{AllocationPct: 100, Role: strPtr("dev")})
	if v, ok := b["role"]; !ok || v != nil || a["role"] != "dev" {
		t.Fatalf("%v -> %v", b, a)
	}
}

func TestJoinValuesLeavesOutEmptyValues(t *testing.T) {
	got := joinValues(&ProjectAssignment{AllocationPct: 100, Role: strPtr(""), Notes: strPtr("hello"), PlannedLeave: dayPtr("2025-03-01")}, "")
	want := map[string]any{"allocation_pct": 100, "notes": "hello", "planned_leave": "2025-03-01"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if v := joinValues(&ProjectAssignment{AllocationPct: 100}, "employee_create"); v["via"] != "employee_create" {
		t.Fatalf("via: %v", v)
	}
}

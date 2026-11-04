//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// TestEmployeeDepartmentChangesAreAudited: the edit form replaces a person's departments wholesale. The history has
// to say which department left and which one joined, by name, or the change is invisible once the rows are gone.
func TestEmployeeDepartmentChangesAreAudited(t *testing.T) {
	env := testutil.New(t)
	a := env.Department(t, "审计甲", 0)
	b := env.Department(t, "审计乙", 0)
	c := env.Department(t, "审计丙", 0)
	id := env.Employee(t, "换部门的人", a, b) // a is primary

	r := env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{
		"department_ids":  []int{b, c},
		"primary_dept_id": c,
	})
	want(t, r, 200)

	rows := departmentChanges(employeeAuditRows(t, env, id))
	wantChanges := []struct{ field, old, new string }{
		{"department", "审计甲", ""},
		{"department", "", "审计丙"},
		{"primary_department", "审计甲", "审计丙"},
	}
	if len(rows) != len(wantChanges) {
		t.Fatalf("want %d department rows, got %d: %+v", len(wantChanges), len(rows), rows)
	}
	for i, w := range wantChanges {
		if s(rows[i].Field) != w.field || s(rows[i].Old) != w.old || s(rows[i].New) != w.new {
			t.Errorf("row %d = %s %q -> %q, want %s %q -> %q",
				i, s(rows[i].Field), s(rows[i].Old), s(rows[i].New), w.field, w.old, w.new)
		}
	}

	// The same edit twice is not a change: the history must not grow.
	r = env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{
		"department_ids":  []int{b, c},
		"primary_dept_id": c,
	})
	want(t, r, 200)
	if n := len(departmentChanges(employeeAuditRows(t, env, id))); n != len(wantChanges) {
		t.Fatalf("an unchanged edit added %d rows", n-len(wantChanges))
	}
}

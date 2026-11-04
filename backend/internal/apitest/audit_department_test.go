//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// TestDepartmentMergeAuditsThePeopleItMoved: merging one department into another moves every member without touching
// their record. Each of them gets the change in their own history, and someone already in both stays untouched.
func TestDepartmentMergeAuditsThePeopleItMoved(t *testing.T) {
	env := testutil.New(t)
	from := env.Department(t, "合并来源", 0)
	to := env.Department(t, "合并目标", 0)
	moved := env.Employee(t, "跟着合并走的人", from)
	already := env.Employee(t, "本来就在两边的人", from, to)

	r := env.Do(t, testutil.Admin, "DELETE", "/api/departments/"+itoa(from)+"?move_to="+itoa(to), nil)
	want(t, r, 204)

	rows := departmentChanges(employeeAuditRows(t, env, moved))
	if len(rows) != 1 {
		t.Fatalf("want 1 department row for the moved person, got %d: %+v", len(rows), rows)
	}
	if s(rows[0].Old) != "合并来源" || s(rows[0].New) != "合并目标" {
		t.Errorf("moved person: %q -> %q, want 合并来源 -> 合并目标", s(rows[0].Old), s(rows[0].New))
	}
	if n := len(departmentChanges(employeeAuditRows(t, env, already))); n != 0 {
		t.Fatalf("the person already in both departments got %d rows", n)
	}
}

// TestDepartmentChangesAreAnnotatedInTheAuditTrail: the trail of a department write says which department and what
// became true, so a later reader does not have to join ids back to rows that may since have been renamed or deleted.
func TestDepartmentChangesAreAnnotatedInTheAuditTrail(t *testing.T) {
	env := testutil.New(t)
	parent := env.Department(t, "审计上级", 0)

	created := env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": "审计一部"})
	want(t, created, 201)
	id := idOf(created.Map(t))

	want(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(id),
		map[string]any{"name": "审计二部", "hide_dept": true}), 200)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(id)+"/move",
		map[string]any{"parent_id": parent}), 200)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/departments/"+itoa(id), nil), 204)

	rows := auditRows(t, env, "resource = 'departments' AND action IN ('create','update','delete')")
	if len(rows) != 4 {
		t.Fatalf("want 4 rows, got %d: %+v", len(rows), rows)
	}
	if got := s(rows[0].Summary); got != "新建部门：审计一部" {
		t.Errorf("create summary = %q", got)
	}
	if got := s(rows[1].Summary); got != "修改部门：审计二部" {
		t.Errorf("update summary = %q", got)
	}
	if v := rows[1].Details["name_before"]; v != "审计一部" {
		t.Errorf("update name_before = %v", v)
	}
	if v := rows[1].Details["hidden"]; v != true {
		t.Errorf("update hidden = %v", v)
	}
	if got := s(rows[2].Summary); got != "移动部门：审计二部" {
		t.Errorf("move summary = %q", got)
	}
	if v := rows[2].Details["parent_id_after"]; v != float64(parent) {
		t.Errorf("move parent_id_after = %v, want %d", v, parent)
	}
	if got := s(rows[3].Summary); got != "删除部门：审计二部" {
		t.Errorf("delete summary = %q", got)
	}
}

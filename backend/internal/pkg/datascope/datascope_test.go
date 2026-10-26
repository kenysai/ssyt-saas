package datascope

import (
	"context"
	"testing"
)

func TestScopeTravelsWithTheContext(t *testing.T) {
	if _, ok := From(context.Background()); ok {
		t.Fatal("a plain context is not limited")
	}
	ids, ok := From(With(context.Background(), []int{3, 7}))
	if !ok || len(ids) != 2 || ids[0] != 3 || ids[1] != 7 {
		t.Fatalf("scope: %v %v", ids, ok)
	}
}

func TestAnEmptyScopeIsNobodyNotEverybody(t *testing.T) {
	ids, ok := From(With(context.Background(), nil))
	if !ok || ids == nil || len(ids) != 0 {
		t.Fatalf("a nil list must become an empty, still limited, scope: %v %v", ids, ok)
	}
}

func TestCondition(t *testing.T) {
	got := Condition("a.employee_id", 3)
	want := "a.employee_id IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY($3))"
	if got != want {
		t.Fatalf("%q", got)
	}
}

func TestConditionWithManagedProjects(t *testing.T) {
	ctx := WithDeptAndEmployee(context.Background(), []int{1, 13}, 3)
	if EmployeeID(ctx) != 3 {
		t.Fatalf("expected empID=3, got %d", EmployeeID(ctx))
	}
	got := ConditionWithManagedProjects(ctx, "a.employee_id", "a.project_id", 2)
	want := "(a.employee_id IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY($2)) OR a.project_id IN (SELECT mp.id FROM projects mp WHERE mp.deleted_at IS NULL AND (mp.owner_id = 3 OR mp.project_manager_id = 3)))"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}


package datascope

import (
	"context"
	"strings"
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

func TestProjectConditionUsesTheBUsAndTheProjectsTheCallerOwns(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{DeptIDs: []int{1, 13}, EmpID: 3, BUIDs: []int{1}, ProjectBU: true})
	got, args := ProjectCondition(ctx, "p", 2)
	want := "(p.bu_id = ANY($2) OR p.owner_id = $3 OR p.project_manager_id = $3)"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(args) != 2 {
		t.Fatalf("args: %v", args)
	}
	if ids, ok := args[0].([]int); !ok || len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("first arg must be the BU list: %v", args[0])
	}
	if args[1] != 3 {
		t.Fatalf("second arg must be the employee: %v", args[1])
	}
}

func TestProjectConditionWithoutTheBUFlagIsOwnedAndManagedOnly(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{DeptIDs: []int{1}, EmpID: 3, BUIDs: []int{1}})
	got, args := ProjectCondition(ctx, "p", 1)
	if want := "(p.owner_id = $1 OR p.project_manager_id = $1)"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(args) != 1 || args[0] != 3 {
		t.Fatalf("args: %v", args)
	}
}

func TestAProjectScopeOfNobodyIsFalseNotEverybody(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{DeptIDs: []int{}, ProjectBU: true})
	if got, args := ProjectCondition(ctx, "p", 1); got != "FALSE" || args != nil {
		t.Fatalf("an empty scope must match nothing: %q %v", got, args)
	}
}

func TestAnOwnScopeStillSeesTheProjectsItIsStaffedOn(t *testing.T) {
	got, args := ProjectCondition(WithSelf(context.Background(), 7), "p", 4)
	want := "(p.owner_id = $4 OR p.project_manager_id = $4 OR EXISTS (SELECT 1 FROM project_assignments pa WHERE pa.project_id = p.id AND pa.employee_id = $4 AND pa.deleted_at IS NULL))"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(args) != 1 || args[0] != 7 {
		t.Fatalf("args: %v", args)
	}
}

func TestAssignmentConditionKeepsTheRowsOfItsPeopleOrItsProjects(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{DeptIDs: []int{1, 13}, EmpID: 3, BUIDs: []int{1}, ProjectBU: true})
	got, args := AssignmentCondition(ctx, "a.employee_id", "a.project_id", 2)
	want := "(a.employee_id IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY($2)) OR a.project_id IN (SELECT sp.id FROM projects sp WHERE sp.deleted_at IS NULL AND (sp.bu_id = ANY($3) OR sp.owner_id = $4 OR sp.project_manager_id = $4)))"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(args) != 3 {
		t.Fatalf("args: %v", args)
	}
}

func TestAssignmentConditionWithoutProjectsBindsOnlyThePeople(t *testing.T) {
	// no employee on the account and no BU: the project side matches nothing, so only the people clause
	// is left (and it is empty, which matches nobody).
	ctx := WithDeptAndEmployee(context.Background(), []int{}, 0)
	got, args := AssignmentCondition(ctx, "a.employee_id", "a.project_id", 1)
	if strings.Contains(got, "OR a.project_id IN") {
		t.Fatalf("nothing to add on the project side: %q", got)
	}
	if len(args) != 1 {
		t.Fatalf("args: %v", args)
	}
}

func TestAssignmentConditionBindsOwnedProjectsWithoutTheBUFlag(t *testing.T) {
	ctx := WithDeptAndEmployee(context.Background(), []int{1}, 9)
	got, args := AssignmentCondition(ctx, "a.employee_id", "a.project_id", 1)
	want := "(a.employee_id IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY($1)) OR a.project_id IN (SELECT sp.id FROM projects sp WHERE sp.deleted_at IS NULL AND (sp.owner_id = $2 OR sp.project_manager_id = $2)))"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(args) != 2 || args[1] != 9 {
		t.Fatalf("args: %v", args)
	}
}

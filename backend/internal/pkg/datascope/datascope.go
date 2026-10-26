// Package datascope carries "this request may only see people of these departments" from the request
// to the queries that list or read people-related data.
//
// A role with data_scope = department sees only the employees of the departments of its own account's
// employee, with their sub-departments, and what belongs to those employees (their assignments, their
// allocation figures). The departments are worked out once per request (auth.InjectDataScope); this
// package is how a query learns about it without every function growing a parameter.
package datascope

import (
	"context"
	"fmt"
)

type key struct{}

type peopleScope struct {
	self    bool
	empID   int
	deptIDs []int
}

// With marks ctx as limited to the employees of deptIDs (sub-departments already included). An empty
// list is a scope of nobody, not of everybody.
func With(ctx context.Context, deptIDs []int) context.Context {
	return WithDeptAndEmployee(ctx, deptIDs, 0)
}

// WithDeptAndEmployee marks ctx as limited to the employees of deptIDs (sub-departments already included)
// and also carries the caller's own empID (e.g. so project-scoped queries can include projects where the
// caller is the owner or project manager).
func WithDeptAndEmployee(ctx context.Context, deptIDs []int, empID int) context.Context {
	if deptIDs == nil {
		deptIDs = []int{}
	}
	return context.WithValue(ctx, key{}, peopleScope{deptIDs: deptIDs, empID: empID})
}

// WithSelf marks ctx as limited to a single employee (empID <= 0 matches nobody).
func WithSelf(ctx context.Context, empID int) context.Context {
	return context.WithValue(ctx, key{}, peopleScope{self: true, empID: empID})
}

// From returns the scope's departments (or single-element employee ID slice when self-scoped) and whether the request is limited at all.
func From(ctx context.Context) ([]int, bool) {
	ps, ok := ctx.Value(key{}).(peopleScope)
	if !ok {
		return nil, false
	}
	if ps.self {
		return []int{ps.empID}, true
	}
	return ps.deptIDs, true
}

// EmployeeID returns the caller's employee ID stored in the scope (0 if unknown or unscoped).
func EmployeeID(ctx context.Context) int {
	ps, ok := ctx.Value(key{}).(peopleScope)
	if !ok {
		return 0
	}
	return ps.empID
}

// IsSelf reports whether ctx is limited to a single employee via WithSelf.
func IsSelf(ctx context.Context) (int, bool) {
	ps, ok := ctx.Value(key{}).(peopleScope)
	if !ok || !ps.self {
		return 0, false
	}
	return ps.empID, true
}

// Condition is an SQL condition limiting employeeCol (an employee id column) to the scope's people, with
// the placeholder number the departments array will be bound to. Use it only when From says the request
// is limited.
func Condition(employeeCol string, argIndex int) string {
	return fmt.Sprintf("%s IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY($%d))", employeeCol, argIndex)
}

// ConditionFor is the context-aware SQL condition for employeeCol at $argIndex (bound to the slice returned by From(ctx)).
func ConditionFor(ctx context.Context, employeeCol string, argIndex int) string {
	if _, self := IsSelf(ctx); self {
		return fmt.Sprintf("%s = ANY($%d)", employeeCol, argIndex)
	}
	return Condition(employeeCol, argIndex)
}

// ConditionWithManagedProjects is an SQL condition for an assignment/employee row that also allows rows belonging
// to projects where the caller (empID > 0) is the project owner or project manager.
// $argIndex is bound to the slice returned by From(ctx).
func ConditionWithManagedProjects(ctx context.Context, employeeCol, projectCol string, argIndex int) string {
	base := ConditionFor(ctx, employeeCol, argIndex)
	empID := EmployeeID(ctx)
	if empID <= 0 || projectCol == "" {
		return base
	}
	return fmt.Sprintf("(%s OR %s IN (SELECT mp.id FROM projects mp WHERE mp.deleted_at IS NULL AND (mp.owner_id = %d OR mp.project_manager_id = %d)))",
		base, projectCol, empID, empID)
}

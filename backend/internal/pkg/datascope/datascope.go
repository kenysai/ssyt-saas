// Package datascope carries "this request may only see these people, and these projects" from the request
// to the queries that read them.
//
// Two dimensions, two answers. People: a role with data_scope = department sees the employees of its own
// account's employee's departments, with their sub-departments, and what belongs to those employees (their
// assignments, their allocation figures). Projects: a role with project_data_scope = 'bu' sees the projects
// of the BUs the person answers for, plus the projects they own or manage; with 'own' only the latter. A
// request that may see a project sees all of its members, including the ones borrowed from another
// department or BU — the project is the reason they are together.
//
// The scope is worked out once per request (auth.InjectDataScope); this package is how a query learns about
// it without every function growing a parameter.
package datascope

import (
	"context"
	"fmt"
	"strings"
)

type key struct{}

// Scope is what a limited request may see. The zero value is "nothing", which is what a fail-closed
// caller ends up with: a department scope with no departments, a project scope with no BUs and no employee.
type Scope struct {
	Self      bool // people: EmpID alone rather than the departments
	EmpID     int  // the caller's employee, used for the projects they own or manage
	DeptIDs   []int
	BUIDs     []int
	ProjectBU bool // projects: BUIDs widen the reach; otherwise only owner and project manager do
}

// WithScope marks ctx as limited to s. Numbers are 0/unset when unknown, never "everyone".
func WithScope(ctx context.Context, s Scope) context.Context {
	if s.DeptIDs == nil {
		s.DeptIDs = []int{}
	}
	if s.BUIDs == nil {
		s.BUIDs = []int{}
	}
	return context.WithValue(ctx, key{}, s)
}

// With marks ctx as limited to the employees of deptIDs (sub-departments already included). An empty
// list is a scope of nobody, not of everybody. Projects fall back to owner and project manager only.
func With(ctx context.Context, deptIDs []int) context.Context {
	return WithDeptAndEmployee(ctx, deptIDs, 0)
}

// WithDeptAndEmployee marks ctx as limited to the employees of deptIDs (sub-departments already included)
// and also carries the caller's own empID (e.g. so project-scoped queries can include projects where the
// caller is the owner or project manager).
func WithDeptAndEmployee(ctx context.Context, deptIDs []int, empID int) context.Context {
	return WithScope(ctx, Scope{DeptIDs: deptIDs, EmpID: empID})
}

// WithSelf marks ctx as limited to a single employee (empID <= 0 matches nobody).
func WithSelf(ctx context.Context, empID int) context.Context {
	return WithScope(ctx, Scope{Self: true, EmpID: empID})
}

func scopeFrom(ctx context.Context) (Scope, bool) {
	s, ok := ctx.Value(key{}).(Scope)
	return s, ok
}

// From returns the scope's departments (or single-element employee ID slice when self-scoped) and whether the
// request is limited at all.
func From(ctx context.Context) ([]int, bool) {
	s, ok := scopeFrom(ctx)
	if !ok {
		return nil, false
	}
	if s.Self {
		return []int{s.EmpID}, true
	}
	return s.DeptIDs, true
}

// EmployeeID returns the caller's employee ID stored in the scope (0 if unknown or unscoped).
func EmployeeID(ctx context.Context) int {
	s, _ := scopeFrom(ctx)
	return s.EmpID
}

// IsSelf reports whether ctx is limited to a single employee via WithSelf.
func IsSelf(ctx context.Context) (int, bool) {
	s, ok := scopeFrom(ctx)
	if !ok || !s.Self {
		return 0, false
	}
	return s.EmpID, true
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

// ProjectCondition narrows a query on projects (table or alias) to the projects the caller may see, and
// returns the arguments it bound (to be appended at argIndex, in order). It returns "" when the request
// sees every project, and "FALSE" when it sees none — never a silent widening. The caller still applies
// deleted_at.
func ProjectCondition(ctx context.Context, alias string, argIndex int) (string, []any) {
	s, ok := scopeFrom(ctx)
	if !ok {
		return "", nil
	}
	return projectCondition(s, alias, argIndex)
}

func projectCondition(s Scope, alias string, argIndex int) (string, []any) {
	parts := []string{}
	args := []any{}
	if s.ProjectBU && len(s.BUIDs) > 0 {
		parts = append(parts, fmt.Sprintf("%s.bu_id = ANY($%d)", alias, argIndex))
		args = append(args, s.BUIDs)
		argIndex++
	}
	if s.EmpID > 0 {
		owned := fmt.Sprintf("%s.owner_id = $%d OR %s.project_manager_id = $%d", alias, argIndex, alias, argIndex)
		args = append(args, s.EmpID)
		if s.Self {
			// An own-scoped account still sees the projects it is merely staffed on: that is how a person
			// reaches their own project page. It is not the department clause, which is gone.
			parts = append(parts,
				owned,
				fmt.Sprintf("EXISTS (SELECT 1 FROM project_assignments pa WHERE pa.project_id = %s.id AND pa.employee_id = $%d AND pa.deleted_at IS NULL)", alias, argIndex))
		} else {
			parts = append(parts, owned)
		}
		argIndex++
	}
	if len(parts) == 0 {
		return "FALSE", nil
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// AssignmentCondition is the SQL condition for a row that has both an employee and a project (an
// assignment, a change log, a monthly row): it keeps the rows of the scope's people or of the scope's
// projects. $argIndex is bound to the slice returned by From(ctx).
func AssignmentCondition(ctx context.Context, employeeCol, projectCol string, argIndex int) (string, []any) {
	s, ok := scopeFrom(ctx)
	if !ok {
		return "", nil
	}
	ids, _ := From(ctx)
	people := ConditionFor(ctx, employeeCol, argIndex)
	projects, projectArgs := projectCondition(s, "sp", argIndex+1)
	if projects == "" || projects == "FALSE" {
		return people, []any{ids}
	}
	return fmt.Sprintf("(%s OR %s IN (SELECT sp.id FROM projects sp WHERE sp.deleted_at IS NULL AND %s))", people, projectCol, projects),
		append([]any{ids}, projectArgs...)
}

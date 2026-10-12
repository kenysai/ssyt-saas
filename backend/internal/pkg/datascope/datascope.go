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

// With marks ctx as limited to the employees of deptIDs (sub-departments already included). An empty
// list is a scope of nobody, not of everybody.
func With(ctx context.Context, deptIDs []int) context.Context {
	if deptIDs == nil {
		deptIDs = []int{}
	}
	return context.WithValue(ctx, key{}, deptIDs)
}

// From returns the scope's departments and whether the request is limited at all.
func From(ctx context.Context) ([]int, bool) {
	ids, ok := ctx.Value(key{}).([]int)
	return ids, ok
}

// Condition is an SQL condition limiting employeeCol (an employee id column) to the scope's people, with
// the placeholder number the departments array will be bound to. Use it only when From says the request
// is limited.
func Condition(employeeCol string, argIndex int) string {
	return fmt.Sprintf("%s IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY($%d))", employeeCol, argIndex)
}

package datascope

import (
	"context"
	"fmt"
)

// OwnerMode says whose rows a request may see in a module whose rows have an owner (the user who entered
// them): the recruitment candidates.
type OwnerMode string

const (
	OwnerAll        OwnerMode = "all"        // every row
	OwnerDepartment OwnerMode = "department" // rows entered by me or by people of my departments
	OwnerSelf       OwnerMode = "own"        // only rows entered by me
)

// Owner is the owner scope of one request.
type Owner struct {
	Mode    OwnerMode
	UserID  string
	DeptIDs []int // sub-departments already included; used by OwnerDepartment only
}

type ownerKey struct{}

// WithOwner marks ctx with the request's owner scope.
func WithOwner(ctx context.Context, o Owner) context.Context {
	return context.WithValue(ctx, ownerKey{}, o)
}

// AllAccess marks ctx as unrestricted. Public token routes and background jobs must say so explicitly, so
// that every place that reads owned rows without a user can be found with grep.
func AllAccess(ctx context.Context) context.Context {
	return WithOwner(ctx, Owner{Mode: OwnerAll})
}

// OwnerFrom returns the owner scope of ctx, if one was set.
func OwnerFrom(ctx context.Context) (Owner, bool) {
	o, ok := ctx.Value(ownerKey{}).(Owner)
	return o, ok
}

// OwnerCondition is an SQL condition limiting createdByCol (a user id column) to what the request may see.
// bind appends a query argument and returns its placeholder ("$3"). It returns "" when the request is
// unrestricted. It fails closed: a context without an owner scope gets "FALSE", never "no limit".
func OwnerCondition(ctx context.Context, createdByCol string, bind func(any) string) string {
	o, ok := OwnerFrom(ctx)
	if !ok {
		return "FALSE"
	}
	switch o.Mode {
	case OwnerAll:
		return ""
	case OwnerSelf:
		return fmt.Sprintf("%s = %s", createdByCol, bind(o.UserID))
	case OwnerDepartment:
		ids := o.DeptIDs
		if ids == nil {
			ids = []int{}
		}
		// An account with no departments still sees what it entered itself. A creator's account that was deleted
		// later (users.deleted_at) still places its candidates: the department is resolved through the
		// employee link whatever the account's state, or the manager would lose them when somebody leaves.
		return fmt.Sprintf(
			"(%[1]s = %[2]s OR %[1]s IN (SELECT ou.id FROM users ou WHERE %[3]s))",
			createdByCol, bind(o.UserID), fmt.Sprintf("ou.employee_id IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY(%s))", bind(ids)))
	default:
		return "FALSE"
	}
}

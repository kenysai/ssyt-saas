package datascope

import (
	"context"
	"fmt"
	"testing"
)

func newBinder() (func(any) string, *[]any) {
	var args []any
	return func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}, &args
}

func TestOwnerTravelsWithTheContext(t *testing.T) {
	if _, ok := OwnerFrom(context.Background()); ok {
		t.Fatal("a plain context has no owner scope")
	}
	o, ok := OwnerFrom(WithOwner(context.Background(), Owner{Mode: OwnerSelf, UserID: "u1"}))
	if !ok || o.Mode != OwnerSelf || o.UserID != "u1" {
		t.Fatalf("owner: %+v %v", o, ok)
	}
}

func TestOwnerConditionFailsClosedWithoutAnOwner(t *testing.T) {
	bind, args := newBinder()
	if got := OwnerCondition(context.Background(), "c.created_by_user_id", bind); got != "FALSE" || len(*args) != 0 {
		t.Fatalf("a context without an owner scope must see nothing, got %q", got)
	}
	// an unknown mode is not "everything" either
	got := OwnerCondition(WithOwner(context.Background(), Owner{Mode: "bogus"}), "c.created_by_user_id", bind)
	if got != "FALSE" {
		t.Fatalf("unknown mode: %q", got)
	}
}

func TestOwnerConditionAll(t *testing.T) {
	bind, args := newBinder()
	if got := OwnerCondition(AllAccess(context.Background()), "c.created_by_user_id", bind); got != "" || len(*args) != 0 {
		t.Fatalf("all: %q %v", got, *args)
	}
}

func TestOwnerConditionSelf(t *testing.T) {
	bind, args := newBinder()
	ctx := WithOwner(context.Background(), Owner{Mode: OwnerSelf, UserID: "u1"})
	got := OwnerCondition(ctx, "c.created_by_user_id", bind)
	if got != "c.created_by_user_id = $1" || len(*args) != 1 || (*args)[0] != "u1" {
		t.Fatalf("self: %q %v", got, *args)
	}
}

func TestOwnerConditionDepartmentKeepsOwnRowsEvenWithNoDepartments(t *testing.T) {
	bind, args := newBinder()
	ctx := WithOwner(context.Background(), Owner{Mode: OwnerDepartment, UserID: "u1"})
	got := OwnerCondition(ctx, "c.created_by_user_id", bind)
	want := "(c.created_by_user_id = $1 OR c.created_by_user_id IN (SELECT ou.id FROM users ou WHERE ou.deleted_at IS NULL AND ou.employee_id IN (SELECT ed.employee_id FROM employee_departments ed WHERE ed.department_id = ANY($2))))"
	if got != want {
		t.Fatalf("department:\n got %q\nwant %q", got, want)
	}
	ids, ok := (*args)[1].([]int)
	if len(*args) != 2 || (*args)[0] != "u1" || !ok || ids == nil || len(ids) != 0 {
		t.Fatalf("args: %#v (a nil department list must be bound as an empty, non-nil one)", *args)
	}
}

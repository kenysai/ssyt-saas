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

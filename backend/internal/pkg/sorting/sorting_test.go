package sorting

import (
	"testing"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

var fields = map[string]string{
	"name":   "e.name",
	"status": "CASE e.status WHEN 'active' THEN 0 ELSE 1 END",
}

func TestOrderByKeepsDefaultWithoutField(t *testing.T) {
	got, err := OrderBy("", "", fields, "e.name, e.id", "e.id")
	if err != nil || got != "e.name, e.id" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestOrderByBuildsStableOrder(t *testing.T) {
	got, err := OrderBy("name", "desc", fields, "", "e.id")
	if err != nil || got != "e.name DESC NULLS LAST, e.id DESC NULLS LAST" {
		t.Fatalf("got %q, %v", got, err)
	}
	// The direction defaults to ascending when the client only names a field.
	got, err = OrderBy("status", "", fields, "", "e.id")
	if err != nil || got != "CASE e.status WHEN 'active' THEN 0 ELSE 1 END ASC NULLS LAST, e.id ASC NULLS LAST" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestOrderByRefusesUnknownFieldOrDirection(t *testing.T) {
	if _, err := OrderBy("unknown", "asc", fields, "", "e.id"); !apperrors.Is(err, apperrors.ParamInvalid) {
		t.Fatalf("unknown field: %v", err)
	}
	if _, err := OrderBy("name", "sideways", fields, "", "e.id"); !apperrors.Is(err, apperrors.ParamInvalid) {
		t.Fatalf("unknown direction: %v", err)
	}
	// A direction without a field has nothing to apply to; it is a bad request, not a silent default order.
	if _, err := OrderBy("", "desc", fields, "e.name, e.id", "e.id"); !apperrors.Is(err, apperrors.ParamInvalid) {
		t.Fatalf("direction without field: %v", err)
	}
}

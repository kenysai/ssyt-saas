package errors

import (
	stderrors "errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestDefPanicsOnADuplicateCode(t *testing.T) {
	Def(http.StatusBadRequest, "TEST_DUPLICATE_ONCE", "一次")
	defer func() {
		if recover() == nil {
			t.Fatal("a second Def of the same code must panic")
		}
	}()
	Def(http.StatusConflict, "TEST_DUPLICATE_ONCE", "两次")
}

func TestRegisteredListsEveryDefByCode(t *testing.T) {
	e := Def(http.StatusConflict, "TEST_REGISTERED", "已登记")
	var found *AppError
	prev := ""
	for _, r := range Registered() {
		if r.Code < prev {
			t.Fatalf("not sorted: %s after %s", r.Code, prev)
		}
		prev = r.Code
		if r.Code == "TEST_REGISTERED" {
			found = r
		}
	}
	if found != e || found.HTTPStatus() != http.StatusConflict {
		t.Fatalf("Registered() does not hold the defined error: %+v", found)
	}
	for _, code := range []string{"INTERNAL_ERROR", "REQUEST_FIELD_REQUIRED", "EMPLOYEE_NOT_FOUND"} {
		ok := false
		for _, r := range Registered() {
			ok = ok || r.Code == code
		}
		if !ok {
			t.Errorf("%s is not registered", code)
		}
	}
}

func TestWithCopiesFillsTheMessageAndStaysTheSameError(t *testing.T) {
	sentinel := Def(http.StatusBadRequest, "TEST_WITH", "公司“{{company}}”中没有职场“{{workplace}}”")
	got := sentinel.With("company", "我司", "workplace", "上海")

	if got == sentinel {
		t.Fatal("With must return a copy")
	}
	if sentinel.Details != nil || sentinel.Message != "公司“{{company}}”中没有职场“{{workplace}}”" {
		t.Fatalf("the sentinel changed: %+v", sentinel)
	}
	if got.Message != "公司“我司”中没有职场“上海”" {
		t.Errorf("message = %q", got.Message)
	}
	d, _ := got.Details.(map[string]any)
	if d["company"] != "我司" || d["workplace"] != "上海" || len(d) != 2 {
		t.Errorf("details = %#v", got.Details)
	}
	if !stderrors.Is(got, sentinel) || !stderrors.Is(fmt.Errorf("wrapped: %w", got), sentinel) {
		t.Error("errors.Is must recognise the copy, wrapped or not, as its sentinel")
	}
	if stderrors.Is(got, Internal) {
		t.Error("errors.Is matched another code")
	}
	// With on a copy keeps the earlier details
	more := got.With("max", 100)
	if d2, _ := more.Details.(map[string]any); d2["company"] != "我司" || d2["max"] != 100 {
		t.Errorf("details after a second With = %#v", more.Details)
	}
	if _, ok := got.Details.(map[string]any)["max"]; ok {
		t.Error("a second With changed the first copy")
	}
}

func TestHTTPStatusFallsBackToTheCodeForLiteralAppErrors(t *testing.T) {
	if s := (&AppError{Code: ErrConflict}).HTTPStatus(); s != http.StatusConflict {
		t.Errorf("literal CONFLICT: %d", s)
	}
	if s := New("SOMETHING_ELSE", "x").HTTPStatus(); s != http.StatusInternalServerError {
		t.Errorf("unknown literal code: %d", s)
	}
	if s := Required("name").HTTPStatus(); s != http.StatusBadRequest {
		t.Errorf("Required: %d", s)
	}
}

func TestHelpers(t *testing.T) {
	if r := Required("name"); r.Code != "REQUEST_FIELD_REQUIRED" || r.Message != "请填写name" ||
		r.Details.(map[string]any)["field"] != "name" {
		t.Errorf("Required: %+v", r)
	}
	if p := Param("id"); p.Code != "REQUEST_PARAM_INVALID" || !strings.Contains(p.Message, "“id”") ||
		p.Details.(map[string]any)["param"] != "id" {
		t.Errorf("Param: %+v", p)
	}
}

func TestRowError(t *testing.T) {
	code, msg, details := RowError(fmt.Errorf("create: %w", Required("name")))
	if code != "REQUEST_FIELD_REQUIRED" || msg != "请填写name" || details["field"] != "name" {
		t.Errorf("AppError row: %s %s %v", code, msg, details)
	}
	code, msg, details = RowError(stderrors.New(`pq: duplicate key value violates unique constraint "x"`))
	if code != "IMPORT_ROW_FAILED" || msg != "该行导入失败" || details != nil {
		t.Errorf("internal error row: %s %s %v", code, msg, details)
	}
}

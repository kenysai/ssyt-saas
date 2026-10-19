//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestAllocationChangeErrorCodes(t *testing.T) {
	f := newAlloc(t)
	env := f.env
	a := env.Assignment(t, f.emp, f.p1, 100, "2024-03-01", "")
	other := env.Employee(t, "别人")
	const remarks = "/api/allocations/changes/remarks"
	before := env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs`)

	param := func(name, query string) coded {
		return coded{name: "param " + query, method: "GET", path: "/api/allocations/changes?" + query, status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": name}}
	}
	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/allocations/changes", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: remarks, body: map[string]any{"employee_id": f.emp, "remark": "x"},
			status: 403, code: "FORBIDDEN"},
		{name: "not JSON", method: "POST", path: remarks, body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "employee as text", method: "POST", path: remarks, body: map[string]any{"employee_id": "E", "remark": "x"},
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "employee_id"}},
		{name: "no employee", method: "POST", path: remarks, body: map[string]any{"remark": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "employee_id"}},
		{name: "blank remark", method: "POST", path: remarks, body: map[string]any{"employee_id": f.emp, "remark": "  "},
			status: 400, code: "ALLOCATION_CHANGE_REMARK_REQUIRED"},
		{name: "remark too long", method: "POST", path: remarks, body: map[string]any{"employee_id": f.emp, "remark": strings.Repeat("备", 501)},
			status: 400, code: "ALLOCATION_CHANGE_REMARK_TOO_LONG", details: map[string]any{"max": float64(500)}},
		{name: "unknown employee", method: "POST", path: remarks, body: map[string]any{"employee_id": 999999, "remark": "x"},
			status: 404, code: "ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND"},
		{name: "unknown project", method: "POST", path: remarks, body: map[string]any{"employee_id": f.emp, "project_id": 999999, "remark": "x"},
			status: 404, code: "ALLOCATION_CHANGE_PROJECT_NOT_FOUND"},
		{name: "unknown assignment", method: "POST", path: remarks, body: map[string]any{"employee_id": f.emp, "assignment_id": 999999, "remark": "x"},
			status: 404, code: "ALLOCATION_CHANGE_ASSIGNMENT_NOT_FOUND"},
		{name: "someone else's assignment", method: "POST", path: remarks, body: map[string]any{"employee_id": other, "assignment_id": a, "remark": "x"},
			status: 400, code: "ALLOCATION_CHANGE_ASSIGNMENT_MISMATCH"},
		param("action", "action=join,fly"),
		param("start_date", "start_date=2024-3-1"),
		param("end_date", "end_date=tomorrow"),
		param("project_id", "project_id=abc"),
		param("employee_id", "employee_id=-1"),
		param("has_remark", "has_remark=maybe"),
		param("source", "source=other"),
		param("sort", "sort=id"),
		param("order", "order=sideways"),
		{name: "dates the wrong way round", method: "GET", path: "/api/allocations/changes?start_date=2024-04-02&end_date=2024-04-01",
			status: 400, code: "ALLOCATION_CHANGE_DATE_ORDER"},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs`); n != before {
		t.Errorf("refused remarks were stored: %d rows, want %d", n, before)
	}
}

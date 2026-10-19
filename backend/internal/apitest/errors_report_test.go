//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestReportErrorCodes(t *testing.T) {
	env := testutil.New(t)
	export := map[string]any{"report_type": "project_summary", "format": "csv"}

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/reports/project-summary", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/reports/export", body: export, status: 403, code: "FORBIDDEN"},
		{name: "page not a number", method: "GET", path: "/api/reports/project-summary?page=abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "page"}},
		{name: "department not a number", method: "GET", path: "/api/reports/employee-allocation?month=2025-06&department_id=x", status: 400,
			code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "department_id"}},
		{name: "no month", method: "GET", path: "/api/reports/employee-allocation", status: 400, code: "ALLOCATION_MONTH_REQUIRED"},
		{name: "month format", method: "GET", path: "/api/reports/employee-allocation?month=2025-6", status: 400, code: "ALLOCATION_MONTH_INVALID"},
		{name: "half a range", method: "GET", path: "/api/reports/employee-allocation?start_month=2025-06", status: 400, code: "ALLOCATION_RANGE_REQUIRED"},
		{name: "range order", method: "GET", path: "/api/reports/monthly-trend?metric=active_employees&start_month=2025-06&end_month=2025-01",
			status: 400, code: "ALLOCATION_RANGE_ORDER"},
		{name: "range too long", method: "GET", path: "/api/reports/monthly-trend?metric=active_employees&start_month=2025-01&end_month=2026-01",
			status: 400, code: "ALLOCATION_RANGE_TOO_LONG", details: map[string]any{"max": float64(12)}},
		{name: "trend without metric", method: "GET", path: "/api/reports/monthly-trend?start_month=2025-01&end_month=2025-02", status: 400,
			code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "metric"}},
		{name: "unknown metric", method: "GET", path: "/api/reports/monthly-trend?metric=bogus&start_month=2025-01&end_month=2025-02", status: 400,
			code: "REPORT_METRIC_INVALID"},
		{name: "export not JSON", method: "POST", path: "/api/reports/export", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "export without type", method: "POST", path: "/api/reports/export", body: map[string]any{"format": "csv"}, status: 400,
			code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "report_type"}},
		{name: "export unknown type", method: "POST", path: "/api/reports/export", body: map[string]any{"report_type": "nope", "format": "csv"}, status: 400,
			code: "REPORT_TYPE_INVALID"},
		{name: "export format", method: "POST", path: "/api/reports/export", body: map[string]any{"report_type": "project_summary", "format": "pdf"}, status: 400,
			code: "REPORT_FORMAT_UNSUPPORTED"},
		{name: "download unknown", method: "GET", path: "/api/reports/download?name=nope.csv", status: 404, code: "REPORT_FILE_NOT_FOUND"},
		{name: "download outside", method: "GET", path: "/api/reports/download?name=..%2F..%2Fetc%2Fpasswd", status: 404, code: "REPORT_FILE_NOT_FOUND"},
	})
}

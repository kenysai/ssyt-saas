//go:build integration

package apitest

import (
	"context"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestAllocationErrorCodes(t *testing.T) {
	f := newAlloc(t)
	env := f.env
	client := env.QueryInt(t, `SELECT client_id FROM projects WHERE id = $1`, f.p1)
	a := env.Assignment(t, f.emp, f.p1, 100, "2024-03-01", "")

	// someone whose assignment on p1 has ended, and who therefore cannot be put on p2 over those days
	endedEmp := env.Employee(t, "已结束")
	ended := env.Assignment(t, endedEmp, f.p1, 100, "2024-01-01", "2024-06-01")
	env.Exec(t, `UPDATE project_assignments SET status = 'left' WHERE id = $1`, ended)

	// someone on two projects at once, 50/50
	parallelEmp := env.Employee(t, "并行")
	par := env.Assignment(t, parallelEmp, f.p1, 50, "2024-01-01", "")
	env.Assignment(t, parallelEmp, f.p2, 50, "2024-01-01", "")

	approved := env.QueryInt(t, `INSERT INTO allocation_adjustments
		(assignment_id, employee_id, project_id, month, original_pct, adjusted_pct, reason, created_by, approved_at)
		VALUES ($1, $2, $3, '2024-04-01', 100, 80, 'r', 'admin', NOW()) RETURNING id`, a, f.emp, f.p1)
	env.Exec(t, `INSERT INTO employee_project_certifications (employee_id, project_id, level, certified_at)
		VALUES ($1, $2, 'L1', '2024-01-01')`, f.emp, f.p1)
	env.Exec(t, `INSERT INTO employee_client_certifications (employee_id, client_id, level, certified_at)
		VALUES ($1, $2, 'L1', '2024-01-01')`, f.emp, client)

	join := func(change func(m map[string]any)) map[string]any {
		m := map[string]any{"employee_id": f.emp, "project_id": f.p2, "join_date": "2024-06-01", "allocation_pct": 50,
			"rebalance": []map[string]any{{"assignment_id": a, "allocation_pct": 50}}}
		if change != nil {
			change(m)
		}
		return m
	}
	assignment := "/api/allocations/assignments/" + itoa(a)
	long := strings.Repeat("因", 501)

	fingerprint := func() string {
		var s string
		if err := env.Pool.QueryRow(context.Background(), `SELECT
			(SELECT COALESCE(md5(string_agg(a::text, ',' ORDER BY a.id)), '') FROM project_assignments a) || '/' ||
			(SELECT COALESCE(md5(string_agg(j::text, ',' ORDER BY j.id)), '') FROM allocation_adjustments j) || '/' ||
			(SELECT COALESCE(md5(string_agg(c::text, ',' ORDER BY c.id)), '') FROM employee_client_certifications c) || '/' ||
			(SELECT COALESCE(md5(string_agg(c::text, ',' ORDER BY c.id)), '') FROM employee_project_certifications c) || '/' ||
			(SELECT count(*) FROM assignment_change_logs)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := fingerprint()

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/allocations/assignments", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/allocations/assignments", body: join(nil), status: 403, code: "FORBIDDEN"},
		{name: "not JSON", method: "POST", path: "/api/allocations/assignments", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "employee as text", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["employee_id"] = "E" }),
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "employee_id"}},

		// required fields
		{name: "join without employee", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { delete(m, "employee_id") }),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "employee_id"}},
		{name: "join without project", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { delete(m, "project_id") }),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "project_id"}},
		{name: "join without date", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { delete(m, "join_date") }),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "join_date"}},
		{name: "rebalance without employee", method: "POST", path: "/api/allocations/rebalance", body: map[string]any{"shares": []any{}},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "employee_id"}},
		{name: "leave without date", method: "POST", path: assignment + "/leave", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "leave_date"}},
		{name: "transfer without target", method: "POST", path: assignment + "/transfer", body: map[string]any{"effective_date": "2024-06-01"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "target_project_id"}},
		{name: "transfer without date", method: "POST", path: assignment + "/transfer", body: map[string]any{"target_project_id": f.p2},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "effective_date"}},
		{name: "adjustment without assignment", method: "POST", path: "/api/allocations/adjustments", body: map[string]any{"month": "2024-04-01", "reason": "r"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "assignment_id"}},
		{name: "adjustment without month", method: "POST", path: "/api/allocations/adjustments", body: map[string]any{"assignment_id": a, "reason": "r"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "month"}},
		{name: "adjustment without reason", method: "POST", path: "/api/allocations/adjustments", body: map[string]any{"assignment_id": a, "month": "2024-04-01"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "reason"}},
		{name: "certification without level", method: "POST", path: "/api/certifications",
			body:   map[string]any{"employee_id": f.emp, "project_id": f.p1, "certified_at": "2024-01-01"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "level"}},
		{name: "client certification not JSON", method: "POST", path: "/api/client-certifications", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},

		// path parameters
		{name: "id not a number", method: "GET", path: "/api/allocations/assignments/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "employee id not a number", method: "GET", path: "/api/allocations/employee/abc?month=2024-03", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "employee_id"}},
		{name: "project id not a number", method: "GET", path: "/api/allocations/project/abc?month=2024-03", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "project_id"}},
		{name: "certification id not a number", method: "DELETE", path: "/api/certifications/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},

		// months
		{name: "employee month missing", method: "GET", path: "/api/allocations/employee/" + itoa(f.emp), status: 400, code: "ALLOCATION_MONTH_REQUIRED"},
		{name: "unallocated month missing", method: "GET", path: "/api/allocations/unallocated", status: 400, code: "ALLOCATION_MONTH_REQUIRED"},
		{name: "monthly month missing", method: "GET", path: "/api/allocations/monthly", status: 400, code: "ALLOCATION_MONTH_REQUIRED"},
		{name: "month not a month", method: "GET", path: "/api/allocations/project/" + itoa(f.p1) + "?month=2024-13", status: 400, code: "ALLOCATION_MONTH_INVALID"},
		{name: "adjustments month", method: "GET", path: "/api/allocations/adjustments?month=2024/04", status: 400, code: "ALLOCATION_MONTH_INVALID"},
		{name: "range half", method: "GET", path: "/api/allocations/monthly?start_month=2024-01", status: 400, code: "ALLOCATION_RANGE_REQUIRED"},
		{name: "range format", method: "GET", path: "/api/allocations/anomalies?start_month=2024-1&end_month=2024-02", status: 400, code: "ALLOCATION_RANGE_INVALID"},
		{name: "range order", method: "GET", path: "/api/allocations/validate?start_month=2024-05&end_month=2024-04", status: 400, code: "ALLOCATION_RANGE_ORDER"},
		{name: "range too long", method: "POST", path: "/api/allocations/recalculate", body: map[string]any{"start_month": "2024-01", "end_month": "2025-01"},
			status: 400, code: "ALLOCATION_RANGE_TOO_LONG", details: map[string]any{"max": float64(12)}},

		// joining
		{name: "join unknown employee", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["employee_id"] = 999999 }),
			status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "join unknown project", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["project_id"] = 999999 }),
			status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "join a project twice", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["project_id"] = f.p1 }),
			status: 400, code: "ALLOCATION_ALREADY_ASSIGNED"},
		{name: "join date", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["join_date"] = "2024/06/01" }),
			status: 400, code: "ALLOCATION_JOIN_DATE_INVALID"},
		{name: "planned leave", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["planned_leave"] = "soon" }),
			status: 400, code: "ALLOCATION_PLANNED_LEAVE_INVALID"},
		{name: "overlaps an ended assignment", method: "POST", path: "/api/allocations/assignments",
			body:   map[string]any{"employee_id": endedEmp, "project_id": f.p2, "join_date": "2024-03-01"},
			status: 409, code: "ALLOCATION_OVERLAPS_ENDED",
			details: map[string]any{"reason": "overlaps_ended_assignment", "project": "P1", "join_date": "2024-01-01", "end_date": "2024-06-01"}},
		{name: "shares miss the parallel one", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { delete(m, "rebalance") }),
			status: 400, code: "ALLOCATION_SHARES_MISMATCH"},
		{name: "a share of 0", method: "POST", path: "/api/allocations/assignments",
			body: join(func(m map[string]any) {
				m["rebalance"] = []map[string]any{{"assignment_id": a, "allocation_pct": 0}}
				m["allocation_pct"] = 100
			}),
			status: 400, code: "ALLOCATION_SHARE_OUT_OF_RANGE", details: map[string]any{"max": float64(100)}},
		{name: "the new share all of it", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["allocation_pct"] = 100 }),
			status: 400, code: "ALLOCATION_SHARE_OUT_OF_RANGE", details: map[string]any{"max": float64(99)}},
		{name: "shares not 100", method: "POST", path: "/api/allocations/assignments", body: join(func(m map[string]any) { m["allocation_pct"] = 30 }),
			status: 400, code: "ALLOCATION_SHARES_SUM", details: map[string]any{"total": float64(80)}},

		// changing an assignment
		{name: "get unknown", method: "GET", path: "/api/allocations/assignments/999999", status: 404, code: "ASSIGNMENT_NOT_FOUND"},
		{name: "update unknown", method: "PUT", path: "/api/allocations/assignments/999999", body: map[string]any{}, status: 404, code: "ASSIGNMENT_NOT_FOUND"},
		{name: "update pct", method: "PUT", path: assignment, body: map[string]any{"allocation_pct": 101}, status: 400, code: "ALLOCATION_PCT_OUT_OF_RANGE"},
		{name: "update planned leave", method: "PUT", path: assignment, body: map[string]any{"planned_leave": "x"}, status: 400, code: "ALLOCATION_PLANNED_LEAVE_INVALID"},
		{name: "update an ended one", method: "PUT", path: "/api/allocations/assignments/" + itoa(ended), body: map[string]any{"role": "x"},
			status: 400, code: "ALLOCATION_LEFT_IMMUTABLE"},
		{name: "update a parallel share", method: "PUT", path: "/api/allocations/assignments/" + itoa(par), body: map[string]any{"allocation_pct": 60},
			status: 400, code: "ALLOCATION_USE_REBALANCE"},
		{name: "rebalance unknown employee", method: "POST", path: "/api/allocations/rebalance", body: map[string]any{"employee_id": 999999, "shares": []any{}},
			status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "rebalance missing one", method: "POST", path: "/api/allocations/rebalance",
			body:   map[string]any{"employee_id": parallelEmp, "shares": []map[string]any{{"assignment_id": par, "allocation_pct": 100}}},
			status: 400, code: "ALLOCATION_SHARES_MISMATCH"},

		// leaving, withdrawing, moving
		{name: "leave unknown", method: "POST", path: "/api/allocations/assignments/999999/leave", body: map[string]any{"leave_date": "2024-06-01"},
			status: 404, code: "ASSIGNMENT_NOT_FOUND"},
		{name: "leave twice", method: "POST", path: "/api/allocations/assignments/" + itoa(ended) + "/leave", body: map[string]any{"leave_date": "2024-07-01"},
			status: 400, code: "ALLOCATION_ALREADY_LEFT"},
		{name: "leave date", method: "POST", path: assignment + "/leave", body: map[string]any{"leave_date": "31.05.2024"},
			status: 400, code: "ALLOCATION_LEAVE_DATE_INVALID"},
		{name: "leave before joining", method: "POST", path: assignment + "/leave", body: map[string]any{"leave_date": "2024-02-29"},
			status: 400, code: "ALLOCATION_LEAVE_BEFORE_JOIN"},
		{name: "leave reason too long", method: "POST", path: assignment + "/leave", body: map[string]any{"leave_date": "2024-06-01", "reason": long},
			status: 400, code: "ALLOCATION_REASON_TOO_LONG", details: map[string]any{"max": float64(500)}},
		{name: "withdraw without reason", method: "POST", path: assignment + "/withdraw", body: map[string]any{"reason": " "},
			status: 400, code: "ALLOCATION_WITHDRAW_REASON_REQUIRED"},
		{name: "withdraw reason too long", method: "POST", path: assignment + "/withdraw", body: map[string]any{"reason": long},
			status: 400, code: "ALLOCATION_REASON_TOO_LONG", details: map[string]any{"max": float64(500)}},
		{name: "withdraw unknown", method: "POST", path: "/api/allocations/assignments/999999/withdraw", body: map[string]any{"reason": "错了"},
			status: 404, code: "ASSIGNMENT_NOT_FOUND"},
		{name: "transfer date", method: "POST", path: assignment + "/transfer", body: map[string]any{"target_project_id": f.p2, "effective_date": "June"},
			status: 400, code: "ALLOCATION_TRANSFER_DATE_INVALID"},
		{name: "transfer before joining", method: "POST", path: assignment + "/transfer", body: map[string]any{"target_project_id": f.p2, "effective_date": "2024-01-01"},
			status: 400, code: "ALLOCATION_TRANSFER_DATE_OUT_OF_RANGE"},
		{name: "transfer more than its share", method: "POST", path: assignment + "/transfer",
			body: map[string]any{"target_project_id": f.p2, "effective_date": "2024-06-01", "allocation_pct": 150}, status: 400, code: "ALLOCATION_TRANSFER_SHARE_INVALID",
			details: map[string]any{"max": float64(100)}},
		{name: "transfer to the same project", method: "POST", path: assignment + "/transfer", body: map[string]any{"target_project_id": f.p1, "effective_date": "2024-06-01"},
			status: 400, code: "ALLOCATION_TRANSFER_SAME_PROJECT"},
		{name: "transfer to an unknown project", method: "POST", path: assignment + "/transfer", body: map[string]any{"target_project_id": 999999, "effective_date": "2024-06-01"},
			status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "transfer onto a project already on", method: "POST", path: "/api/allocations/assignments/" + itoa(par) + "/transfer",
			body: map[string]any{"target_project_id": f.p2, "effective_date": "2024-06-01"}, status: 400, code: "ALLOCATION_ALREADY_ASSIGNED"},
		{name: "transfer an ended one", method: "POST", path: "/api/allocations/assignments/" + itoa(ended) + "/transfer",
			body: map[string]any{"target_project_id": f.p2, "effective_date": "2024-03-01"}, status: 400, code: "ALLOCATION_ALREADY_LEFT"},

		// adjustments
		{name: "adjust unknown assignment", method: "POST", path: "/api/allocations/adjustments",
			body: map[string]any{"assignment_id": 999999, "month": "2024-04-01", "adjusted_pct": 50, "reason": "r"}, status: 404, code: "ASSIGNMENT_NOT_FOUND"},
		{name: "adjust month", method: "POST", path: "/api/allocations/adjustments",
			body: map[string]any{"assignment_id": a, "month": "2024/04", "adjusted_pct": 50, "reason": "r"}, status: 400, code: "ALLOCATION_ADJUSTMENT_MONTH_INVALID"},
		{name: "adjust pct", method: "POST", path: "/api/allocations/adjustments",
			body: map[string]any{"assignment_id": a, "month": "2024-04-01", "adjusted_pct": 101, "reason": "r"}, status: 400, code: "ALLOCATION_ADJUSTED_PCT_OUT_OF_RANGE"},
		{name: "approve unknown", method: "POST", path: "/api/allocations/adjustments/999999/approve", status: 404, code: "ALLOCATION_ADJUSTMENT_NOT_FOUND"},
		{name: "approve twice", method: "POST", path: "/api/allocations/adjustments/" + itoa(approved) + "/approve", status: 409, code: "ALLOCATION_ADJUSTMENT_APPROVED"},

		// project certifications
		{name: "certifications without a filter", method: "GET", path: "/api/certifications", status: 400, code: "ALLOCATION_CERT_FILTER_REQUIRED"},
		{name: "certification by id", method: "GET", path: "/api/certifications/1", status: 400, code: "ALLOCATION_CERT_FILTER_REQUIRED"},
		{name: "certify unknown employee", method: "POST", path: "/api/certifications",
			body: map[string]any{"employee_id": 999999, "project_id": f.p1, "level": "L2", "certified_at": "2024-01-01"}, status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "certify unknown project", method: "POST", path: "/api/certifications",
			body: map[string]any{"employee_id": f.emp, "project_id": 999999, "level": "L2", "certified_at": "2024-01-01"}, status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "certified_at", method: "POST", path: "/api/certifications",
			body: map[string]any{"employee_id": f.emp, "project_id": f.p1, "level": "L2", "certified_at": "yesterday"}, status: 400, code: "ALLOCATION_CERTIFIED_AT_INVALID"},
		{name: "certification twice", method: "POST", path: "/api/certifications",
			body: map[string]any{"employee_id": f.emp, "project_id": f.p1, "level": "L1", "certified_at": "2024-02-01"}, status: 409, code: "ALLOCATION_CERT_TAKEN"},
		{name: "delete unknown certification", method: "DELETE", path: "/api/certifications/999999", status: 404, code: "ALLOCATION_CERT_NOT_FOUND"},

		// client certifications
		{name: "client certifications without a filter", method: "GET", path: "/api/client-certifications", status: 400, code: "ALLOCATION_CLIENT_CERT_FILTER_REQUIRED"},
		{name: "certify unknown client", method: "POST", path: "/api/client-certifications",
			body: map[string]any{"employee_id": f.emp, "client_id": 999999, "level": "L2", "certified_at": "2024-01-01"}, status: 404, code: "CLIENT_NOT_FOUND"},
		{name: "client certification twice", method: "POST", path: "/api/client-certifications",
			body: map[string]any{"employee_id": f.emp, "client_id": client, "level": "L1", "certified_at": "2024-02-01"}, status: 409, code: "ALLOCATION_CLIENT_CERT_TAKEN"},
		{name: "get unknown client certification", method: "GET", path: "/api/client-certifications/999999", status: 404, code: "ALLOCATION_CLIENT_CERT_NOT_FOUND"},
		{name: "update unknown client certification", method: "PUT", path: "/api/client-certifications/999999", body: map[string]any{"level": "L3"},
			status: 404, code: "ALLOCATION_CLIENT_CERT_NOT_FOUND"},
		{name: "delete unknown client certification", method: "DELETE", path: "/api/client-certifications/999999", status: 404, code: "ALLOCATION_CLIENT_CERT_NOT_FOUND"},
		{name: "client certification id", method: "GET", path: "/api/client-certifications/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
	})

	if after := fingerprint(); after != before {
		t.Fatal("a refused request changed assignments, adjustments, certifications or the change log")
	}
}

// An internal error (the database refuses the write) is a 500 INTERNAL_ERROR that says nothing of it.
func TestAllocationInternalErrorsDoNotLeak(t *testing.T) {
	f := newAlloc(t)
	const secret = "secret-internal-detail-5521"
	failNextWrite(t, f.env, "project_assignments", secret)
	r := f.join(t, f.p1, "2024-03-01", 100, nil)
	wantErr(t, r, 500, "INTERNAL_ERROR")
	noLeak(t, r, secret, "SQLSTATE", "failed to")
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments`); n != 0 {
		t.Fatalf("%d assignments stored", n)
	}
}

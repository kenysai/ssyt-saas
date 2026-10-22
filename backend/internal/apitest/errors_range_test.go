//go:build integration

package apitest

import (
	"fmt"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

const (
	aboveInt32 = "3000000000"
	aboveInt64 = "99999999999999999999"
)

// A number that does not fit the integer column (above int32, or above int64 so that it does not even parse) is the
// client's mistake: 400 REQUEST_VALUE_OUT_OF_RANGE (or REQUEST_PARAM_INVALID where the handler reads the number
// itself), never a 500. These paths and queries used to answer 500 because the driver refused the id.
func TestIDsBeyondTheIntegerRangeAreA400(t *testing.T) {
	env := testutil.New(t)
	out := func(r *testutil.Resp) {
		t.Helper()
		if r.Status != 400 {
			t.Fatalf("want 400, got %s", r)
		}
		if c := errCode(t, r); c != "REQUEST_VALUE_OUT_OF_RANGE" && c != "REQUEST_PARAM_INVALID" && c != "RECRUIT_FIELD_INVALID" {
			t.Fatalf("unexpected code %s (%s)", c, r)
		}
	}
	paths := []struct{ method, path string }{
		{"GET", "/api/employees/%s"}, {"PUT", "/api/employees/%s"}, {"DELETE", "/api/employees/%s"},
		{"DELETE", "/api/employees/1/departments/%s"},
		{"GET", "/api/departments/%s"}, {"PUT", "/api/departments/%s"}, {"DELETE", "/api/departments/%s"},
		{"GET", "/api/projects/%s"}, {"PUT", "/api/projects/%s"}, {"DELETE", "/api/projects/%s"},
		{"GET", "/api/clients/%s"}, {"PUT", "/api/clients/%s"}, {"DELETE", "/api/clients/%s"},
		{"GET", "/api/companies/%s/enable"}, {"POST", "/api/companies/%s/enable"},
		{"GET", "/api/allocations/assignments/%s"}, {"PUT", "/api/allocations/assignments/%s"},
		{"GET", "/api/allocations/certifications/employee/%s"},
		{"GET", "/api/candidates/%s"}, {"PUT", "/api/candidates/%s"}, {"DELETE", "/api/candidates/%s"},
		{"POST", "/api/candidates/%s/to-pool"}, {"GET", "/api/candidates/%s/timeline"},
		{"GET", "/api/candidates/%s/offers"}, {"POST", "/api/candidates/%s/interviews"},
		{"PUT", "/api/jobs/%s"}, {"DELETE", "/api/jobs/%s"}, {"PUT", "/api/project-teams/%s"},
		{"GET", "/api/assets/%s"}, {"PUT", "/api/assets/%s"}, {"POST", "/api/assets/%s/outbound"},
		{"GET", "/api/invoices/%s"}, {"GET", "/api/roles/%s"}, {"PUT", "/api/roles/%s/permissions"},
		{"DELETE", "/api/workplaces/%s"}, {"GET", "/api/wecom/sync/records/%s"},
	}
	for _, big := range []string{aboveInt32, aboveInt64} {
		for _, p := range paths {
			path := fmt.Sprintf(p.path, big)
			var body any
			if p.method == "PUT" || p.method == "POST" {
				body = map[string]any{}
			}
			r := env.Do(t, testutil.Admin, p.method, path, body)
			if r.Status == 404 && errCode(t, r) == "ROUTE_NOT_FOUND" {
				continue // a path of this list that is not a route (GET .../enable)
			}
			if r.Status >= 500 {
				t.Errorf("%s %s: %s", p.method, path, r)
				continue
			}
			if p.method == "GET" || p.method == "DELETE" {
				out(r)
			}
		}
	}
	queries := []string{
		"/api/employees?department_id=%s", "/api/employees?company_id=%s", "/api/employees?workplace_id=%s",
		"/api/projects?client_id=%s", "/api/projects?owner_id=%s", "/api/departments?parent_id=%s", "/api/departments?wecom_id=%s",
		"/api/allocations/assignments?employee_id=%s", "/api/allocations/assignments?project_id=%s",
		"/api/allocations/changes?employee_id=%s", "/api/allocations/adjustments?employee_id=%s",
		"/api/candidates?job_id=%s", "/api/certifications?employee_id=%s", "/api/client-certifications?client_id=%s",
		"/api/workplaces?company_id=%s", "/api/wecom/approvals?initiator_id=%s", "/api/wecom/calendar/events?organizer_id=%s",
		"/api/wecom/calendar/upcoming?employee_id=%s", "/api/wecom/sync/pending?sync_record_id=%s",
		"/api/reports/project-summary?client_id=%s", "/api/invoices?page=%s", "/api/allocations/changes?page=%s",
	}
	for _, big := range []string{aboveInt32, aboveInt64, "-" + aboveInt32} {
		for _, q := range queries {
			if r := env.Do(t, testutil.Admin, "GET", fmt.Sprintf(q, big), nil); r.Status >= 500 {
				t.Errorf("GET %s: %s", fmt.Sprintf(q, big), r)
			}
		}
	}
}

// A number in a body that does not fit its column (int4, DECIMAL(15,2), ...) is 400 REQUEST_VALUE_OUT_OF_RANGE and
// nothing is stored.
func TestBodyNumbersBeyondTheColumnAreA400(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "客户")
	emp := env.Employee(t, "员工")
	project := env.Project(t, client, "项目", "P-1")
	for _, c := range []struct {
		method, path string
		body         map[string]any
		stored       string
	}{
		{"POST", "/api/employees", map[string]any{"name": "越界", "company_id": 3000000000}, `SELECT count(*) FROM employees WHERE name = '越界'`},
		{"POST", "/api/projects", map[string]any{"client_id": 3000000000, "name": "越界"}, `SELECT count(*) FROM projects WHERE name = '越界'`},
		{"POST", "/api/projects", map[string]any{"client_id": client, "name": "越界", "contract_amount": 1e20}, `SELECT count(*) FROM projects WHERE name = '越界'`},
		{"POST", "/api/allocations/assignments", map[string]any{"employee_id": 3000000000, "project_id": project, "allocation_pct": 10, "start_date": "2024-01-01"}, `SELECT count(*) FROM project_assignments`},
		{"POST", "/api/allocations/assignments", map[string]any{"employee_id": emp, "project_id": 3000000000, "allocation_pct": 10, "start_date": "2024-01-01"}, `SELECT count(*) FROM project_assignments`},
		{"POST", "/api/assets", map[string]any{"name": "越界", "asset_type": "hardware", "quantity": 3000000000}, `SELECT count(*) FROM assets WHERE name = '越界'`},
		{"POST", "/api/assets", map[string]any{"name": "越界", "asset_type": "hardware", "purchase_price": 1e20}, `SELECT count(*) FROM assets WHERE name = '越界'`},
		{"POST", "/api/jobs", map[string]any{"title": "越界", "project_team_id": 3000000000}, `SELECT count(*) FROM job_vacancies WHERE title = '越界'`},
		{"POST", "/api/candidates", map[string]any{"name": "越界", "phone": "13800000001", "resume_text": "x", "age": 3000000000}, `SELECT count(*) FROM candidates WHERE name = '越界'`},
		{"POST", "/api/candidates", map[string]any{"name": "越界", "phone": "13800000001", "resume_text": "x", "job_id": 3000000000}, `SELECT count(*) FROM candidates WHERE name = '越界'`},
	} {
		r := env.Do(t, testutil.Admin, c.method, c.path, c.body)
		if r.Status >= 500 {
			t.Errorf("%s %s %v: %s", c.method, c.path, c.body, r)
			continue
		}
		if r.Status == 201 || r.Status == 200 {
			t.Errorf("%s %s %v was accepted: %s", c.method, c.path, c.body, r)
		}
		if n := env.QueryInt(t, c.stored); n != 0 {
			t.Errorf("%s %s: %d rows stored", c.method, c.path, n)
		}
	}
}

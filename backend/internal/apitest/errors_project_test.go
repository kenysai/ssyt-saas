//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestClientAndProjectErrorCodes(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "客户")
	busy := env.Client(t, "有项目的客户")
	env.Exec(t, `INSERT INTO projects (client_id, name, status, bu_id) VALUES ($1, '进行中', 'active', $2)`, busy, env.BU(t))
	p := env.Project(t, client, "项目", "P-1")
	env.Exec(t, `UPDATE projects SET status = 'completed' WHERE id = $1`, p)
	path := "/api/projects/" + itoa(p)
	project := func(change func(m map[string]any)) map[string]any {
		m := map[string]any{"client_id": client, "name": "新项目", "bu_id": env.BU(t)}
		if change != nil {
			change(m)
		}
		return m
	}
	fingerprint := func() int {
		return env.QueryInt(t, `SELECT (SELECT count(*) FROM clients) * 1000 + (SELECT count(*) FROM projects) * 10 +
			(SELECT count(*) FROM project_status_logs)`)
	}
	before := fingerprint()

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/projects", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/projects", body: project(nil), status: 403, code: "FORBIDDEN"},

		// clients
		{name: "client not JSON", method: "POST", path: "/api/clients", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "client without name", method: "POST", path: "/api/clients", body: map[string]any{"industry": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "client id", method: "GET", path: "/api/clients/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "get unknown client", method: "GET", path: "/api/clients/999999", status: 404, code: "CLIENT_NOT_FOUND"},
		{name: "update unknown client", method: "PUT", path: "/api/clients/999999", body: map[string]any{"name": "x"}, status: 404, code: "CLIENT_NOT_FOUND"},
		{name: "delete unknown client", method: "DELETE", path: "/api/clients/999999", status: 404, code: "CLIENT_NOT_FOUND"},
		{name: "delete a client with active projects", method: "DELETE", path: "/api/clients/" + itoa(busy), status: 409, code: "CLIENT_HAS_ACTIVE_PROJECTS"},
		{name: "client import without rows", method: "POST", path: "/api/clients/import", body: map[string]any{"rows": []any{}}, status: 400, code: "IMPORT_NO_ROWS"},
		{name: "client import not JSON", method: "POST", path: "/api/clients/import", body: "[", status: 400, code: "REQUEST_BODY_INVALID"},

		// projects
		{name: "project without client", method: "POST", path: "/api/projects", body: project(func(m map[string]any) { delete(m, "client_id") }),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "client_id"}},
		{name: "project client as text", method: "POST", path: "/api/projects", body: project(func(m map[string]any) { m["client_id"] = "客户" }),
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "client_id"}},
		{name: "project of an unknown client", method: "POST", path: "/api/projects", body: project(func(m map[string]any) { m["client_id"] = 999999 }),
			status: 400, code: "PROJECT_CLIENT_NOT_FOUND"},
		{name: "unknown owner", method: "POST", path: "/api/projects", body: project(func(m map[string]any) { m["owner_id"] = 999999 }),
			status: 400, code: "PROJECT_OWNER_NOT_FOUND"},
		{name: "client owner name", method: "POST", path: "/api/projects", body: project(func(m map[string]any) { m["client_owner_name"] = strings.Repeat("名", 101) }),
			status: 400, code: "PROJECT_CLIENT_OWNER_NAME_TOO_LONG", details: map[string]any{"max": float64(100)}},
		{name: "client owner phone", method: "PUT", path: path, body: map[string]any{"client_owner_phone": strings.Repeat("1", 51)},
			status: 400, code: "PROJECT_CLIENT_OWNER_PHONE_TOO_LONG", details: map[string]any{"max": float64(50)}},
		{name: "start date", method: "POST", path: "/api/projects", body: project(func(m map[string]any) { m["start_date"] = "next week" }),
			status: 400, code: "PROJECT_DATE_INVALID", details: map[string]any{"field": "start_date"}},
		{name: "estimated end date", method: "PUT", path: path, body: map[string]any{"estimated_end_date": "2024-02-01T00:00:00Z"},
			status: 400, code: "PROJECT_DATE_INVALID", details: map[string]any{"field": "estimated_end_date"}},
		{name: "project id", method: "GET", path: "/api/projects/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "get unknown project", method: "GET", path: "/api/projects/999999", status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "update unknown project", method: "PUT", path: "/api/projects/999999", body: map[string]any{"name": "x"}, status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "delete unknown project", method: "DELETE", path: "/api/projects/999999", status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "status missing", method: "PUT", path: path + "/status", body: map[string]any{"reason": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "status"}},
		{name: "unknown status", method: "PUT", path: path + "/status", body: map[string]any{"status": "bogus"}, status: 400, code: "PROJECT_STATUS_INVALID"},
		{name: "status not allowed", method: "PUT", path: path + "/status", body: map[string]any{"status": "active"},
			status: 400, code: "PROJECT_STATUS_TRANSITION_INVALID", details: map[string]any{"from": "completed", "to": "active"}},
		{name: "status of unknown project", method: "PUT", path: "/api/projects/999999/status", body: map[string]any{"status": "active"},
			status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "project import without rows", method: "POST", path: "/api/projects/import", body: map[string]any{"rows": []any{}}, status: 400, code: "IMPORT_NO_ROWS"},

		// attachments
		{name: "attachment without name", method: "POST", path: path + "/attachments", body: map[string]any{"file_path": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "attachment of unknown project", method: "POST", path: "/api/projects/999999/attachments", body: map[string]any{"name": "合同"},
			status: 404, code: "PROJECT_NOT_FOUND"},
		{name: "attachment id", method: "DELETE", path: path + "/attachments/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "attachment_id"}},
		{name: "delete unknown attachment", method: "DELETE", path: path + "/attachments/999999", status: 404, code: "PROJECT_ATTACHMENT_NOT_FOUND"},
	})

	if after := fingerprint(); after != before {
		t.Errorf("refused requests changed clients, projects or status logs: %d, want %d", after, before)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM clients WHERE deleted_at IS NOT NULL`); n != 0 {
		t.Error("a refused delete deleted a client")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM projects WHERE id = $1 AND status = 'completed'`, p); n != 1 {
		t.Error("a refused status change changed the project")
	}
}

func TestClientAndProjectImportRowErrorCodes(t *testing.T) {
	env := testutil.New(t)
	env.Client(t, "已有客户")

	r := env.Do(t, testutil.Admin, "POST", "/api/clients/import", map[string]any{"rows": []map[string]any{{"name": ""}}})
	want(t, r, 200)
	rows := r.Map(t)["rows"].([]any)
	wantRow(t, rows[0], "CLIENT_NAME_REQUIRED", "客户名称不能为空", nil)

	r = env.Do(t, testutil.Admin, "POST", "/api/projects/import", map[string]any{"rows": []map[string]any{
		{"name": "", "client_name": "已有客户"},
		{"name": "A"},
		{"name": "B", "client_name": "没有的客户"},
		{"name": "C", "client_name": "已有客户", "owner_employee_no": "NOPE-1"},
		{"name": "D", "client_name": "已有客户", "start_date": "soon"},
		{"name": "E", "client_name": "已有客户", "end_date": "2024/01/01"},
		{"name": "F", "client_name": "已有客户", "estimated_end_date": "x"},
		{"name": "G", "client_name": "已有客户"},
	}})
	want(t, r, 200)
	rows = r.Map(t)["rows"].([]any)
	wantRow(t, rows[0], "PROJECT_NAME_REQUIRED", "项目名称不能为空", nil)
	wantRow(t, rows[1], "PROJECT_IMPORT_CLIENT_REQUIRED", "客户名称不能为空", nil)
	wantRow(t, rows[2], "PROJECT_IMPORT_CLIENT_NOT_FOUND", "找不到客户“没有的客户”", map[string]any{"client": "没有的客户"})
	wantRow(t, rows[3], "PROJECT_IMPORT_OWNER_NOT_FOUND", "找不到工号为“NOPE-1”的负责人", map[string]any{"employee_no": "NOPE-1"})
	wantRow(t, rows[4], "PROJECT_DATE_INVALID", "start_date格式应为 YYYY-MM-DD", map[string]any{"field": "start_date"})
	wantRow(t, rows[5], "PROJECT_DATE_INVALID", "end_date格式应为 YYYY-MM-DD", map[string]any{"field": "end_date"})
	wantRow(t, rows[6], "PROJECT_DATE_INVALID", "estimated_end_date格式应为 YYYY-MM-DD", map[string]any{"field": "estimated_end_date"})
	wantRow(t, rows[7], "PROJECT_IMPORT_BU_REQUIRED", "所属BU不能为空", nil)
	if n := env.QueryInt(t, `SELECT count(*) FROM projects`); n != 0 {
		t.Errorf("failed rows stored %d projects", n)
	}
}

// An internal error while importing a row is reported as IMPORT_ROW_FAILED, without the database's text.
func TestProjectImportRowInternalErrorDoesNotLeak(t *testing.T) {
	env := testutil.New(t)
	env.Client(t, "已有客户")
	env.Department(t, "T-BU", 0)
	const secret = "secret-internal-detail-4410"
	failNextWrite(t, env, "projects", secret)
	failNextWrite(t, env, "clients", secret)
	for _, c := range []struct {
		path string
		row  map[string]any
	}{
		{"/api/projects/import", map[string]any{"name": "A", "client_name": "已有客户", "bu_name": "T-BU"}},
		{"/api/clients/import", map[string]any{"name": "新客户"}},
	} {
		r := env.Do(t, testutil.Admin, "POST", c.path, map[string]any{"rows": []map[string]any{c.row}})
		want(t, r, 200)
		noLeak(t, r, secret, "SQLSTATE", "failed to")
		wantRow(t, r.Map(t)["rows"].([]any)[0], "IMPORT_ROW_FAILED", "该行导入失败", nil)
	}
}

// wantRow checks one row of an import result: its error code, message and (at least) the given details.
func wantRow(t *testing.T, row any, code, message string, details map[string]any) {
	t.Helper()
	m := row.(map[string]any)
	if m["action"] != "error" || m["error_code"] != code || m["error"] != message {
		t.Fatalf("row %v: want error %s %q", m, code, message)
	}
	got, _ := m["error_details"].(map[string]any)
	for k, v := range details {
		if got[k] != v {
			t.Fatalf("row %v: error_details[%q] = %#v, want %#v", m, k, got[k], v)
		}
	}
}

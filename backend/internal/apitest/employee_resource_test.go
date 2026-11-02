//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Internal staff carry an explicit flag, so the project input reports can leave them out without
// guessing from their department or position.
func TestEmployeeProjectResourceFlag(t *testing.T) {
	env := testutil.New(t)

	internal := createEmp(t, env, map[string]any{"name": "内部甲", "is_project_resource": false})
	if internal["is_project_resource"] != false {
		t.Fatalf("created internal employee: is_project_resource = %v", internal["is_project_resource"])
	}
	id := int(internal["id"].(float64))

	got := env.Do(t, testutil.Admin, "GET", "/api/employees/"+itoa(id), nil)
	want(t, got, 200)
	if v := got.Map(t)["is_project_resource"]; v != false {
		t.Fatalf("GET: is_project_resource = %v", v)
	}

	// nil means unchanged on an edit; an explicit true turns the flag back on and is audited.
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{"position": "财务经理"}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id=$1 AND field_name='is_project_resource'`, id); n != 0 {
		t.Fatalf("an omitted flag must not be audited, got %d rows", n)
	}

	want(t, env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{"is_project_resource": true}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id=$1 AND field_name='is_project_resource' AND old_value='false' AND new_value='true'`, id); n != 1 {
		t.Fatalf("flag change audit = %d, want 1", n)
	}

	// New employees default to a project resource, so an old client that omits the field keeps working.
	normal := createEmp(t, env, map[string]any{"name": "项目乙"})
	if normal["is_project_resource"] != true {
		t.Fatalf("default flag = %v", normal["is_project_resource"])
	}
}

// The monthly view, who is unallocated and the bench report are built from the same list, so one
// flag keeps internal staff out of all of them.
func TestAllocationReportsSkipInternalStaff(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	project := env.Project(t, client, "P", "P")

	projectEmp := env.Employee(t, "项目人员")
	env.Assignment(t, projectEmp, project, 100, "2024-01-01", "")

	internalEmp := env.Employee(t, "内部人员")
	env.Exec(t, `UPDATE employees SET is_project_resource = FALSE WHERE id = $1`, internalEmp)
	env.Assignment(t, internalEmp, project, 100, "2024-01-01", "")

	internalIdle := env.Employee(t, "内部闲置")
	env.Exec(t, `UPDATE employees SET is_project_resource = FALSE WHERE id = $1`, internalIdle)

	r := env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?month=2024-03", nil)
	want(t, r, 200)
	var monthly []struct {
		EmployeeID int `json:"employee_id"`
	}
	r.Decode(t, &monthly)
	seen := map[int]bool{}
	for _, row := range monthly {
		seen[row.EmployeeID] = true
	}
	if !seen[projectEmp] || seen[internalEmp] {
		t.Fatalf("monthly: project=%v internal=%v (want true/false)", seen[projectEmp], seen[internalEmp])
	}

	r = env.Do(t, testutil.Admin, "GET", "/api/allocations/unallocated?month=2024-03", nil)
	want(t, r, 200)
	var unallocated struct {
		Employees []struct {
			ID int `json:"id"`
		} `json:"employees"`
	}
	r.Decode(t, &unallocated)
	for _, e := range unallocated.Employees {
		if e.ID == internalIdle || e.ID == internalEmp {
			t.Fatalf("internal employee %d must not be listed as unallocated", e.ID)
		}
	}

	r = env.Do(t, testutil.Admin, "GET", "/api/reports/bench-overload?month=2024-03&category=idle", nil)
	want(t, r, 200)
	var bench struct {
		Items []struct {
			EmployeeName string `json:"employee_name"`
		} `json:"items"`
	}
	r.Decode(t, &bench)
	for _, item := range bench.Items {
		if item.EmployeeName == "内部闲置" || item.EmployeeName == "内部人员" {
			t.Fatalf("internal employee %q must not appear in the bench report", item.EmployeeName)
		}
	}
}

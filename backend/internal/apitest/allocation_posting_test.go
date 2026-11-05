//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The department a month is reported against is the one that month ended in, not today's: a transfer in March must
// not repaint January and February.
func TestTheAllocationReportNamesTheDepartmentOfThatMonth(t *testing.T) {
	env := testutil.New(t)
	before := env.Department(t, "调动前", 0)
	after := env.Department(t, "调动后", 0)
	emp := env.Employee(t, "调过岗的人", before)

	// what a transfer in March leaves behind: the record split on the day of the move, and the current view (which is
	// what the report used to read) on the new department
	env.Exec(t, `UPDATE employee_postings SET valid_to='2025-03-16' WHERE employee_id=$1 AND department_id=$2`,
		emp, before)
	env.Exec(t, `INSERT INTO employee_postings (employee_id, department_id, is_primary, valid_from, source)
		VALUES ($1,$2,TRUE,'2025-03-16','manual')`, emp, after)
	env.Exec(t, `UPDATE employee_departments SET department_id=$2 WHERE employee_id=$1`, emp, after)

	departmentOf := func(path string) map[string]string {
		t.Helper()
		r := env.Do(t, testutil.Admin, "GET", path, nil)
		want(t, r, 200)
		out := map[string]string{}
		for _, it := range items(t, r.Map(t)) {
			name := it["employee_name"].(string)
			if dept, ok := it["department_name"].(string); ok {
				out[name] = dept
			} else {
				out[name] = ""
			}
		}
		return out
	}

	who := "调过岗的人"
	if got := departmentOf("/api/reports/employee-allocation?month=2025-02&page_size=100"); got[who] != "调动前" {
		t.Errorf("February: %q, want the department the month ended in (调动前), not today's", got[who])
	}
	if got := departmentOf("/api/reports/employee-allocation?month=2025-04&page_size=100"); got[who] != "调动后" {
		t.Errorf("April: %q, want the department after the move", got[who])
	}
	if got := departmentOf("/api/reports/employee-allocation?start_month=2025-01&end_month=2025-04&page_size=100"); got[who] != "调动后" {
		t.Errorf("January to April: %q, want the department the period ended in", got[who])
	}

	// the department filter follows the same day: February is the old department, April the new one
	february := func(dept int) map[string]string {
		return departmentOf("/api/reports/employee-allocation?month=2025-02&page_size=100&department_id=" + itoa(dept))
	}
	if _, ok := february(before)[who]; !ok {
		t.Errorf("February filtered by the old department: the person is missing")
	}
	if _, ok := february(after)[who]; ok {
		t.Errorf("February filtered by the new department: the person is in it, but was not there that month")
	}

	// the single-employee view carries the same answer
	r := env.Do(t, testutil.Admin, "GET", "/api/allocations/employee/"+itoa(emp)+"?month=2025-02", nil)
	want(t, r, 200)
	if m := r.Map(t); m["department_id"].(float64) != float64(before) || m["department_name"] != "调动前" {
		t.Errorf("February for one person: %v, want 调动前", m)
	}
}

// A month nobody recorded a department for is reported as no department rather than as today's: the person the
// record does not cover is a gap to be filled, not someone to be guessed at.
func TestAMonthWithNoRecordedDepartmentIsReportedAsNone(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "现在的部门", 0)
	emp := env.Employee(t, "没有记录的人", home)
	env.Exec(t, `DELETE FROM employee_postings WHERE employee_id=$1`, emp)

	r := env.Do(t, testutil.Admin, "GET", "/api/reports/employee-allocation?month=2025-02&page_size=100", nil)
	want(t, r, 200)
	for _, it := range items(t, r.Map(t)) {
		if it["employee_name"] != "没有记录的人" {
			continue
		}
		if it["department_name"] != nil {
			t.Fatalf("department_name = %v, want null", it["department_name"])
		}
		return
	}
	t.Fatalf("the employee is missing from the report")
}

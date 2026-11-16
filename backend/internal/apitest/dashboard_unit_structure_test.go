//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The 事业部 bars are read against the headcount on the same page, so a person must land in one of them: 47 records in
// production carry two rows flagged primary, and joining on the flag alone drew those people in two 事业部 at once
// (704 against 662 on the payroll).
func TestDashboardUnitStructureCountsEachPersonOnce(t *testing.T) {
	env := testutil.New(t)
	_, child, _ := env.DeptTree(t)
	otherBU := env.Department(t, "T-OtherBU", 0) // a second 事业部, so the two rows land in different bars

	// two rows flagged primary, as the WeCom sync leaves them
	twice := env.Employee(t, "twice", child)
	env.Exec(t, `INSERT INTO employee_departments (employee_id, department_id, is_primary) VALUES ($1,$2,TRUE)`, twice, otherBU)
	env.Employee(t, "once", child)
	env.Employee(t, "no department")

	body := getDashboard(t, env, testutil.Admin)
	total := 0
	for _, u := range body.UnitStructure {
		total += u.Busy + u.Idle + u.Other
	}
	if total != body.Stats.ActiveEmployees {
		t.Fatalf("the 事业部 bars add up to %d people, the page says %d are on the payroll: %+v", total, body.Stats.ActiveEmployees, body.UnitStructure)
	}
	if total != 3 {
		t.Fatalf("want the three people counted once each, got %d: %+v", total, body.UnitStructure)
	}
}

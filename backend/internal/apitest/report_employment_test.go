//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// TestReportEmploymentHistory checks that a month's stock is measured at that month's end, not with today's
// employee status. B resigned on 2025-03-15 and C was hired on 2025-04-10, so January/February have two
// people, March one and April/May two again. The old query counted B as active in every month and never
// counted C before today, which made every month in this range two.
func TestReportEmploymentHistory(t *testing.T) {
	env := testutil.New(t)
	root := env.Department(t, "E-Root", 0)
	env.Employee(t, "E-Alice", root)
	bob := env.Employee(t, "E-Bob", root)
	carol := env.Employee(t, "E-Carol", root)
	env.Exec(t, `UPDATE employees SET status='resigned', resign_date='2025-03-15' WHERE id=$1`, bob)
	env.Exec(t, `UPDATE employees SET hire_date='2025-04-10' WHERE id=$1`, carol)

	ok := func(path string) map[string]any {
		t.Helper()
		r := env.Do(t, testutil.Admin, "GET", path, nil)
		want(t, r, 200)
		return r.Map(t)
	}

	trend := ok("/api/reports/monthly-trend?metric=active_employees&start_month=2025-01&end_month=2025-05")
	data := trend["data"].([]any)
	if len(data) != 5 {
		t.Fatalf("want 5 points, got %v", data)
	}
	months := []string{"2025-01", "2025-02", "2025-03", "2025-04", "2025-05"}
	wantValues := []float64{2, 2, 1, 2, 2}
	for i, wantValue := range wantValues {
		point := data[i].(map[string]any)
		if point["month"] != months[i] || point["value"].(float64) != wantValue {
			t.Errorf("point %d = %v, want %s=%v", i, point, months[i], wantValue)
		}
	}

	feb := byName(items(t, ok("/api/reports/headcount-structure?month=2025-02")), "department_name", "E-Root")
	mar := byName(items(t, ok("/api/reports/headcount-structure?month=2025-03")), "department_name", "E-Root")
	if feb == nil || mar == nil {
		t.Fatalf("E-Root missing: feb=%v mar=%v", feb, mar)
	}
	if feb["active_headcount"].(float64) != 2 {
		t.Errorf("2025-02 active_headcount = %v, want 2", feb["active_headcount"])
	}
	if mar["active_headcount"].(float64) != 1 {
		t.Errorf("2025-03 active_headcount = %v, want 1", mar["active_headcount"])
	}
	if mar["resignations"].(float64) != 1 {
		t.Errorf("2025-03 resignations = %v, want 1", mar["resignations"])
	}

	dashboard := ok("/api/reports/dashboard")
	stats := dashboard["stats"].(map[string]any)
	if stats["active_employees"].(float64) != 2 {
		t.Errorf("dashboard active_employees = %v, want 2", stats["active_employees"])
	}
}

// TestReportFutureResignationIsStillEmployed checks the other half of the status/time split: Resign writes
// status='resigned' immediately, but a resignation date in the future does not end employment today. The old
// status='active' queries hid this person from every stock figure.
func TestReportFutureResignationIsStillEmployed(t *testing.T) {
	env := testutil.New(t)
	root := env.Department(t, "E-Future-Root", 0)
	env.Employee(t, "E-Staying", root)
	leaving := env.Employee(t, "E-Leaving", root)
	env.Exec(t, `UPDATE employees SET status='resigned', resign_date='2099-12-31' WHERE id=$1`, leaving)

	ok := func(path string) map[string]any {
		t.Helper()
		r := env.Do(t, testutil.Admin, "GET", path, nil)
		want(t, r, 200)
		return r.Map(t)
	}

	trend := ok("/api/reports/monthly-trend?metric=active_employees&start_month=2025-05&end_month=2025-05")
	point := trend["data"].([]any)[0].(map[string]any)
	if point["value"].(float64) != 2 {
		t.Errorf("2025-05 active_employees = %v, want 2 (a future resignation is still employed)", point["value"])
	}

	row := byName(items(t, ok("/api/reports/headcount-structure?month=2025-05")), "department_name", "E-Future-Root")
	if row == nil {
		t.Fatal("E-Future-Root missing")
	}
	if row["active_headcount"].(float64) != 2 {
		t.Errorf("2025-05 active_headcount = %v, want 2", row["active_headcount"])
	}

	dashboard := ok("/api/reports/dashboard")
	if got := dashboard["stats"].(map[string]any)["active_employees"].(float64); got != 2 {
		t.Errorf("dashboard active_employees = %v, want 2", got)
	}
}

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

// TestReportHeadcountStructureFollowsThePostingOfTheDay checks that a month's department figures come from where
// people were that month, not from where they are now. A transfer in March must not move February's headcount, a
// hire belongs to the department the person joined, and a resignation to the one they left from — both dated on
// the event's own day, which for the person who moved in between is not the department they are in today.
func TestReportHeadcountStructureFollowsThePostingOfTheDay(t *testing.T) {
	env := testutil.New(t)
	x := env.Department(t, "H-X", 0)
	y := env.Department(t, "H-Y", 0)

	// Moved from X to Y on 2025-03-10, so February still has them in X.
	mover := env.Employee(t, "H-Mover", x)
	env.Exec(t, `UPDATE employee_postings SET valid_to = '2025-03-10' WHERE employee_id = $1`, mover)
	env.Exec(t, `INSERT INTO employee_postings (employee_id, department_id, is_primary, valid_from, source)
		VALUES ($1, $2, TRUE, '2025-03-10', 'manual')`, mover, y)

	// Hired into X on 2025-02-15, moved to Y on 2025-03-01, resigned on 2025-03-20: the hire is X's, the
	// resignation is Y's, although today's departments have nothing left of either.
	hired := env.Employee(t, "H-Hired", x)
	env.Exec(t, `UPDATE employees SET hire_date = '2025-02-15', status = 'resigned', resign_date = '2025-03-20' WHERE id = $1`, hired)
	env.Exec(t, `UPDATE employee_postings SET valid_to = '2025-03-01' WHERE employee_id = $1`, hired)
	env.Exec(t, `INSERT INTO employee_postings (employee_id, department_id, is_primary, valid_from, source)
		VALUES ($1, $2, TRUE, '2025-03-01', 'manual')`, hired, y)

	row := func(month, name string) map[string]any {
		t.Helper()
		r := env.Do(t, testutil.Admin, "GET", "/api/reports/headcount-structure?month="+month, nil)
		want(t, r, 200)
		it := byName(items(t, r.Map(t)), "department_name", name)
		if it == nil {
			t.Fatalf("%s missing from %s: %v", name, month, items(t, r.Map(t)))
		}
		return it
	}
	num := func(it map[string]any, key string) float64 { return it[key].(float64) }

	febX, febY := row("2025-02", "H-X"), row("2025-02", "H-Y")
	if num(febX, "active_headcount") != 2 || num(febY, "active_headcount") != 0 {
		t.Fatalf("2025-02 headcount: X=%v Y=%v, want X 2, Y 0", num(febX, "active_headcount"), num(febY, "active_headcount"))
	}
	if num(febX, "new_hires") != 1 || num(febY, "new_hires") != 0 {
		t.Fatalf("2025-02 hires: X=%v Y=%v, want X 1, Y 0", num(febX, "new_hires"), num(febY, "new_hires"))
	}

	marX, marY := row("2025-03", "H-X"), row("2025-03", "H-Y")
	if num(marX, "active_headcount") != 0 || num(marY, "active_headcount") != 1 {
		t.Fatalf("2025-03 headcount: X=%v Y=%v, want X 0, Y 1", num(marX, "active_headcount"), num(marY, "active_headcount"))
	}
	if num(marX, "resignations") != 0 || num(marY, "resignations") != 1 {
		t.Fatalf("2025-03 resignations: X=%v Y=%v, want X 0, Y 1", num(marX, "resignations"), num(marY, "resignations"))
	}
}

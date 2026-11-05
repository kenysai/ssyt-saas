package allocation

import "fmt"

// HeldOn is the SQL condition, for the assignment aliased alias, that its employee holds it on the day in the
// placeholder day (a $n bound to a date): joined by then, and not ended on or before it. An assignment ends with its
// leave date, so a 'left' row whose leave date has come is out — and so is a 'left' row without a date, where the
// status is the only thing that says it ended. planned_leave is the earlier date the person stops working on it.
//
// It is isAssignmentActiveInDateRange for a single day, written in SQL. It lives here, beside the monthly algorithm,
// because every figure that answers "what does this person hold today" is built on it — the dashboard's three states,
// the allocation page's ?state= filter and the summary reports — so no two of them can count differently.
func HeldOn(alias, day string) string {
	return fmt.Sprintf(`%[1]s.deleted_at IS NULL AND %[1]s.join_date <= %[2]s
		AND NOT (%[1]s.status = 'left' AND %[1]s.leave_date IS NOT NULL AND %[1]s.leave_date <= %[2]s)
		AND (%[1]s.planned_leave IS NULL OR %[1]s.planned_leave > %[2]s)`, alias, day)
}

// EmployedOn is the SQL condition, for the employee aliased alias, that they are on the payroll on the day in the
// placeholder day (a $n bound to a date): hired by then and not resigned on or before it. A resigned person without a
// resign date cannot be put on any day, so they are out rather than everywhere. This is the one-day form of the window
// ListEmployeesForMonths counts a month by.
func EmployedOn(alias, day string) string {
	return fmt.Sprintf(`%[1]s.deleted_at IS NULL
		AND (%[1]s.hire_date IS NULL OR %[1]s.hire_date <= %[2]s)
		AND (%[1]s.resign_date IS NULL OR %[1]s.resign_date > %[2]s)
		AND (%[1]s.status = 'active' OR (%[1]s.status = 'resigned' AND %[1]s.resign_date IS NOT NULL))`, alias, day)
}

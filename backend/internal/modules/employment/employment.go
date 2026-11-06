// Package employment is the single definition of "employed on a day" and of the views built on it. A person's
// stored status is not the same question: Resign writes status='resigned' as soon as a resignation date is
// chosen, even when that date is in the future, so status='active' does not mean "on the payroll today".
package employment

import "fmt"

// State is the employment view an API or a page asks for.
type State string

const (
	// Current means on the payroll today. It includes someone whose resignation date is in the future.
	Current State = "current"
	// Upcoming is the subset of Current whose resignation date is still ahead.
	Upcoming State = "upcoming"
	// Left means the resignation date has come, or there is a resigned record with no date to place it.
	Left State = "left"
	// All does not filter by employment.
	All State = "all"
)

// TodaySQL is the business day (Asia/Shanghai) in SQL. The database session runs in UTC, so CURRENT_DATE is
// yesterday between 00:00 and 08:00 Beijing time.
const TodaySQL = "business_today()"

// EmployedOn is the SQL condition, for the employee aliased alias, that they are on the payroll on the day in
// day (a $n placeholder bound to a date, or TodaySQL): hired by then and not resigned on or before it. A
// resigned person without a resign date cannot be placed on any day, so they are out rather than everywhere.
func EmployedOn(alias, day string) string {
	return fmt.Sprintf(`%[1]s.deleted_at IS NULL
		AND (%[1]s.hire_date IS NULL OR %[1]s.hire_date <= %[2]s)
		AND (%[1]s.resign_date IS NULL OR %[1]s.resign_date > %[2]s)
		AND (%[1]s.status = 'active' OR (%[1]s.status = 'resigned' AND %[1]s.resign_date IS NOT NULL))`, alias, day)
}

// Condition is the SQL condition selecting one employment view. It is TRUE for All so callers can always
// append it to a WHERE clause.
func Condition(alias string, state State) string {
	switch state {
	case "", All:
		return "TRUE"
	case Current:
		return EmployedOn(alias, TodaySQL)
	case Upcoming:
		// Current with a resignation still ahead: hired already, resigning later.
		return fmt.Sprintf(`%[1]s.deleted_at IS NULL
			AND (%[1]s.hire_date IS NULL OR %[1]s.hire_date <= %[2]s)
			AND %[1]s.status = 'resigned' AND %[1]s.resign_date > %[2]s`,
			alias, TodaySQL)
	case Left:
		// NOT EmployedOn would also catch someone hired in the future; a left record is explicit.
		return fmt.Sprintf(`%[1]s.deleted_at IS NULL AND %[1]s.status = 'resigned'
			AND (%[1]s.resign_date IS NULL OR %[1]s.resign_date <= %[2]s)`, alias, TodaySQL)
	default:
		return "FALSE"
	}
}

// ParseState reads an ?employment= value. The empty value is All, so a caller that does not send the parameter
// keeps the old unfiltered behaviour; an unknown value is refused.
func ParseState(s string) (State, bool) {
	switch s {
	case "":
		return All, true
	case string(Current):
		return Current, true
	case string(Upcoming):
		return Upcoming, true
	case string(Left):
		return Left, true
	case string(All):
		return All, true
	default:
		return "", false
	}
}

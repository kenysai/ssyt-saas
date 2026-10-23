package report

import (
	"strconv"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
)

// Dates of the recruitment reports. People read days, weeks and months in Beijing time (bizdate.Zone), whatever
// zone the server runs in. A calendar day is a time.Time at 00:00 UTC (what bizdate.Today returns, what pgx scans
// from a date column); an instant that bounds a query is built from it here and handed to the database as a
// timestamptz argument, so no query converts the time zone of a column (that would keep its index from being used).

const (
	dateFmt  = "2006-01-02"
	monthFmt = "2006-01"
	// maxRangeDays is the longest date range a report accepts.
	maxRangeDays = 366
)

// parseDay reads a YYYY-MM-DD parameter; param names it in the error.
func parseDay(param, v string) (time.Time, error) {
	d, err := time.Parse(dateFmt, v)
	if err != nil {
		return time.Time{}, ErrRecruitDateInvalid.With("param", param)
	}
	return d, nil
}

// parseMonth reads a YYYY-MM month as its first day.
func parseMonth(v string) (time.Time, error) {
	m, err := time.Parse(monthFmt, v)
	if err != nil {
		return time.Time{}, ErrRecruitMonthInvalid
	}
	return m, nil
}

// dayStart is the instant a calendar day begins in Beijing.
func dayStart(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, bizdate.Zone)
}

func addDays(d time.Time, n int) time.Time { return d.AddDate(0, 0, n) }

// mondayOf is the Monday of the week the day is in (weeks run Monday to Sunday).
func mondayOf(d time.Time) time.Time {
	back := (int(d.Weekday()) + 6) % 7
	return addDays(d, -back)
}

// monthEnd is the last day of the month that starts on first.
func monthEnd(first time.Time) time.Time { return first.AddDate(0, 1, -1) }

// dayRange is an inclusive range of calendar days; a zero From or To is open on that side.
type dayRange struct{ From, To time.Time }

// Bounds are the half-open instants [from 00:00, to+1 00:00) of the range; a nil side is open.
func (r dayRange) bounds() (from, to *time.Time) {
	if !r.From.IsZero() {
		s := dayStart(r.From)
		from = &s
	}
	if !r.To.IsZero() {
		e := dayStart(addDays(r.To, 1))
		to = &e
	}
	return from, to
}

// Days is the number of days in a closed range.
func (r dayRange) days() int { return int(r.To.Sub(r.From).Hours()/24) + 1 }

// check refuses a range that ends before it starts or is longer than maxRangeDays.
func (r dayRange) check() error {
	if r.From.IsZero() || r.To.IsZero() {
		return nil
	}
	if r.From.After(r.To) {
		return ErrRecruitRangeOrder
	}
	if r.days() > maxRangeDays {
		return ErrRecruitRangeTooLong
	}
	return nil
}

// parseRange reads date_from and date_to; either may be empty (open).
func parseRange(from, to string) (dayRange, error) {
	var r dayRange
	var err error
	if from != "" {
		if r.From, err = parseDay("date_from", from); err != nil {
			return r, err
		}
	}
	if to != "" {
		if r.To, err = parseDay("date_to", to); err != nil {
			return r, err
		}
	}
	return r, r.check()
}

// parseRangeDefault is parseRange for the analysis tabs, which always have a window: nothing given means the last
// 30 days including today; only a start runs to today; only an end starts 29 days before it.
func parseRangeDefault(from, to string, today time.Time) (dayRange, error) {
	r, err := parseRange(from, to)
	if err != nil {
		return r, err
	}
	switch {
	case r.From.IsZero() && r.To.IsZero():
		r.To = today
		r.From = addDays(today, -29)
	case r.To.IsZero():
		r.To = today
	case r.From.IsZero():
		r.From = addDays(r.To, -29)
	}
	return r, r.check()
}

// intParam checks a number against its range; the error names the parameter.
func intParam(param string, v, min, max int) error {
	if v < min || v > max {
		return ErrRecruitNumberRange.With("param", param, "min", min, "max", max)
	}
	return nil
}

func itoa(n int) string { return strconv.Itoa(n) }

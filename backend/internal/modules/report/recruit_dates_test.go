package report

import (
	"errors"
	"testing"
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestMondayOf(t *testing.T) {
	monday := day(2026, 6, 1) // 2026-06-01 is a Monday
	if monday.Weekday() != time.Monday {
		t.Fatal("the fixture is wrong")
	}
	for i := 0; i < 7; i++ {
		if got := mondayOf(addDays(monday, i)); !got.Equal(monday) {
			t.Errorf("%s -> %s, want %s", addDays(monday, i).Weekday(), got.Format(dateFmt), monday.Format(dateFmt))
		}
	}
	if got := mondayOf(day(2026, 5, 31)); !got.Equal(day(2026, 5, 25)) { // a Sunday belongs to the week that began the Monday before
		t.Errorf("Sunday 2026-05-31 -> %s, want 2026-05-25", got.Format(dateFmt))
	}
	if got := mondayOf(day(2027, 1, 1)); !got.Equal(day(2026, 12, 28)) {
		t.Errorf("across the new year: %s", got.Format(dateFmt))
	}
}

func TestMonthBounds(t *testing.T) {
	for _, c := range []struct{ in, first, last string }{
		{"2026-06", "2026-06-01", "2026-06-30"},
		{"2026-12", "2026-12-01", "2026-12-31"},
		{"2028-02", "2028-02-01", "2028-02-29"},
		{"2027-02", "2027-02-01", "2027-02-28"},
	} {
		m, err := parseMonth(c.in)
		if err != nil || m.Format(dateFmt) != c.first || monthEnd(m).Format(dateFmt) != c.last {
			t.Errorf("%s: %v %v %v", c.in, m, monthEnd(m), err)
		}
	}
	for _, bad := range []string{"", "2026", "2026-13", "2026-6", "2026-06-01", "June", "26-06"} {
		if _, err := parseMonth(bad); !errors.Is(err, ErrRecruitMonthInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestDayStartIsBeijingMidnight(t *testing.T) {
	got := dayStart(day(2026, 6, 1))
	if !got.Equal(time.Date(2026, 5, 31, 16, 0, 0, 0, time.UTC)) {
		t.Fatalf("Beijing 2026-06-01 00:00 is 2026-05-31 16:00 UTC, got %s", got.UTC())
	}
}

func TestParseRangeBoundsAreHalfOpen(t *testing.T) {
	r, err := parseRange("2026-06-01", "2026-06-07")
	if err != nil {
		t.Fatal(err)
	}
	from, to := r.bounds()
	if !from.Equal(time.Date(2026, 5, 31, 16, 0, 0, 0, time.UTC)) || !to.Equal(time.Date(2026, 6, 7, 16, 0, 0, 0, time.UTC)) {
		t.Fatalf("[Beijing 06-01 00:00, 06-08 00:00): %s .. %s", from.UTC(), to.UTC())
	}
	if r.days() != 7 {
		t.Fatalf("%d days", r.days())
	}
	open, _ := parseRange("", "")
	if f, e := open.bounds(); f != nil || e != nil {
		t.Fatal("no dates: no bounds")
	}
	oneSided, _ := parseRange("2026-06-01", "")
	if f, e := oneSided.bounds(); f == nil || e != nil {
		t.Fatal("only a start is open at the end")
	}
}

func TestParseRangeErrors(t *testing.T) {
	cases := []struct {
		from, to string
		want     *apperrors.AppError
		param    string
	}{
		{"2026-6-1", "", ErrRecruitDateInvalid, "date_from"},
		{"", "tomorrow", ErrRecruitDateInvalid, "date_to"},
		{"2026-02-30", "", ErrRecruitDateInvalid, "date_from"},
		{"2026-06-08", "2026-06-01", ErrRecruitRangeOrder, ""},
		{"2025-01-01", "2026-01-02", ErrRecruitRangeTooLong, ""}, // 367 days
	}
	for _, c := range cases {
		_, err := parseRange(c.from, c.to)
		var app *apperrors.AppError
		if !errors.As(err, &app) || !errors.Is(err, c.want) {
			t.Errorf("%s..%s: %v, want %s", c.from, c.to, err, c.want.Code)
			continue
		}
		if c.param != "" {
			if d, _ := app.Details.(map[string]any); d["param"] != c.param {
				t.Errorf("%s..%s: names %v, want %s", c.from, c.to, app.Details, c.param)
			}
		}
	}
	if _, err := parseRange("2025-01-01", "2026-01-01"); err != nil { // 366 days (2025-01-01 .. 2026-01-01 inclusive is 366)
		t.Errorf("366 days is allowed: %v", err)
	}
	if _, err := parseRange("2026-06-01", "2026-06-01"); err != nil {
		t.Errorf("a one-day range: %v", err)
	}
}

func TestParseRangeDefault(t *testing.T) {
	today := day(2026, 6, 15)
	for _, c := range []struct{ from, to, wantFrom, wantTo string }{
		{"", "", "2026-05-17", "2026-06-15"}, // 30 days including today
		{"2026-06-01", "", "2026-06-01", "2026-06-15"},
		{"", "2026-06-10", "2026-05-12", "2026-06-10"},
		{"2026-06-01", "2026-06-02", "2026-06-01", "2026-06-02"},
	} {
		r, err := parseRangeDefault(c.from, c.to, today)
		if err != nil || r.From.Format(dateFmt) != c.wantFrom || r.To.Format(dateFmt) != c.wantTo {
			t.Errorf("%q..%q: %s..%s %v, want %s..%s", c.from, c.to, r.From.Format(dateFmt), r.To.Format(dateFmt), err, c.wantFrom, c.wantTo)
		}
	}
	if r, _ := parseRangeDefault("", "", today); r.days() != 30 {
		t.Errorf("the default window is 30 days: %d", r.days())
	}
	if _, err := parseRangeDefault("2020-01-01", "", today); !errors.Is(err, ErrRecruitRangeTooLong) {
		t.Errorf("a start far in the past runs to today and is too long: %v", err)
	}
}

func TestIntParam(t *testing.T) {
	if intParam("days", 30, 1, 3650) != nil || intParam("days", 1, 1, 3650) != nil || intParam("days", 3650, 1, 3650) != nil {
		t.Error("the limits are inclusive")
	}
	for _, v := range []int{0, -1, 3651} {
		if err := intParam("days", v, 1, 3650); !errors.Is(err, ErrRecruitNumberRange) {
			t.Errorf("%d: %v", v, err)
		}
	}
}

// The report's "today" is the Beijing calendar day of the clock, not the server's: between 16:00 and 24:00 UTC the
// two differ.
func TestTodayIsTheBeijingDay(t *testing.T) {
	rr := &RecruitReports{}
	for _, c := range []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 6, 1, 17, 30, 0, 0, time.UTC), "2026-06-02"}, // UTC still June 1st
		{time.Date(2026, 6, 1, 15, 59, 0, 0, time.UTC), "2026-06-01"},
		{time.Date(2026, 6, 1, 16, 0, 0, 0, time.UTC), "2026-06-02"},
		{time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), "2027-01-01"},
		{time.Date(2026, 6, 1, 3, 0, 0, 0, time.FixedZone("EDT", -4*3600)), "2026-06-01"}, // 07:00 UTC, 15:00 Beijing
	} {
		rr.now = func() time.Time { return c.now }
		if got := rr.today().Format(dateFmt); got != c.want {
			t.Errorf("%s: today is %s, want %s", c.now, got, c.want)
		}
	}
}

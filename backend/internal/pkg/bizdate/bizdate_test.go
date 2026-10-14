package bizdate

import (
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	utc := func(y int, m time.Month, d, h, mi, s int) time.Time { return time.Date(y, m, d, h, mi, s, 0, time.UTC) }
	want := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)
	newYork := time.FixedZone("EDT", -4*60*60)

	cases := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{"evening UTC is already tomorrow in Beijing", utc(2026, 10, 13, 17, 30, 0), want},
		{"early morning UTC is the same day in Beijing", utc(2026, 10, 14, 0, 30, 0), want},
		{"last second before Beijing midnight", utc(2026, 10, 13, 15, 59, 59), time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)},
		{"Beijing midnight", utc(2026, 10, 13, 16, 0, 0), want},
		{"late evening UTC, still the same Beijing day", utc(2026, 10, 14, 15, 59, 59), want},
		{"input in another zone: same instant as UTC 17:30 the day before", time.Date(2026, 10, 13, 13, 30, 0, 0, newYork), want},
		{"input in Beijing", time.Date(2026, 10, 14, 1, 0, 0, 0, Zone), want},
		{"year end rolls over", utc(2026, 12, 31, 20, 0, 0), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Today(c.in)
			if !got.Equal(c.want) || got.Location() != time.UTC {
				t.Fatalf("Today(%v) = %v (%v), want %v (UTC)", c.in, got, got.Location(), c.want)
			}
		})
	}
}

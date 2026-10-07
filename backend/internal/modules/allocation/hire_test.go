package allocation

import (
	"testing"
	"time"
)

func TestCountedMonths(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	months := []time.Time{d("2026-01-01"), d("2026-02-01"), d("2026-03-01"), d("2026-04-01")}
	hire := func(s string) *time.Time { v := d(s); return &v }
	cases := []struct {
		name string
		hire *time.Time
		want []string
	}{
		{"mid-range", hire("2026-03-15"), []string{"2026-03", "2026-04"}},
		{"first month", hire("2026-01-20"), []string{"2026-01", "2026-02", "2026-03", "2026-04"}},
		{"last month", hire("2026-04-30"), []string{"2026-04"}},
		{"after range", hire("2026-05-01"), nil},
		{"before range", hire("2025-06-10"), []string{"2026-01", "2026-02", "2026-03", "2026-04"}},
		{"null", nil, []string{"2026-01", "2026-02", "2026-03", "2026-04"}},
		{"last day of month counted", hire("2026-02-28"), []string{"2026-02", "2026-03", "2026-04"}},
		{"first of next month excluded", hire("2026-03-01"), []string{"2026-03", "2026-04"}},
		{"time of day ignored", func() *time.Time { v := time.Date(2026, 2, 28, 23, 59, 0, 0, time.UTC); return &v }(), []string{"2026-02", "2026-03", "2026-04"}},
	}
	for _, c := range cases {
		got := countedMonths(months, c.hire)
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v want %v", c.name, got, c.want)
		}
		for i, m := range got {
			if m.Format("2006-01") != c.want[i] {
				t.Fatalf("%s: got %v want %v", c.name, got, c.want)
			}
		}
	}
}

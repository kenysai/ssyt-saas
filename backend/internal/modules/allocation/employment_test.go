package allocation

import (
	"testing"
	"time"
)

// The month view counts a person in the months they were employed, and only those: from the month they were hired
// (however late in it) up to the month they resigned (however early in it). A resigned person's months do not stop
// existing because they left.
func TestEmployedIn(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ptr := func(s string) *time.Time {
		if s == "" {
			return nil
		}
		v := d(s)
		return &v
	}
	months := []string{"2026-01", "2026-02", "2026-03", "2026-04", "2026-05"}
	cases := []struct {
		name         string
		hire, resign string
		want         []string
	}{
		{"never hired in range", "2026-06-01", "", nil},
		{"hired mid-range", "2026-03-15", "", []string{"2026-03", "2026-04", "2026-05"}},
		{"hired before", "2020-01-02", "", months},
		{"hired on the last day", "2026-05-31", "", []string{"2026-05"}},
		{"hired on the first of a month", "2026-03-01", "", []string{"2026-03", "2026-04", "2026-05"}},
		{"unknown hire date counts every month", "", "", months},
		{"resigned mid-range", "2020-01-02", "2026-03-20", []string{"2026-01", "2026-02", "2026-03"}},
		{"resigned on the first of a month", "2020-01-02", "2026-03-01", []string{"2026-01", "2026-02"}},
		{"resigned on the last day", "2020-01-02", "2026-03-31", []string{"2026-01", "2026-02", "2026-03"}},
		{"resigned after the range", "2020-01-02", "2026-09-30", months},
		{"hired and resigned in the same month", "2026-03-01", "2026-03-02", []string{"2026-03"}},
		{"resigned before being hired", "2026-04-01", "2026-03-01", nil},
	}
	for _, c := range cases {
		emp := &EmployeeInfo{HireDate: ptr(c.hire), ResignDate: ptr(c.resign)}
		var got []string
		for _, m := range months {
			if employedIn(emp, d(m+"-01")) {
				got = append(got, m)
			}
		}
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v want %v", c.name, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s: got %v want %v", c.name, got, c.want)
			}
		}
	}
}

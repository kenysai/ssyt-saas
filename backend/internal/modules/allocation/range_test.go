package allocation

import (
	"errors"
	"testing"
	"time"
)

func mo(s string) time.Time {
	t, _ := time.Parse("2006-01", s)
	return t
}

func TestParseMonthRange(t *testing.T) {
	cases := []struct {
		name, month, start, end string
		n                       int
		err                     error
	}{
		{"single month", "2024-03", "", "", 1, nil},
		{"start=end", "", "2024-03", "2024-03", 1, nil},
		{"range wins over month", "2023-01", "2024-03", "2024-05", 3, nil},
		{"cross year", "", "2024-11", "2025-02", 4, nil},
		{"12 months ok", "", "2024-01", "2024-12", 12, nil},
		{"13 months", "", "2024-01", "2025-01", 0, ErrRangeTooLong},
		{"only start", "", "2024-01", "", 0, ErrRangeRequired},
		{"only end", "", "", "2024-01", 0, ErrRangeRequired},
		{"bad format", "", "2024-1", "2024-02", 0, ErrRangeFormat},
		{"order", "", "2024-05", "2024-04", 0, ErrRangeOrder},
		{"nothing", "", "", "", 0, ErrMonthRequired},
		{"bad month", "x", "", "", 0, ErrMonthFormat},
	}
	for _, c := range cases {
		got, err := parseMonthRange(c.month, c.start, c.end)
		if !errors.Is(err, c.err) {
			t.Fatalf("%s: err=%v want %v", c.name, err, c.err)
		}
		if len(got) != c.n {
			t.Fatalf("%s: len=%d want %d", c.name, len(got), c.n)
		}
	}
	got, _ := parseMonthRange("", "2024-11", "2025-02")
	for i, w := range []string{"2024-11", "2024-12", "2025-01", "2025-02"} {
		if got[i].Format("2006-01") != w {
			t.Fatalf("order: %v", got)
		}
	}
}

func mon(m string, total int, ps ...ProjectAllocationDetail) *MonthlyAllocation {
	return &MonthlyAllocation{EmployeeID: 1, EmployeeName: "E", Month: mo(m), TotalPct: total, IsValid: total == 100, Projects: ps}
}

func pd(id, pct int) ProjectAllocationDetail {
	return ProjectAllocationDetail{ProjectID: id, Percentage: pct}
}

func TestAggregateMonthlySingleIsIdentity(t *testing.T) {
	in := mon("2024-03", 100, pd(1, 100))
	out := aggregateMonthly([]*MonthlyAllocation{in})
	if out.TotalPct != 100 || !out.IsValid || len(out.Projects) != 1 || out.Months != 1 || len(out.AbnormalMonths) != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestAggregateMonthlyAbsentProjectCountsAsZero(t *testing.T) {
	out := aggregateMonthly([]*MonthlyAllocation{
		mon("2024-01", 100, pd(1, 100)),
		mon("2024-02", 100, pd(1, 100)),
		mon("2024-03", 100, pd(1, 50), pd(2, 50)),
		mon("2024-04", 100, pd(1, 50), pd(2, 50)),
	})
	if out.Months != 4 || out.TotalPct != 100 || !out.IsValid || len(out.AbnormalMonths) != 0 {
		t.Fatalf("%+v", out)
	}
	if out.Projects[0].ProjectID != 1 || out.Projects[0].Percentage != 75 || out.Projects[1].ProjectID != 2 || out.Projects[1].Percentage != 25 {
		t.Fatalf("%+v", out.Projects)
	}
}

func TestAggregateMonthlyAbnormalAndRounding(t *testing.T) {
	out := aggregateMonthly([]*MonthlyAllocation{
		mon("2024-01", 100, pd(1, 100)),
		mon("2024-02", 200, pd(1, 100), pd(2, 100)),
		mon("2024-03", 0),
	})
	// total avg = 300/3 = 100 but not valid; project 1 avg 66.67 -> 67, project 2 33.33 -> 33
	if out.TotalPct != 100 || out.IsValid {
		t.Fatalf("%+v", out)
	}
	if len(out.AbnormalMonths) != 2 || out.AbnormalMonths[0] != (AbnormalMonth{"2024-02", 200}) || out.AbnormalMonths[1] != (AbnormalMonth{"2024-03", 0}) {
		t.Fatalf("%+v", out.AbnormalMonths)
	}
	if out.Projects[0].Percentage != 67 || out.Projects[1].Percentage != 33 {
		t.Fatalf("%+v", out.Projects)
	}
}

func TestAggregateIssue(t *testing.T) {
	if aggregateIssue([]*MonthlyAllocation{mon("2024-01", 100), mon("2024-02", 100)}) != nil {
		t.Fatal("valid employee must not be an issue")
	}
	// single month keeps legacy wording
	is := aggregateIssue([]*MonthlyAllocation{mon("2024-01", 200)})
	if is.IssueType != "over_allocated" || is.Message != "Over-allocated: 200% (exceeds 100%)" || is.Months != nil || is.MonthCount != 1 {
		t.Fatalf("%+v", is)
	}
	is = aggregateIssue([]*MonthlyAllocation{mon("2024-01", 0)})
	if is.IssueType != "under_allocated" || is.Message != "Under-allocated: 0% (below 100%)" || is.MonthCount != 1 {
		t.Fatalf("%+v", is)
	}
	// period: any over month -> over_allocated
	is = aggregateIssue([]*MonthlyAllocation{mon("2024-01", 100), mon("2024-02", 200), mon("2024-03", 50), mon("2024-04", 100)})
	if is.IssueType != "over_allocated" || is.TotalPct != 113 || is.Message != "Abnormal in 2 of 4 months" || len(is.Months) != 2 || is.MonthCount != 4 ||
		is.Months[0] != (IssueMonth{"2024-02", 200, "over_allocated"}) || is.Months[1] != (IssueMonth{"2024-03", 50, "under_allocated"}) {
		t.Fatalf("%+v", is)
	}
	is = aggregateIssue([]*MonthlyAllocation{mon("2024-01", 100), mon("2024-02", 50)})
	if is.IssueType != "under_allocated" {
		t.Fatalf("%+v", is)
	}
}

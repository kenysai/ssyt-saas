package allocation

import (
	"fmt"
	"sort"
	"time"
)

// MaxRangeMonths is the longest month range (inclusive) a period query may span.
const MaxRangeMonths = 12

// parseMonthRange resolves the month filter into the ascending list of month starts.
// start/end win over month; a single month yields a one-element list.
func parseMonthRange(month, start, end string) ([]time.Time, error) {
	if start == "" && end == "" {
		if month == "" {
			return nil, ErrMonthRequired
		}
		m, err := time.Parse("2006-01", month)
		if err != nil {
			return nil, ErrMonthFormat
		}
		return []time.Time{m}, nil
	}
	if start == "" || end == "" {
		return nil, ErrRangeRequired
	}
	s, err1 := time.Parse("2006-01", start)
	e, err2 := time.Parse("2006-01", end)
	if err1 != nil || err2 != nil {
		return nil, ErrRangeFormat
	}
	if e.Before(s) {
		return nil, ErrRangeOrder
	}
	n := (e.Year()-s.Year())*12 + int(e.Month()-s.Month()) + 1
	if n > MaxRangeMonths {
		return nil, ErrRangeTooLong
	}
	months := make([]time.Time, 0, n)
	for i := 0; i < n; i++ {
		months = append(months, s.AddDate(0, i, 0))
	}
	return months, nil
}

// roundedAvg returns sum/n rounded to the nearest integer (half up) for non-negative sums.
func roundedAvg(sum, n int) int {
	return (2*sum + n) / (2 * n)
}

// abnormalMonths lists the months whose total is not exactly 100.
func abnormalMonths(perMonth []*MonthlyAllocation) []AbnormalMonth {
	var out []AbnormalMonth
	for _, m := range perMonth {
		if m.TotalPct != 100 {
			out = append(out, AbnormalMonth{Month: m.Month.Format("2006-01"), TotalPct: m.TotalPct})
		}
	}
	return out
}

// aggregateMonthly folds one employee's per-month results (ascending) into a single
// period result. A single month is returned unchanged (plus months=1).
func aggregateMonthly(perMonth []*MonthlyAllocation) *MonthlyAllocation {
	n := len(perMonth)
	if n == 0 {
		return nil
	}
	if n == 1 {
		one := *perMonth[0]
		one.Months = 1
		return &one
	}

	res := &MonthlyAllocation{
		EmployeeID:   perMonth[0].EmployeeID,
		EmployeeName: perMonth[0].EmployeeName,
		Month:        perMonth[0].Month,
		Months:       n,
		// the last month's department: a period is reported against where it ended
		DepartmentID:   perMonth[n-1].DepartmentID,
		DepartmentName: perMonth[n-1].DepartmentName,
	}
	sums := map[int]int{}
	details := map[int]ProjectAllocationDetail{}
	totalSum := 0
	for _, m := range perMonth {
		totalSum += m.TotalPct
		for _, p := range m.Projects {
			sums[p.ProjectID] += p.Percentage
			if _, ok := details[p.ProjectID]; !ok {
				details[p.ProjectID] = p
			}
		}
	}
	res.Projects = make([]ProjectAllocationDetail, 0, len(details))
	for id, d := range details {
		d.Percentage = roundedAvg(sums[id], n)
		res.Projects = append(res.Projects, d)
	}
	sort.Slice(res.Projects, func(i, j int) bool {
		if res.Projects[i].Percentage != res.Projects[j].Percentage {
			return res.Projects[i].Percentage > res.Projects[j].Percentage
		}
		return res.Projects[i].ProjectID < res.Projects[j].ProjectID
	})
	res.TotalPct = roundedAvg(totalSum, n)
	res.AbnormalMonths = abnormalMonths(perMonth)
	res.IsValid = len(res.AbnormalMonths) == 0
	return res
}

// aggregateIssue returns the anomaly for one employee over the period, or nil when
// every month totals exactly 100. A single month keeps the original message format.
func aggregateIssue(perMonth []*MonthlyAllocation) *AllocationIssue {
	n := len(perMonth)
	if n == 0 {
		return nil
	}
	abn := abnormalMonths(perMonth)
	if len(abn) == 0 {
		return nil
	}
	issue := &AllocationIssue{EmployeeID: perMonth[0].EmployeeID, EmployeeName: perMonth[0].EmployeeName, MonthCount: n}
	if n == 1 {
		t := perMonth[0].TotalPct
		issue.TotalPct = t
		if t > 100 {
			issue.IssueType = "over_allocated"
			issue.Message = fmt.Sprintf("Over-allocated: %d%% (exceeds 100%%)", t)
		} else {
			issue.IssueType = "under_allocated"
			issue.Message = fmt.Sprintf("Under-allocated: %d%% (below 100%%)", t)
		}
		return issue
	}

	sum := 0
	for _, m := range perMonth {
		sum += m.TotalPct
	}
	issue.TotalPct = roundedAvg(sum, n)
	issue.IssueType = "under_allocated"
	issue.Months = make([]IssueMonth, 0, len(abn))
	for _, a := range abn {
		it := "under_allocated"
		if a.TotalPct > 100 {
			it = "over_allocated"
			issue.IssueType = "over_allocated"
		}
		issue.Months = append(issue.Months, IssueMonth{Month: a.Month, TotalPct: a.TotalPct, IssueType: it})
	}
	issue.Message = fmt.Sprintf("Abnormal in %d of %d months", len(abn), n)
	return issue
}

// employedIn reports whether the employee worked during the month (month start): hired on or before its last day, and
// not gone before its first one. ResignDate, like an assignment's leave date, is the first day they were not employed,
// so the month they left in still counts. The employee list is already limited to people employed somewhere in the
// range; this is what narrows them to one month. A nil date is unknown, not absent: every month counts.
func employedIn(emp *EmployeeInfo, month time.Time) bool {
	if emp.HireDate != nil && emp.HireDate.After(monthEndOf(month)) {
		return false
	}
	if emp.ResignDate != nil && !emp.ResignDate.After(monthStartOf(month)) {
		return false
	}
	return true
}

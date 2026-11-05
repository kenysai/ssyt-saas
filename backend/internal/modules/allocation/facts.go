package allocation

import (
	"context"
	"time"
)

// MonthlyFact is one person's share of a month on one project, in the department they were in at the time: the unit
// the internal settlement charges, as Percentage/100 man-months. A month split by a transfer is two facts, and their
// sum is the month's percentage on that project.
type MonthlyFact struct {
	EmployeeID   int
	EmployeeName string
	EmployeeNo   string
	BaseLevel    string
	ProjectID    int
	DepartmentID int // 0 when the month has a day no posting covers
	Percentage   float64
}

// MonthlyFacts is every fact of the month, for everyone the month counts. It is the same calculation the allocation
// pages report - calculateMonthly - asked once for the whole company, because what one BU owes another is the sum of
// the facts whose department sits in one BU and whose project sits in another.
//
// Two differences from the pages' employee list: a month's settlement charges everyone who was here, so
// is_project_resource does not filter anyone out, and the figure is the company's own, so no data scope applies.
func (s *Service) MonthlyFacts(ctx context.Context, month time.Time) ([]MonthlyFact, error) {
	employees, err := s.repo.ListEmployedInMonth(ctx, month)
	if err != nil {
		return nil, err
	}

	ids := make([]int, 0, len(employees))
	for _, e := range employees {
		if employedIn(e, month) {
			ids = append(ids, e.ID)
		}
	}
	spans, err := s.spansFor(ctx, ids, month)
	if err != nil {
		return nil, err
	}
	assignments, err := s.repo.ListAssignmentsOfEmployees(ctx, ids)
	if err != nil {
		return nil, err
	}

	facts := make([]MonthlyFact, 0)
	for _, e := range employees {
		if !employedIn(e, month) {
			continue
		}
		_, monthFacts := s.calculateMonthly(assignments[e.ID], spans[e.ID], month)
		for _, f := range monthFacts {
			if f.Percentage <= 0 {
				continue
			}
			facts = append(facts, MonthlyFact{
				EmployeeID:   e.ID,
				EmployeeName: e.Name,
				EmployeeNo:   e.EmployeeNo,
				BaseLevel:    e.BaseLevel,
				ProjectID:    f.ProjectID,
				DepartmentID: f.DepartmentID,
				Percentage:   f.Percentage,
			})
		}
	}
	return facts, nil
}

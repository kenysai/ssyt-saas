package employee

import (
	"context"
	"fmt"
	"time"
)

// Timeline is the history of one person: the departments they were posted in and the projects they worked on.
// employee_departments and the current assignments only ever hold today's answer, so without this the drawer could
// not say why last month's report counted them somewhere else.
type Timeline struct {
	Postings    []TimelinePosting    `json:"postings"`
	Assignments []TimelineAssignment `json:"assignments"`
}

// TimelinePosting is one stretch in one department, oldest first. A transfer on the 15th ends the old posting that
// day and opens the new one the same day, so [from, to) are the days that belong to it; To is empty while it runs.
type TimelinePosting struct {
	DepartmentID   int     `json:"department_id"`
	DepartmentName string  `json:"department_name"`
	IsPrimary      bool    `json:"is_primary"`
	From           string  `json:"from"` // YYYY-MM-DD
	To             *string `json:"to"`   // nil = still there
}

// TimelineAssignment is one stay on one project. The percentage is what was asked for when the person joined, not
// what a month worked out to; the plan is shown apart from the actual end so a planned leave is not read as history.
type TimelineAssignment struct {
	ID           int     `json:"id"`
	ProjectID    int     `json:"project_id"`
	ProjectName  string  `json:"project_name"`
	Status       string  `json:"status"` // active | planned | suspended | left
	Percentage   int     `json:"percentage"`
	JoinDate     string  `json:"join_date"`     // YYYY-MM-DD
	LeaveDate    *string `json:"leave_date"`    // nil = has not left
	PlannedLeave *string `json:"planned_leave"` // nil = no plan
}

const dayLayout = "2006-01-02"

func dayText(t time.Time) string { return t.Format(dayLayout) }

// TimelinePostings reads the record of where the person was, including departments that have since been deleted: the
// name is kept with the row, so an old stretch still reads as it did.
func (r *Repository) TimelinePostings(ctx context.Context, employeeID int) ([]TimelinePosting, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.department_id, COALESCE(d.name, ''), p.is_primary, p.valid_from, p.valid_to
		FROM employee_postings p
		LEFT JOIN departments d ON d.id = p.department_id
		WHERE p.employee_id = $1
		ORDER BY p.valid_from, p.department_id`, employeeID)
	if err != nil {
		return nil, fmt.Errorf("read the postings: %w", err)
	}
	defer rows.Close()

	out := make([]TimelinePosting, 0)
	for rows.Next() {
		var p TimelinePosting
		var from time.Time
		var to *time.Time
		if err := rows.Scan(&p.DepartmentID, &p.DepartmentName, &p.IsPrimary, &from, &to); err != nil {
			return nil, fmt.Errorf("read the postings: %w", err)
		}
		p.From = dayText(from)
		if to != nil {
			text := dayText(*to)
			p.To = &text
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the postings: %w", err)
	}
	return out, nil
}

// TimelineAssignments reads the project stays of the person, newest join first. A stay that was removed is gone:
// that is what removing it means, and a report of the month it covered was already written.
func (r *Repository) TimelineAssignments(ctx context.Context, employeeID int) ([]TimelineAssignment, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT a.id, a.project_id, p.name, a.status, a.allocation_pct, a.join_date, a.leave_date, a.planned_leave
		FROM project_assignments a
		JOIN projects p ON p.id = a.project_id
		WHERE a.employee_id = $1 AND a.deleted_at IS NULL
		ORDER BY a.join_date DESC, a.id DESC`, employeeID)
	if err != nil {
		return nil, fmt.Errorf("read the assignments: %w", err)
	}
	defer rows.Close()

	out := make([]TimelineAssignment, 0)
	for rows.Next() {
		var a TimelineAssignment
		var join time.Time
		var leave, planned *time.Time
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.ProjectName, &a.Status, &a.Percentage, &join, &leave, &planned); err != nil {
			return nil, fmt.Errorf("read the assignments: %w", err)
		}
		a.JoinDate = dayText(join)
		if leave != nil {
			text := dayText(*leave)
			a.LeaveDate = &text
		}
		if planned != nil {
			text := dayText(*planned)
			a.PlannedLeave = &text
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the assignments: %w", err)
	}
	return out, nil
}

// Timeline returns the two halves of the history, or ErrEmployeeNotFound.
func (s *Service) Timeline(ctx context.Context, employeeID int) (*Timeline, error) {
	if err := s.requireEmployee(ctx, employeeID); err != nil {
		return nil, err
	}
	postings, err := s.repo.TimelinePostings(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	assignments, err := s.repo.TimelineAssignments(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	return &Timeline{Postings: postings, Assignments: assignments}, nil
}

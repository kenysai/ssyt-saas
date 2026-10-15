package allocation

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrTransferDateFormat: a date that is not YYYY-MM-DD is the caller's mistake, not the server's.
	ErrTransferDateFormat = errors.New("effective_date and planned_leave must be dates in YYYY-MM-DD format")
	// ErrTransferSameProject: the target is the project the person is already moving from.
	ErrTransferSameProject = errors.New("the target project must be a different project")
	// ErrTransferDate: a transfer needs a day on which the old assignment has already begun and has not yet ended.
	ErrTransferDate = errors.New("effective_date must be after the join date and before the planned leave date")
	// ErrTransferShare: more than the assignment's own share cannot move.
	ErrTransferShare = errors.New("allocation_pct must be between 1 and the assignment's own percentage")
	// ErrAssignmentAlreadyLeft: the assignment ended (or was moved) before this request got to it.
	ErrAssignmentAlreadyLeft = errors.New("employee already left this project")
	// ErrLeaveReasonTooLong: the reason is kept in the change log, whose remarks hold at most 500 characters.
	ErrLeaveReasonTooLong = errors.New("the reason is too long (max 500 characters)")
	// ErrAdjustmentApproved: an adjustment is approved once; the first approver and time stay.
	ErrAdjustmentApproved = errors.New("adjustment already approved")
)

// planTransfer works out how the source assignment's share is split: what moves to the new project and what stays.
// movePct 0 means all of it.
func planTransfer(src *ProjectAssignment, effective time.Time, movePct int) (move, keep int, err error) {
	if src.Status == AssignmentStatusLeft {
		return 0, 0, ErrAssignmentAlreadyLeft
	}
	// On or before the join date the old assignment would cover no day at all: that is a mistake to withdraw, not a move.
	if !effective.After(src.JoinDate) || (src.PlannedLeave != nil && !src.PlannedLeave.After(effective)) {
		return 0, 0, ErrTransferDate
	}
	if movePct == 0 {
		movePct = src.AllocationPct
	}
	if movePct < 1 || movePct > src.AllocationPct {
		return 0, 0, ErrTransferShare
	}
	return movePct, src.AllocationPct - movePct, nil
}

// overlapsEndedError says which assignment, already ended, a new period clashes with.
func (s *Service) overlapsEndedError(ctx context.Context, c *ProjectAssignment) error {
	name := fmt.Sprintf("#%d", c.ProjectID)
	if p, _ := s.repo.GetProjectInfo(ctx, c.ProjectID); p != nil {
		name = p.Name
	}
	end := ""
	if e := assignmentEnd(c); e != nil {
		end = e.Format("2006-01-02")
	}
	return &OverlapsEndedError{Project: name, JoinDate: c.JoinDate.Format("2006-01-02"), EndDate: end}
}

// TransferAssignment moves a person from one project to another from a date, in one step. The new assignment takes
// over the share that moves, so the person's total over those days stays what it was: no rebalancing is needed and
// nothing counts twice. Moving only part of the share leaves the rest on the old project from that date, as a new
// period (the old one ends the day before, so earlier months keep the shares they had).
func (s *Service) TransferAssignment(ctx context.Context, id int, req *TransferRequest, operator string) (*TransferResult, error) {
	src, err := s.repo.GetAssignmentByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if src == nil {
		return nil, errors.New("assignment not found")
	}
	if err := s.requireAssignmentInScope(ctx, src); err != nil {
		return nil, err
	}

	effective, err := time.Parse("2006-01-02", req.EffectiveDate)
	if err != nil {
		return nil, ErrTransferDateFormat
	}
	move, keep, err := planTransfer(src, effective, req.AllocationPct)
	if err != nil {
		return nil, err
	}
	if req.TargetProjectID == src.ProjectID {
		return nil, ErrTransferSameProject
	}
	target, err := s.repo.GetProjectInfo(ctx, req.TargetProjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate project: %w", err)
	}
	if target == nil {
		return nil, errors.New("project not found")
	}

	to := &ProjectAssignment{
		EmployeeID: src.EmployeeID, ProjectID: req.TargetProjectID, Status: AssignmentStatusActive,
		JoinDate: effective, AllocationPct: move, Role: src.Role,
	}
	if req.Role != "" {
		to.Role = &req.Role
	}
	if req.PlannedLeave != "" {
		t, err := time.Parse("2006-01-02", req.PlannedLeave)
		if err != nil {
			return nil, ErrTransferDateFormat
		}
		to.PlannedLeave = &t
	}
	if req.Notes != "" {
		to.Notes = &req.Notes
	}

	// The same checks as joining a project: not already on it, and no clash with an assignment that has ended.
	all, err := s.repo.ListAssignmentsByEmployee(ctx, src.EmployeeID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to list employee assignments: %w", err)
	}
	var ended []*ProjectAssignment
	for _, a := range all {
		if a.Status == AssignmentStatusLeft {
			ended = append(ended, a)
		} else if a.ProjectID == req.TargetProjectID {
			return nil, errors.New("employee already assigned to this project")
		}
	}
	if clash := overlappingAssignments(ended, effective, to.PlannedLeave); len(clash) > 0 {
		return nil, s.overlapsEndedError(ctx, clash[0])
	}

	var remaining *ProjectAssignment
	if keep > 0 {
		remaining = &ProjectAssignment{
			EmployeeID: src.EmployeeID, ProjectID: src.ProjectID, Status: AssignmentStatusActive,
			JoinDate: effective, PlannedLeave: src.PlannedLeave, AllocationPct: keep,
			Role: src.Role, ProjectLevel: src.ProjectLevel, Notes: src.Notes,
		}
	}
	if err := s.repo.TransferAssignment(ctx, src.ID, effective, remaining, to, operator); err != nil {
		return nil, err
	}

	src.Status = AssignmentStatusLeft
	src.LeaveDate = &effective
	employee, _ := s.repo.GetEmployeeInfo(ctx, src.EmployeeID)
	src.Employee, to.Employee = employee, employee
	to.Project = target
	if remaining != nil {
		remaining.Employee = employee
	}
	return &TransferResult{From: src, To: to, Remaining: remaining}, nil
}

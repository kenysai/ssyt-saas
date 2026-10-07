package allocation

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrSharesMismatch: submitted shares do not cover exactly the required assignments.
	ErrSharesMismatch = errors.New("shares must cover exactly the overlapping assignments")
	// ErrSharesRange: a share is outside the allowed percentage range.
	ErrSharesRange = errors.New("allocation_pct out of range")
	// ErrSharesSum: shares do not add up to 100.
	ErrSharesSum = errors.New("allocation percentages must add up to 100")
	// ErrUseRebalance: a lone percentage edit on a parallel assignment would break the 100 total.
	ErrUseRebalance = errors.New("this assignment runs in parallel with others; use the rebalance endpoint to change allocation_pct")
)

// assignmentEnd returns the first day the employee is NOT on the assignment, or nil if open-ended.
func assignmentEnd(a *ProjectAssignment) *time.Time {
	if a.Status == AssignmentStatusLeft && a.LeaveDate != nil {
		return a.LeaveDate
	}
	if a.PlannedLeave != nil {
		return a.PlannedLeave
	}
	return a.LeaveDate
}

// overlappingAssignments returns existing assignments whose half-open interval
// [JoinDate, end) overlaps [joinDate, plannedLeave or +inf).
func overlappingAssignments(existing []*ProjectAssignment, joinDate time.Time, plannedLeave *time.Time) []*ProjectAssignment {
	var result []*ProjectAssignment
	for _, a := range existing {
		end := assignmentEnd(a)
		if end != nil && !end.After(joinDate) {
			continue // already ended on/before the new start
		}
		if plannedLeave != nil && !a.JoinDate.Before(*plannedLeave) {
			continue // starts on/after the new end
		}
		result = append(result, a)
	}
	return result
}

// validateShares checks shares against the required assignment ids. newPct, if non-nil,
// is the percentage of a not-yet-created assignment that is part of the split.
func validateShares(requiredIDs []int, shares []AssignmentShare, newPct *int) error {
	if len(shares) != len(requiredIDs) {
		return ErrSharesMismatch
	}
	required := make(map[int]bool, len(requiredIDs))
	for _, id := range requiredIDs {
		required[id] = true
	}
	seen := make(map[int]bool, len(shares))
	total := 0
	for _, s := range shares {
		if !required[s.AssignmentID] || seen[s.AssignmentID] {
			return ErrSharesMismatch
		}
		seen[s.AssignmentID] = true
		if s.AllocationPct < 1 || s.AllocationPct > 100 {
			return fmt.Errorf("%w: %d%%", ErrSharesRange, s.AllocationPct)
		}
		total += s.AllocationPct
	}
	if newPct != nil {
		max := 100
		if len(requiredIDs) > 0 {
			max = 99
		}
		if *newPct < 1 || *newPct > max {
			return fmt.Errorf("%w: %d%%", ErrSharesRange, *newPct)
		}
		total += *newPct
	}
	if total != 100 {
		return fmt.Errorf("%w: %d%%", ErrSharesSum, total)
	}
	return nil
}

package allocation

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrSharesMismatch: submitted shares do not cover exactly the required assignments.
	ErrSharesMismatch = errors.New("shares must cover exactly the overlapping assignments")
	// ErrWithdrawReasonRequired / ErrWithdrawReasonTooLong: withdrawing an assignment needs a reason on record.
	ErrWithdrawReasonRequired = errors.New("a reason is required to withdraw an assignment")
	ErrWithdrawReasonTooLong  = errors.New("the reason is too long (max 500 characters)")
	// ErrSharesRange: a share is outside the allowed percentage range.
	ErrSharesRange = errors.New("allocation_pct out of range")
	// ErrSharesSum: shares do not add up to 100.
	ErrSharesSum = errors.New("allocation percentages must add up to 100")
	// ErrUseRebalance: a lone percentage edit on a parallel assignment would break the 100 total.
	ErrUseRebalance = errors.New("this assignment runs in parallel with others; use the rebalance endpoint to change allocation_pct")
)

// OverlapsEndedError: the new period shares days with an assignment the person already has that has
// ended. Both would then count for those days, so the month shows more than 100%. Whoever is adding
// the assignment has to settle it first: the earlier assignment was a mistake (withdraw it), or
// the dates are wrong.
type OverlapsEndedError struct {
	Project  string
	JoinDate string
	EndDate  string
}

func (e *OverlapsEndedError) Error() string {
	return fmt.Sprintf("the new period overlaps an assignment that has already ended: %s (%s ~ %s)", e.Project, e.JoinDate, e.EndDate)
}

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

// sharesToSplit says which of the assignments whose share changes from a date on have to be cut in two at that date.
// Percentages only mean something between assignments that run at the same time, so an assignment that was alone
// until `from` can simply take its new share: its earlier days count as the whole 100% either way. One that shared
// those earlier days with another assignment must keep the share it had then, or the split between the two for
// those months would be rewritten; it ends the day before and a new period carries the new share. One that starts on
// or after `from` has no earlier days to protect.
func sharesToSplit(all []*ProjectAssignment, shares []AssignmentShare, from time.Time) map[int]bool {
	byID := make(map[int]*ProjectAssignment, len(all))
	for _, a := range all {
		byID[a.ID] = a
	}
	out := map[int]bool{}
	for _, s := range shares {
		a := byID[s.AssignmentID]
		if a == nil || !a.JoinDate.Before(from) || s.AllocationPct == a.AllocationPct {
			continue
		}
		for _, b := range all {
			if b.ID == a.ID || !b.JoinDate.Before(from) {
				continue
			}
			// b was running at some point before `from`, during a's own earlier days
			if end := assignmentEnd(b); end == nil || end.After(a.JoinDate) {
				out[a.ID] = true
				break
			}
		}
	}
	return out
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

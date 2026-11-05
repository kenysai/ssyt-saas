package allocation

import (
	"sort"
	"time"

	"github.com/dgt-saas/backend/internal/modules/posting"
)

// rawTotalEpsilon absorbs float error when deciding whether an exact total is "100%".
const rawTotalEpsilon = 1e-6

// CalculateMonthlyAllocation calculates allocation percentages for a specific month
// based on join/leave dates and handles natural month splits.
// When an employee leaves a project, remaining projects' allocation is normalized to 100%.
func (s *Service) CalculateMonthlyAllocation(assignments []*ProjectAssignment, month time.Time) []ProjectAllocation {
	allocs, _ := s.calculateMonthly(assignments, nil, month)
	return allocs
}

// calculateMonthly is the month calculation both the app and the records use: it splits the month at every date
// something changed — a project joined or left, a planned leave, and a move between departments — and returns the
// percentages the app has always reported plus the same work per (project, department), which is what the internal
// settlement will charge.
//
// A department boundary only cuts a stretch of days the project percentages already agree on, so the totals are the
// same with and without one: the split says where the time went, not how much of it there was.
func (s *Service) calculateMonthly(assignments []*ProjectAssignment, spans []posting.Span, month time.Time) ([]ProjectAllocation, []fact) {
	// Normalize month to first day
	monthStart := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, -1) // Last day of month
	daysInMonth := monthEnd.Day()

	// Step 1: Collect all time breakpoints (join/leave dates, department changes within the month)
	breakpoints := collectTimeBreakpoints(assignments, spans, monthStart, monthEnd)

	// Step 2: Calculate allocation for each time segment
	// Use float for accumulation to preserve precision, then round at the end
	// Map: projectID -> accumulated percentage (as float for precision)
	projectAccumulator := make(map[int]float64)
	// Map: (projectID, departmentID) -> accumulated percentage, the same days, kept apart by department
	factAccumulator := make(map[factKey]float64)

	for i := 0; i < len(breakpoints)-1; i++ {
		segStart := breakpoints[i]
		segEnd := breakpoints[i+1].AddDate(0, 0, -1) // Segment ends the day before next breakpoint

		// Skip if segment is outside the month
		if segEnd.Before(monthStart) || segStart.After(monthEnd) {
			continue
		}

		// Clamp segment to month boundaries
		if segStart.Before(monthStart) {
			segStart = monthStart
		}
		if segEnd.After(monthEnd) {
			segEnd = monthEnd
		}

		segDays := segEnd.Day() - segStart.Day() + 1
		if segDays <= 0 {
			continue
		}

		// Step 3: Find active assignments in this segment
		activeInSegment := make([]*ProjectAssignment, 0)
		for _, a := range assignments {
			if isAssignmentActiveInDateRange(a, segStart, segEnd) {
				activeInSegment = append(activeInSegment, a)
			}
		}

		if len(activeInSegment) == 0 {
			continue
		}

		// Step 4: Calculate total allocation pct of active assignments
		totalPct := 0
		for _, a := range activeInSegment {
			totalPct += a.AllocationPct
		}

		// Step 5: Distribute segment days proportionally
		// If totalPct < 100%, normalize to 100% (employee is under-allocated)
		// If totalPct > 100%, keep as-is (employee is over-allocated)
		// If totalPct == 100%, use original percentages
		departmentID := primaryDepartmentOn(spans, segStart)
		for _, a := range activeInSegment {
			var effectivePct float64
			if totalPct > 0 {
				// Normalize: if total is less than 100%, scale up to 100%
				// This handles the case where employee left some projects
				if totalPct < 100 {
					effectivePct = float64(a.AllocationPct) * 100.0 / float64(totalPct)
				} else {
					effectivePct = float64(a.AllocationPct)
				}
			} else {
				effectivePct = 0
			}

			// Accumulate: (segment days / total days in month) * effective percentage
			contribution := float64(segDays) * effectivePct / float64(daysInMonth)
			projectAccumulator[a.ProjectID] += contribution
			factAccumulator[factKey{projectID: a.ProjectID, departmentID: departmentID}] += contribution
		}
	}

	// Step 6: Convert accumulator to result with proper rounding
	// First pass: collect all percentages with rounding
	type projectPct struct {
		assignmentID int
		projectID    int
		rawPct       float64 // Keep raw value for adjustment decisions
		roundedPct   int
	}

	projectList := make([]projectPct, 0)
	seenProjects := make(map[int]bool)
	for _, a := range assignments {
		if seenProjects[a.ProjectID] {
			continue
		}
		if pct, ok := projectAccumulator[a.ProjectID]; ok && pct > 0 {
			projectList = append(projectList, projectPct{
				assignmentID: a.ID,
				projectID:    a.ProjectID,
				rawPct:       pct,
				roundedPct:   int(pct + 0.5), // Round to nearest integer
			})
			seenProjects[a.ProjectID] = true
		}
	}

	// Calculate total after rounding
	totalRounded := 0
	rawTotal := 0.0
	for _, p := range projectList {
		totalRounded += p.roundedPct
		rawTotal += p.rawPct
	}

	// Trim rounding drift only: when the exact total is 100% but rounding pushed it
	// to 101%. A genuinely over-allocated employee (exact total above 100%, e.g. two
	// 100% projects after the second join date) must keep its real sum so it shows up
	// as an anomaly instead of being silently cut down.
	if totalRounded > 100 && rawTotal <= 100+rawTotalEpsilon {
		// Find the project with largest fractional part that was rounded up
		maxFrac := -1.0
		maxIdx := -1
		for i, p := range projectList {
			frac := p.rawPct - float64(int(p.rawPct)) // Fractional part
			// This project was rounded up (fractional part >= 0.5)
			if frac >= 0.5 && frac > maxFrac {
				maxFrac = frac
				maxIdx = i
			}
		}
		// Reduce the project that was rounded up the most
		if maxIdx >= 0 {
			projectList[maxIdx].roundedPct -= (totalRounded - 100)
		}
	}

	// Build final result
	result := make([]ProjectAllocation, 0)
	for _, p := range projectList {
		result = append(result, ProjectAllocation{
			AssignmentID: p.assignmentID,
			ProjectID:    p.projectID,
			Percentage:   p.roundedPct,
		})
	}

	return result, sortedFacts(factAccumulator)
}

// factKey is what a month's work is reported against: a project, in the department the person was in at the time.
type factKey struct {
	projectID    int
	departmentID int
}

// fact is one person's share of a month on one project, in one department: a month split by a transfer on the 16th
// is two facts, and their sum is the month's percentage for that project.
type fact struct {
	ProjectID    int
	DepartmentID int // 0 when the day is not covered by a recorded department
	Percentage   float64
}

// sortedFacts turns the accumulator into a stable list (largest project first is the caller's job, not this one's).
func sortedFacts(acc map[factKey]float64) []fact {
	keys := make([]factKey, 0, len(acc))
	for k := range acc {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].projectID != keys[j].projectID {
			return keys[i].projectID < keys[j].projectID
		}
		return keys[i].departmentID < keys[j].departmentID
	})
	facts := make([]fact, 0, len(keys))
	for _, k := range keys {
		if pct := acc[k]; pct > rawTotalEpsilon {
			facts = append(facts, fact{ProjectID: k.projectID, DepartmentID: k.departmentID, Percentage: pct})
		}
	}
	return facts
}

// primaryDepartmentOn is the main department recorded for day, the one a month is reported against. A day before the
// record starts takes the first department on it: the record begins at the hiring date, and the departments before
// that are the ones a person was taken to be in when the records begin, so an older month is not left unnamed.
func primaryDepartmentOn(spans []posting.Span, day time.Time) int {
	for _, sp := range spans {
		if !sp.IsPrimary {
			continue
		}
		if day.Before(sp.From) {
			return sp.DepartmentID
		}
		if sp.To == nil || day.Before(*sp.To) {
			return sp.DepartmentID
		}
	}
	return 0
}

// collectTimeBreakpoints collects all unique dates that mark changes in allocation
// (join dates, leave dates, department changes, and month boundaries)
func collectTimeBreakpoints(assignments []*ProjectAssignment, spans []posting.Span, monthStart, monthEnd time.Time) []time.Time {
	points := make(map[time.Time]bool)

	// Always include month boundaries
	points[monthStart] = true
	points[monthEnd.AddDate(0, 0, 1)] = true // Day after month end (for segment calculation)

	for _, a := range assignments {
		// Include join date if within or before month
		if !a.JoinDate.After(monthEnd) {
			joinInMonth := a.JoinDate
			if joinInMonth.Before(monthStart) {
				joinInMonth = monthStart
			}
			points[joinInMonth] = true
		}

		// Include leave date if within month
		if a.LeaveDate != nil && !a.LeaveDate.Before(monthStart) && !a.LeaveDate.After(monthEnd) {
			points[*a.LeaveDate] = true
		}

		// Include planned leave date if within month
		if a.PlannedLeave != nil && !a.PlannedLeave.Before(monthStart) && !a.PlannedLeave.After(monthEnd) {
			points[*a.PlannedLeave] = true
		}
	}

	// A move between departments cuts the month too: the days before it belong to the department left
	for _, sp := range spans {
		if !sp.IsPrimary {
			continue
		}
		if !sp.From.Before(monthStart) && !sp.From.After(monthEnd) {
			points[sp.From] = true
		}
		if sp.To != nil && !sp.To.Before(monthStart) && !sp.To.After(monthEnd) {
			points[*sp.To] = true
		}
	}

	// Convert to sorted slice
	result := make([]time.Time, 0, len(points))
	for t := range points {
		result = append(result, t)
	}

	// Sort by date
	for i := 0; i < len(result)-1; i++ {
		for j := i + 1; j < len(result); j++ {
			if result[j].Before(result[i]) {
				result[i], result[j] = result[j], result[i]
			}
		}
	}

	return result
}

// isAssignmentActiveInDateRange checks if an assignment is active throughout a date range
func isAssignmentActiveInDateRange(a *ProjectAssignment, start, end time.Time) bool {
	// Check if assignment joined after the range ends
	if a.JoinDate.After(end) {
		return false
	}

	// Check if assignment left before or on the range starts
	// LeaveDate is the first day the employee is NOT on the project
	if a.Status == AssignmentStatusLeft && a.LeaveDate != nil {
		if !a.LeaveDate.After(start) {
			return false
		}
	}

	// Check if planned leave is before or on range starts
	if a.PlannedLeave != nil && !a.PlannedLeave.After(start) {
		return false
	}

	return true
}

// calculateEffectiveDays returns the number of days the assignment is active in the month
func (s *Service) calculateEffectiveDays(a *ProjectAssignment, monthStart, monthEnd time.Time, daysInMonth int) int {
	// Determine effective start date
	effectiveStart := monthStart
	if a.JoinDate.After(monthStart) {
		effectiveStart = a.JoinDate
	}

	// Determine effective end date
	effectiveEnd := monthEnd
	if a.LeaveDate != nil && a.LeaveDate.Before(monthEnd) {
		effectiveEnd = *a.LeaveDate
	} else if a.PlannedLeave != nil && a.PlannedLeave.Before(monthEnd) {
		effectiveEnd = *a.PlannedLeave
	}

	// Calculate days
	if effectiveEnd.Before(effectiveStart) {
		return 0
	}

	// Add 1 because both start and end days are inclusive
	days := effectiveEnd.Day() - effectiveStart.Day() + 1

	// Handle case where join/leave is in different month but overlaps
	if effectiveStart.Month() != effectiveEnd.Month() {
		// Recalculate based on actual dates
		days = 0
		for d := effectiveStart; !d.After(effectiveEnd); d = d.AddDate(0, 0, 1) {
			if d.Month() == monthStart.Month() && d.Year() == monthStart.Year() {
				days++
			}
		}
	}

	return days
}

// CalculateAllocationForDateRange calculates allocation for a date range
func (s *Service) CalculateAllocationForDateRange(a *ProjectAssignment, start, end time.Time) int {
	// Normalize dates
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	end = time.Date(end.Year(), end.Month(), end.Day(), 23, 59, 59, 0, time.UTC)

	// Determine effective start
	effectiveStart := start
	if a.JoinDate.After(start) {
		effectiveStart = a.JoinDate
	}

	// Determine effective end
	effectiveEnd := end
	if a.LeaveDate != nil && a.LeaveDate.Before(end) {
		effectiveEnd = *a.LeaveDate
	}

	// Calculate total days in range
	totalDays := int(end.Sub(start).Hours()/24) + 1

	// Calculate effective days
	if effectiveEnd.Before(effectiveStart) {
		return 0
	}

	effectiveDays := int(effectiveEnd.Sub(effectiveStart).Hours()/24) + 1

	// Calculate percentage
	if totalDays <= 0 {
		return 0
	}

	return (effectiveDays * a.AllocationPct) / totalDays
}

// GetMonthsBetween returns all months between two dates (inclusive)
func GetMonthsBetween(start, end time.Time) []time.Time {
	months := make([]time.Time, 0)

	// Normalize to first day of month
	current := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	endMonth := time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, time.UTC)

	for !current.After(endMonth) {
		months = append(months, current)
		current = current.AddDate(0, 1, 0)
	}

	return months
}

// IsAssignmentActiveInMonth checks if an assignment is active in a given month
func IsAssignmentActiveInMonth(a *ProjectAssignment, month time.Time) bool {
	monthStart := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, -1)

	// Check if assignment starts after this month
	if a.JoinDate.After(monthEnd) {
		return false
	}

	// Check if assignment ended before this month
	if a.Status == AssignmentStatusLeft && a.LeaveDate != nil {
		if a.LeaveDate.Before(monthStart) {
			return false
		}
	}

	return true
}

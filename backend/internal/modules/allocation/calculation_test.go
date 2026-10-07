package allocation

import (
	"testing"
	"time"
)

func TestCalculateMonthlyAllocation_DynamicReallocation(t *testing.T) {
	// Scenario: Employee A in April (30 days)
	// - Project 1: 40% for 4/1-4/10, then 100% for 4/11-4/30 (after project 2 leaves)
	// - Project 2: 60% for 4/1-4/10, left on 4/11
	// Expected:
	// - Project 1: 40% * 10/30 + 100% * 20/30 = 400/300 + 2000/300 = 2400/300 = 80%
	// - Project 2: 60% * 10/30 = 600/300 = 20%

	month := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	joinDate := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	leaveDate := time.Date(2026, 4, 11, 0, 0, 0, 0, time.UTC)

	project1 := &ProjectAssignment{
		ID:            1,
		EmployeeID:    1,
		ProjectID:     100,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 40,
	}

	project2 := &ProjectAssignment{
		ID:            2,
		EmployeeID:    1,
		ProjectID:     200,
		Status:        AssignmentStatusLeft,
		JoinDate:      joinDate,
		LeaveDate:     &leaveDate,
		AllocationPct: 60,
	}

	assignments := []*ProjectAssignment{project1, project2}

	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, month)

	// Find results by project ID
	var p1Pct, p2Pct int
	for _, r := range result {
		if r.ProjectID == 100 {
			p1Pct = r.Percentage
		}
		if r.ProjectID == 200 {
			p2Pct = r.Percentage
		}
	}

	// Expected: Project 1 ≈ 80%, Project 2 ≈ 20%
	// Allow some tolerance due to integer division
	t.Logf("Project 1: %d%%, Project 2: %d%%", p1Pct, p2Pct)

	if p1Pct < 75 || p1Pct > 85 {
		t.Errorf("Project 1 percentage should be around 80%%, got %d%%", p1Pct)
	}
	if p2Pct < 15 || p2Pct > 25 {
		t.Errorf("Project 2 percentage should be around 20%%, got %d%%", p2Pct)
	}

	// Total should be 100%
	total := p1Pct + p2Pct
	if total != 100 {
		t.Errorf("Total should be 100%%, got %d%%", total)
	}
}

func TestCalculateMonthlyAllocation_SingleProjectAllMonth(t *testing.T) {
	// Scenario: Employee on single project for entire month
	// Expected: 100%

	month := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	joinDate := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)

	project1 := &ProjectAssignment{
		ID:            1,
		EmployeeID:    1,
		ProjectID:     100,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 100,
	}

	assignments := []*ProjectAssignment{project1}

	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, month)

	if len(result) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(result))
	}

	if result[0].Percentage != 100 {
		t.Errorf("Expected 100%%, got %d%%", result[0].Percentage)
	}
}

func TestCalculateMonthlyAllocation_TwoProjectsAllMonth(t *testing.T) {
	// Scenario: Employee on two projects for entire month
	// - Project 1: 40%
	// - Project 2: 60%
	// Expected: 40% and 60%

	month := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	joinDate := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)

	project1 := &ProjectAssignment{
		ID:            1,
		EmployeeID:    1,
		ProjectID:     100,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 40,
	}

	project2 := &ProjectAssignment{
		ID:            2,
		EmployeeID:    1,
		ProjectID:     200,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 60,
	}

	assignments := []*ProjectAssignment{project1, project2}

	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, month)

	var p1Pct, p2Pct int
	for _, r := range result {
		if r.ProjectID == 100 {
			p1Pct = r.Percentage
		}
		if r.ProjectID == 200 {
			p2Pct = r.Percentage
		}
	}

	if p1Pct != 40 {
		t.Errorf("Project 1 should be 40%%, got %d%%", p1Pct)
	}
	if p2Pct != 60 {
		t.Errorf("Project 2 should be 60%%, got %d%%", p2Pct)
	}
}

func TestCalculateMonthlyAllocation_JoinMidMonth(t *testing.T) {
	// Scenario: Employee joins project mid-month
	// - Joins on 4/11 with 100% allocation
	// Expected: 20/30 = ~66.67% -> rounds to 67%

	month := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	joinDate := time.Date(2026, 4, 11, 0, 0, 0, 0, time.UTC)

	project1 := &ProjectAssignment{
		ID:            1,
		EmployeeID:    1,
		ProjectID:     100,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 100,
	}

	assignments := []*ProjectAssignment{project1}

	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, month)

	if len(result) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(result))
	}

	// 20 days / 30 days * 100% = 66.67% -> rounds to 67%
	if result[0].Percentage != 67 {
		t.Errorf("Expected 67%%, got %d%%", result[0].Percentage)
	}
}

func TestCalculateMonthlyAllocation_RoundingNotExceed100(t *testing.T) {
	// Scenario: Three projects with percentages that could cause rounding to 101%
	// This tests the fix for the rounding issue where total could exceed 100%
	// Project 1: 33.5% -> rounds to 34%
	// Project 2: 33.5% -> rounds to 34%
	// Project 3: 33.0% -> rounds to 33%
	// Total raw: 100%, but rounded: 34+34+33 = 101%
	// After fix: should adjust to 100%

	month := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	joinDate := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)

	// Create scenario where rounding causes 101%
	// Use mid-month join/leave to create fractional percentages
	project1 := &ProjectAssignment{
		ID:            1,
		EmployeeID:    1,
		ProjectID:     100,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 34, // Will contribute ~34%
	}

	project2 := &ProjectAssignment{
		ID:            2,
		EmployeeID:    1,
		ProjectID:     200,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 33, // Will contribute ~33%
	}

	project3 := &ProjectAssignment{
		ID:            3,
		EmployeeID:    1,
		ProjectID:     300,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 33, // Will contribute ~33%
	}

	assignments := []*ProjectAssignment{project1, project2, project3}

	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, month)

	// Calculate total
	total := 0
	for _, r := range result {
		total += r.Percentage
		t.Logf("Project %d: %d%%", r.ProjectID, r.Percentage)
	}

	t.Logf("Total: %d%%", total)

	// Total should NEVER exceed 100%
	if total > 100 {
		t.Errorf("Total should not exceed 100%%, got %d%%", total)
	}
}

func TestCalculateMonthlyAllocation_ThreeWaySplitRounding(t *testing.T) {
	// Scenario: Employee on three projects with equal split that causes rounding issues
	// Each project: 33.33...% which rounds to 33%
	// Total: 99%, but we normalize to 100%

	month := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	joinDate := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)

	project1 := &ProjectAssignment{
		ID:            1,
		EmployeeID:    1,
		ProjectID:     100,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 33,
	}

	project2 := &ProjectAssignment{
		ID:            2,
		EmployeeID:    1,
		ProjectID:     200,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 33,
	}

	project3 := &ProjectAssignment{
		ID:            3,
		EmployeeID:    1,
		ProjectID:     300,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 34,
	}

	assignments := []*ProjectAssignment{project1, project2, project3}

	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, month)

	// Calculate total
	total := 0
	for _, r := range result {
		total += r.Percentage
	}

	// Total should be exactly 100%
	if total != 100 {
		t.Errorf("Total should be 100%%, got %d%%", total)
	}
}

func allocationTotal(allocs []ProjectAllocation) int {
	total := 0
	for _, a := range allocs {
		total += a.Percentage
	}
	return total
}

// Two 100% projects overlapping for a whole month are genuinely over-allocated:
// the real sum must be reported, not trimmed back to 100%.
func TestCalculateMonthlyAllocation_OverAllocationKeepsRealSum(t *testing.T) {
	assignments := []*ProjectAssignment{
		{ID: 1, ProjectID: 20, Status: AssignmentStatusActive, JoinDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), AllocationPct: 100},
		{ID: 2, ProjectID: 30, Status: AssignmentStatusActive, JoinDate: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), AllocationPct: 100},
	}
	s := &Service{}

	// Before the second project's join date only the first one counts.
	june := s.CalculateMonthlyAllocation(assignments, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	if len(june) != 1 || june[0].ProjectID != 20 || june[0].Percentage != 100 {
		t.Fatalf("June: want only project 20 at 100%%, got %+v", june)
	}

	// From the join date on, the two add up.
	july := s.CalculateMonthlyAllocation(assignments, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC))
	if got := allocationTotal(july); got != 200 {
		t.Fatalf("July: want total 200%%, got %d%% (%+v)", got, july)
	}
	for _, a := range july {
		if a.Percentage != 100 {
			t.Errorf("July: project %d want 100%%, got %d%%", a.ProjectID, a.Percentage)
		}
	}
}

// A second project joined mid-month: the overlap only counts from the join date.
func TestCalculateMonthlyAllocation_OverlapStartsAtJoinDate(t *testing.T) {
	// April has 30 days. Project 1 all month at 100%; project 2 joins 4/11 at 100%.
	// 4/1-4/10: only project 1 -> 100% for 10 days.
	// 4/11-4/30: total 200% -> both kept at 100% for 20 days.
	// Project 1 = 100% of the month; project 2 = 20/30 = 66.67% -> 67%; total 167%.
	assignments := []*ProjectAssignment{
		{ID: 1, ProjectID: 1, Status: AssignmentStatusActive, JoinDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), AllocationPct: 100},
		{ID: 2, ProjectID: 2, Status: AssignmentStatusActive, JoinDate: time.Date(2026, 4, 11, 0, 0, 0, 0, time.UTC), AllocationPct: 100},
	}
	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))

	byProject := map[int]int{}
	for _, a := range result {
		byProject[a.ProjectID] = a.Percentage
	}
	if byProject[1] != 100 || byProject[2] != 67 {
		t.Fatalf("want project 1 = 100%% and project 2 = 67%%, got %+v", byProject)
	}
	if got := allocationTotal(result); got != 167 {
		t.Fatalf("want total 167%%, got %d%%", got)
	}
}

// Rounding drift on an exact 100% total is still trimmed back to 100%.
func TestCalculateMonthlyAllocation_RoundingDriftStillTrimmed(t *testing.T) {
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	assignments := []*ProjectAssignment{
		{ID: 1, ProjectID: 1, Status: AssignmentStatusActive, JoinDate: jan, AllocationPct: 34},
		{ID: 2, ProjectID: 2, Status: AssignmentStatusActive, JoinDate: jan, AllocationPct: 33},
		{ID: 3, ProjectID: 3, Status: AssignmentStatusActive, JoinDate: jan, AllocationPct: 33},
	}
	s := &Service{}
	result := s.CalculateMonthlyAllocation(assignments, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	if got := allocationTotal(result); got != 100 {
		t.Fatalf("want total 100%%, got %d%% (%+v)", got, result)
	}
}

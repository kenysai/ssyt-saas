package allocation

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/modules/posting"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// requireEmployeeInScope hides an employee outside the request's department scope as "not found", the way the
// employee module does, so an id from another department leaks nothing.
func (s *Service) requireEmployeeInScope(ctx context.Context, employeeID int) error {
	ok, err := s.repo.EmployeeInScope(ctx, employeeID)
	if err != nil {
		return fmt.Errorf("failed to check data scope: %w", err)
	}
	if !ok {
		return apperrors.EmployeeNotFound
	}
	return nil
}

// requireAssignmentInScope is the same for an assignment, by whose it is.
func (s *Service) requireAssignmentInScope(ctx context.Context, a *ProjectAssignment) error {
	ok, err := s.repo.EmployeeInScope(ctx, a.EmployeeID)
	if err != nil {
		return fmt.Errorf("failed to check data scope: %w", err)
	}
	if !ok {
		return apperrors.AssignmentNotFound
	}
	return nil
}

// JoinProject assigns an employee to a project
func (s *Service) JoinProject(ctx context.Context, req *CreateAssignmentRequest, createdBy string) (*ProjectAssignment, error) {
	if err := s.requireEmployeeInScope(ctx, req.EmployeeID); err != nil {
		return nil, err
	}
	// Validate employee exists
	employee, err := s.repo.GetEmployeeInfo(ctx, req.EmployeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate employee: %w", err)
	}
	if employee == nil {
		return nil, apperrors.EmployeeNotFound
	}

	// Validate project exists
	project, err := s.repo.GetProjectInfo(ctx, req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate project: %w", err)
	}
	if project == nil {
		return nil, apperrors.ProjectNotFound
	}

	// Check for existing active assignment
	existing, err := s.repo.GetAssignmentByEmployeeProject(ctx, req.EmployeeID, req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing assignment: %w", err)
	}
	if existing != nil && existing.Status != AssignmentStatusLeft {
		return nil, ErrAlreadyAssigned
	}

	// Parse join date
	joinDate, err := time.Parse("2006-01-02", req.JoinDate)
	if err != nil {
		return nil, ErrJoinDateFormat
	}

	assignment := &ProjectAssignment{
		EmployeeID:    req.EmployeeID,
		ProjectID:     req.ProjectID,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: 100,
	}

	if req.Role != "" {
		r := strings.TrimSpace(req.Role)
		if r != "" {
			assignment.Role = &r
		}
	}
	if req.PlannedLeave != "" {
		t, err := time.Parse("2006-01-02", req.PlannedLeave)
		if err != nil {
			return nil, ErrPlannedLeaveFormat
		}
		assignment.PlannedLeave = &t
	}
	if s := strings.TrimSpace(req.ProjectLevel); s != "" {
		assignment.ProjectLevel = &s
	}
	if s := strings.TrimSpace(req.ExternalEmployeeNo); s != "" {
		assignment.ExternalEmployeeNo = &s
	}
	if s := strings.TrimSpace(req.BusinessDomain); s != "" {
		assignment.BusinessDomain = &s
	}
	if s := strings.TrimSpace(req.ClientContact); s != "" {
		assignment.ClientContact = &s
	}
	if s := strings.TrimSpace(req.MentorName); s != "" {
		assignment.MentorName = &s
	}
	if req.Notes != "" {
		assignment.Notes = &req.Notes
	}

	// Assignments that have already ended still count for the days they covered. A new period that
	// shares days with one of them would put the person on two projects at once for those days, with
	// nothing to split the percentage; refuse it and say which one it clashes with.
	all, err := s.repo.ListAssignmentsByEmployee(ctx, req.EmployeeID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to list employee assignments: %w", err)
	}
	var ended, current []*ProjectAssignment
	for _, a := range all {
		if a.Status == AssignmentStatusLeft {
			ended = append(ended, a)
		} else {
			current = append(current, a)
		}
	}
	if clash := overlappingAssignments(ended, joinDate, assignment.PlannedLeave); len(clash) > 0 {
		return nil, s.overlapsEndedError(ctx, clash[0])
	}

	// Parallel-project rule: percentages only matter when intervals overlap.
	overlaps := overlappingAssignments(current, joinDate, assignment.PlannedLeave)
	if len(overlaps) == 0 {
		err = s.repo.CreateAssignment(ctx, assignment, createdBy)
	} else {
		ids := make([]int, len(overlaps))
		for i, o := range overlaps {
			ids[i] = o.ID
		}
		if err := validateShares(ids, req.Rebalance, &req.AllocationPct); err != nil {
			return nil, err
		}
		assignment.AllocationPct = req.AllocationPct
		err = s.repo.JoinWithRebalance(ctx, assignment, req.Rebalance, sharesToSplit(all, req.Rebalance, joinDate), createdBy)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create assignment: %w", err)
	}

	// Load related data
	assignment.Employee = employee
	assignment.Project = project

	return assignment, nil
}

// LeaveProject marks an assignment as left
func (s *Service) LeaveProject(ctx context.Context, assignmentID int, req *LeaveProjectRequest, operator string) (*ProjectAssignment, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, assignmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, apperrors.AssignmentNotFound
	}
	if err := s.requireAssignmentInScope(ctx, assignment); err != nil {
		return nil, err
	}

	if assignment.Status == AssignmentStatusLeft {
		return nil, ErrAssignmentAlreadyLeft
	}

	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > 500 {
		return nil, ErrLeaveReasonTooLong
	}

	// Parse leave date
	leaveDate, err := time.Parse("2006-01-02", req.LeaveDate)
	if err != nil {
		return nil, ErrLeaveDateFormat
	}

	// Validate leave date is after join date
	if leaveDate.Before(assignment.JoinDate) {
		return nil, ErrLeaveBeforeJoin
	}

	err = s.repo.LeaveAssignment(ctx, assignmentID, leaveDate, reason, operator)
	if err != nil {
		return nil, fmt.Errorf("failed to update assignment: %w", err)
	}

	assignment.Status = AssignmentStatusLeft
	assignment.LeaveDate = &leaveDate

	return assignment, nil
}

// GetAssignment retrieves a single assignment
func (s *Service) GetAssignment(ctx context.Context, id int) (*ProjectAssignment, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, apperrors.AssignmentNotFound
	}
	if err := s.requireAssignmentInScope(ctx, assignment); err != nil {
		return nil, err
	}

	// Load related data
	employee, _ := s.repo.GetEmployeeInfo(ctx, assignment.EmployeeID)
	project, _ := s.repo.GetProjectInfo(ctx, assignment.ProjectID)
	assignment.Employee = employee
	assignment.Project = project
	s.populateAssignmentCertifications(ctx, []*ProjectAssignment{assignment})

	return assignment, nil
}

// ListAssignments lists assignments with filtering
func (s *Service) ListAssignments(ctx context.Context, filter *AssignmentFilter) (*AssignmentListResponse, error) {
	assignments, total, err := s.repo.ListAssignments(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list assignments: %w", err)
	}

	// Load related data
	for _, a := range assignments {
		employee, _ := s.repo.GetEmployeeInfo(ctx, a.EmployeeID)
		project, _ := s.repo.GetProjectInfo(ctx, a.ProjectID)
		a.Employee = employee
		a.Project = project
	}
	s.populateAssignmentCertifications(ctx, assignments)

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	return &AssignmentListResponse{
		Items:    assignments,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// populateAssignmentCertifications attaches matching project certifications and client certifications
// from employee_project_certifications and employee_client_certifications to each assignment.
func (s *Service) populateAssignmentCertifications(ctx context.Context, assignments []*ProjectAssignment) {
	if len(assignments) == 0 {
		return
	}
	seen := make(map[int]bool, len(assignments))
	empIDs := make([]int, 0, len(assignments))
	for _, a := range assignments {
		if a != nil && a.EmployeeID > 0 && !seen[a.EmployeeID] {
			seen[a.EmployeeID] = true
			empIDs = append(empIDs, a.EmployeeID)
		}
	}
	if len(empIDs) == 0 {
		return
	}
	projCerts, _ := s.repo.GetCertificationsByEmployees(ctx, empIDs)
	clientCerts, _ := s.repo.GetClientCertificationsByEmployees(ctx, empIDs)

	type empProjKey struct{ empID, projID int }
	type empClientKey struct{ empID, clientID int }
	projMap := make(map[empProjKey][]*EmployeeProjectCertification)
	for _, c := range projCerts {
		k := empProjKey{c.EmployeeID, c.ProjectID}
		projMap[k] = append(projMap[k], c)
	}
	clientMap := make(map[empClientKey][]*EmployeeClientCertification)
	for _, c := range clientCerts {
		k := empClientKey{c.EmployeeID, c.ClientID}
		clientMap[k] = append(clientMap[k], c)
	}

	for _, a := range assignments {
		if a == nil {
			continue
		}
		if pcs := projMap[empProjKey{a.EmployeeID, a.ProjectID}]; len(pcs) > 0 {
			a.ProjectCertifications = pcs
		}
		if a.Project != nil && a.Project.ClientID > 0 {
			if ccs := clientMap[empClientKey{a.EmployeeID, a.Project.ClientID}]; len(ccs) > 0 {
				a.ClientCertifications = ccs
			}
		}
	}
}

func optionalStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

// UpdateAssignment updates assignment details
func (s *Service) UpdateAssignment(ctx context.Context, id int, req *UpdateAssignmentRequest, operator string) (*ProjectAssignment, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, apperrors.AssignmentNotFound
	}
	if err := s.requireAssignmentInScope(ctx, assignment); err != nil {
		return nil, err
	}

	if assignment.Status == AssignmentStatusLeft {
		return nil, ErrLeftImmutable
	}

	if req.Role != nil {
		assignment.Role = optionalStringPtr(req.Role)
	}
	if req.AllocationPct != nil {
		pct := *req.AllocationPct
		if pct < 0 || pct > 100 {
			return nil, ErrAllocationPctRange
		}
		if pct > 0 {
			others, err := s.repo.ListAssignmentsByEmployee(ctx, assignment.EmployeeID, false)
			if err != nil {
				return nil, fmt.Errorf("failed to list employee assignments: %w", err)
			}
			var rest []*ProjectAssignment
			for _, o := range others {
				if o.ID != assignment.ID {
					rest = append(rest, o)
				}
			}
			if len(overlappingAssignments(rest, assignment.JoinDate, assignment.PlannedLeave)) > 0 {
				if pct != assignment.AllocationPct {
					return nil, ErrUseRebalance
				}
			} else {
				assignment.AllocationPct = 100
			}
		}
	}
	if req.PlannedLeave != nil {
		pl := strings.TrimSpace(*req.PlannedLeave)
		if pl == "" {
			assignment.PlannedLeave = nil
		} else {
			t, err := time.Parse("2006-01-02", pl)
			if err != nil {
				return nil, ErrPlannedLeaveFormat
			}
			assignment.PlannedLeave = &t
		}
	}
	if req.ProjectLevel != nil {
		assignment.ProjectLevel = optionalStringPtr(req.ProjectLevel)
	}
	if req.ExternalEmployeeNo != nil {
		assignment.ExternalEmployeeNo = optionalStringPtr(req.ExternalEmployeeNo)
	}
	if req.BusinessDomain != nil {
		assignment.BusinessDomain = optionalStringPtr(req.BusinessDomain)
	}
	if req.ClientContact != nil {
		assignment.ClientContact = optionalStringPtr(req.ClientContact)
	}
	if req.MentorName != nil {
		assignment.MentorName = optionalStringPtr(req.MentorName)
	}
	if req.Notes != nil {
		assignment.Notes = optionalStringPtr(req.Notes)
	}

	err = s.repo.UpdateAssignment(ctx, assignment, operator)
	if err != nil {
		return nil, fmt.Errorf("failed to update assignment: %w", err)
	}

	employee, _ := s.repo.GetEmployeeInfo(ctx, assignment.EmployeeID)
	project, _ := s.repo.GetProjectInfo(ctx, assignment.ProjectID)
	assignment.Employee = employee
	assignment.Project = project
	s.populateAssignmentCertifications(ctx, []*ProjectAssignment{assignment})

	return assignment, nil
}

// currentAssignmentIDs picks the assignments that still count on the business (Beijing) day of the instant
// now: active ones that are not planned to have left by then.
func currentAssignmentIDs(assignments []*ProjectAssignment, now time.Time) []int {
	today := bizdate.Today(now)
	var ids []int
	for _, a := range assignments {
		if a.Status == AssignmentStatusActive && (a.PlannedLeave == nil || a.PlannedLeave.After(today)) {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// RebalanceEmployee redistributes 100% across the employee's running or scheduled assignments.
func (s *Service) RebalanceEmployee(ctx context.Context, req *RebalanceRequest, operator string) ([]*ProjectAssignment, error) {
	if err := s.requireEmployeeInScope(ctx, req.EmployeeID); err != nil {
		return nil, err
	}
	employee, err := s.repo.GetEmployeeInfo(ctx, req.EmployeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate employee: %w", err)
	}
	if employee == nil {
		return nil, apperrors.EmployeeNotFound
	}

	current, err := s.repo.ListAssignmentsByEmployee(ctx, req.EmployeeID, false)
	if err != nil {
		return nil, fmt.Errorf("failed to list employee assignments: %w", err)
	}
	ids := currentAssignmentIDs(current, time.Now())
	if err := validateShares(ids, req.Shares, nil); err != nil {
		return nil, err
	}
	if err := s.repo.RebalanceAssignments(ctx, req.EmployeeID, req.Shares, operator); err != nil {
		return nil, fmt.Errorf("failed to rebalance: %w", err)
	}

	result := make([]*ProjectAssignment, 0, len(ids))
	for _, sh := range req.Shares {
		a, err := s.repo.GetAssignmentByID(ctx, sh.AssignmentID)
		if err != nil {
			return nil, err
		}
		if a == nil {
			continue
		}
		a.Employee = employee
		a.Project, _ = s.repo.GetProjectInfo(ctx, a.ProjectID)
		result = append(result, a)
	}
	return result, nil
}

// WithdrawAssignment takes back an assignment that was a mistake: it counts for no day of any month, as
// if it had never been made, and stays on record with who withdrew it and why. (An assignment that
// really happened and ended is left with LeaveProject instead.) The result says whether the person's
// other assignments over the same days still total 100%.
func (s *Service) WithdrawAssignment(ctx context.Context, id int, reason, by string) (*WithdrawResult, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, ErrWithdrawReasonRequired
	}
	if utf8.RuneCountInString(reason) > 500 {
		return nil, ErrWithdrawReasonTooLong
	}
	assignment, err := s.repo.GetAssignmentByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, apperrors.AssignmentNotFound
	}
	if err := s.requireAssignmentInScope(ctx, assignment); err != nil {
		return nil, err
	}
	done, err := s.repo.WithdrawAssignment(ctx, id, reason, by)
	if err != nil {
		return nil, err
	}
	if !done {
		return nil, apperrors.AssignmentNotFound
	}

	// What is left over the days the withdrawn one covered.
	rest, err := s.repo.ListAssignmentsByEmployee(ctx, assignment.EmployeeID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to list employee assignments: %w", err)
	}
	var running []*ProjectAssignment
	for _, a := range rest {
		if a.Status != AssignmentStatusLeft {
			running = append(running, a)
		}
	}
	res := &WithdrawResult{EmployeeID: assignment.EmployeeID}
	if overlaps := overlappingAssignments(running, assignment.JoinDate, assignmentEnd(assignment)); len(overlaps) > 0 {
		total := 0
		for _, o := range overlaps {
			total += o.AllocationPct
		}
		res.RebalanceNeeded = total != 100
	}
	return res, nil
}

// CreateAdjustment creates an allocation adjustment record
func (s *Service) CreateAdjustment(ctx context.Context, req *CreateAdjustmentRequest, createdBy string) (*AllocationAdjustment, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, req.AssignmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, apperrors.AssignmentNotFound
	}
	if err := s.requireAssignmentInScope(ctx, assignment); err != nil {
		return nil, err
	}

	// Parse month
	month, err := time.Parse("2006-01-02", req.Month)
	if err != nil {
		return nil, ErrAdjustmentMonthFormat
	}
	// Normalize to first day of month
	month = time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)

	// Validate adjusted percentage
	if req.AdjustedPct < 0 || req.AdjustedPct > 100 {
		return nil, ErrAdjustedPctRange
	}

	// Calculate original percentage for this month
	originalPct := assignment.AllocationPct

	adjustment := &AllocationAdjustment{
		AssignmentID: req.AssignmentID,
		EmployeeID:   assignment.EmployeeID,
		ProjectID:    assignment.ProjectID,
		Month:        month,
		OriginalPct:  originalPct,
		AdjustedPct:  req.AdjustedPct,
		Reason:       req.Reason,
		CreatedBy:    createdBy,
		CreatedAt:    time.Now(),
	}

	err = s.repo.CreateAdjustment(ctx, adjustment)
	if err != nil {
		return nil, fmt.Errorf("failed to create adjustment: %w", err)
	}

	return adjustment, nil
}

// ListAdjustments lists adjustments for an employee or month
func (s *Service) ListAdjustments(ctx context.Context, employeeID *int, monthStr string) ([]*AllocationAdjustment, error) {
	var month *time.Time
	if monthStr != "" {
		t, err := time.Parse("2006-01", monthStr)
		if err != nil {
			return nil, ErrMonthFormat
		}
		normalized := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		month = &normalized
	}

	adjustments, err := s.repo.ListAdjustments(ctx, employeeID, month)
	if err != nil {
		return nil, fmt.Errorf("failed to list adjustments: %w", err)
	}

	// Load related data
	for _, adj := range adjustments {
		employee, _ := s.repo.GetEmployeeInfo(ctx, adj.EmployeeID)
		project, _ := s.repo.GetProjectInfo(ctx, adj.ProjectID)
		adj.Employee = employee
		adj.Project = project
	}

	return adjustments, nil
}

// ApproveAdjustment approves an adjustment
func (s *Service) ApproveAdjustment(ctx context.Context, id int, approvedBy *int, operator string) error {
	adj, err := s.repo.GetAdjustmentByID(ctx, id)
	if err != nil {
		return err
	}
	if adj != nil {
		if ok, err := s.repo.EmployeeInScope(ctx, adj.EmployeeID); err != nil {
			return fmt.Errorf("failed to check data scope: %w", err)
		} else if !ok {
			return ErrAdjustmentNotFound
		}
	}
	return s.repo.ApproveAdjustment(ctx, id, approvedBy, operator)
}

// GetEmployeeAllocations gets all allocations for an employee in a specific month
func (s *Service) GetEmployeeAllocations(ctx context.Context, employeeID int, monthStr string) (*MonthlyAllocation, error) {
	month, err := time.Parse("2006-01", monthStr)
	if err != nil {
		return nil, ErrMonthFormat
	}
	if err := s.requireEmployeeInScope(ctx, employeeID); err != nil {
		return nil, err
	}

	employee, err := s.repo.GetEmployeeInfo(ctx, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get employee: %w", err)
	}
	if employee == nil {
		return nil, apperrors.EmployeeNotFound
	}

	// Get all assignments for employee
	assignments, err := s.repo.ListAssignmentsByEmployee(ctx, employeeID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignments: %w", err)
	}

	// Calculate allocations for the month, in the departments the person was in at the time
	spans, err := s.spansFor(ctx, []int{employeeID}, month)
	if err != nil {
		return nil, err
	}
	allocations, _ := s.calculateMonthly(assignments, spans[employeeID], month)

	result := &MonthlyAllocation{
		EmployeeID:   employeeID,
		EmployeeName: employee.Name,
		Month:        month,
		TotalPct:     0,
		Projects:     make([]ProjectAllocationDetail, 0),
	}
	if deptID := primaryDepartmentOn(spans[employeeID], monthEndOf(month)); deptID != 0 {
		result.DepartmentID = deptID
		result.DepartmentName, _ = s.repo.GetDepartmentName(ctx, deptID)
	}

	for _, alloc := range allocations {
		project, _ := s.repo.GetProjectInfo(ctx, alloc.ProjectID)
		detail := ProjectAllocationDetail{
			ProjectID:  alloc.ProjectID,
			Percentage: alloc.Percentage,
		}
		if project != nil {
			detail.ProjectName = project.Name
			detail.ProjectCode = project.Code
		}
		result.Projects = append(result.Projects, detail)
		result.TotalPct += alloc.Percentage
	}

	// The total is reported as calculated: an over-allocated employee shows the real
	// sum (and is flagged invalid) rather than being trimmed to 100%.
	result.IsValid = result.TotalPct == 100

	return result, nil
}

// computeMonth builds one employee's MonthlyAllocation for a month from already-loaded
// assignments. Projects are merged by id, largest share first (ties by project id); the
// real total is kept (over-allocation is an anomaly to surface, not to trim).
func (s *Service) computeMonth(emp *EmployeeInfo, assignments []*ProjectAssignment, spans []posting.Span, month time.Time, lk lookups) *MonthlyAllocation {
	res := &MonthlyAllocation{EmployeeID: emp.ID, EmployeeName: emp.Name, Month: month, Projects: []ProjectAllocationDetail{}}
	// The month is reported against the department it ended in: someone who moved in the middle of it is shown
	// where they were at the end.
	if deptID := primaryDepartmentOn(spans, monthEndOf(month)); deptID != 0 {
		res.DepartmentID = deptID
		res.DepartmentName = lk.department(deptID)
	}
	allocations, _ := s.calculateMonthly(assignments, spans, month)
	if len(allocations) == 0 {
		return res
	}

	projectDetailsMap := make(map[int]ProjectAllocationDetail)
	for _, alloc := range allocations {
		if existing, ok := projectDetailsMap[alloc.ProjectID]; ok {
			existing.Percentage += alloc.Percentage
			projectDetailsMap[alloc.ProjectID] = existing
			continue
		}
		detail := ProjectAllocationDetail{ProjectID: alloc.ProjectID, Percentage: alloc.Percentage}
		if project := lk.project(alloc.ProjectID); project != nil {
			detail.ProjectName = project.Name
			detail.ProjectCode = project.Code
		}
		for _, a := range assignments {
			if a.ProjectID == alloc.ProjectID {
				if a.Role != nil {
					detail.Role = *a.Role
				}
				break
			}
		}
		projectDetailsMap[alloc.ProjectID] = detail
	}

	for _, detail := range projectDetailsMap {
		res.Projects = append(res.Projects, detail)
		res.TotalPct += detail.Percentage
	}
	sort.Slice(res.Projects, func(i, j int) bool {
		if res.Projects[i].Percentage != res.Projects[j].Percentage {
			return res.Projects[i].Percentage > res.Projects[j].Percentage
		}
		return res.Projects[i].ProjectID < res.Projects[j].ProjectID
	})
	res.IsValid = res.TotalPct == 100
	return res
}

// lookups are the per-request name caches a month of allocations reads: a project's name and a department's.
type lookups struct {
	project    func(int) *ProjectInfo
	department func(int) string
}

// projectLookup returns a per-request cached project info lookup.
func (s *Service) projectLookup(ctx context.Context) func(int) *ProjectInfo {
	cache := map[int]*ProjectInfo{}
	return func(id int) *ProjectInfo {
		if p, ok := cache[id]; ok {
			return p
		}
		p, _ := s.repo.GetProjectInfo(ctx, id)
		cache[id] = p
		return p
	}
}

// departmentLookup returns a per-request cached department name lookup.
func (s *Service) departmentLookup(ctx context.Context) func(int) string {
	cache := map[int]string{}
	return func(id int) string {
		if name, ok := cache[id]; ok {
			return name
		}
		name, _ := s.repo.GetDepartmentName(ctx, id)
		cache[id] = name
		return name
	}
}

// spansFor reads the records of where the people were, for the month a caller is reporting. One query for the page.
func (s *Service) spansFor(ctx context.Context, employeeIDs []int, months ...time.Time) (map[int][]posting.Span, error) {
	if len(months) == 0 {
		return map[int][]posting.Span{}, nil
	}
	spans, err := posting.SpansIn(ctx, s.repo.pool, employeeIDs, months[0], months[len(months)-1].AddDate(0, 1, 0))
	if err != nil {
		return nil, fmt.Errorf("failed to read the postings: %w", err)
	}
	return spans, nil
}

// monthStartOf is the first day of the month the time falls in.
func monthStartOf(month time.Time) time.Time {
	return time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// monthEndOf is the last day of the month the time falls in.
func monthEndOf(month time.Time) time.Time {
	return monthStartOf(month).AddDate(0, 1, -1)
}

// perEmployeeMonths loads each employee of the months' assignments once and computes every month they were employed
// in memory, calling fn with the ascending per-month results.
func (s *Service) perEmployeeMonths(ctx context.Context, months []time.Time, fn func(emp *EmployeeInfo, perMonth []*MonthlyAllocation)) (int, error) {
	employees, err := s.repo.ListEmployeesForMonths(ctx, months)
	if err != nil {
		return 0, fmt.Errorf("failed to list employees: %w", err)
	}
	ids := make([]int, 0, len(employees))
	for _, emp := range employees {
		ids = append(ids, emp.ID)
	}
	spans, err := s.spansFor(ctx, ids, months...)
	if err != nil {
		return 0, err
	}
	lk := lookups{project: s.projectLookup(ctx), department: s.departmentLookup(ctx)}
	counted := 0
	for _, emp := range employees {
		empMonths := make([]time.Time, 0, len(months))
		for _, m := range months {
			if employedIn(emp, m) {
				empMonths = append(empMonths, m)
			}
		}
		if len(empMonths) == 0 {
			continue // employed nowhere in the range: omitted entirely
		}
		counted++
		assignments, err := s.repo.ListAssignmentsByEmployee(ctx, emp.ID, true)
		if err != nil {
			continue
		}
		perMonth := make([]*MonthlyAllocation, 0, len(empMonths))
		for _, m := range empMonths {
			perMonth = append(perMonth, s.computeMonth(emp, assignments, spans[emp.ID], m, lk))
		}
		fn(emp, perMonth)
	}
	return counted, nil
}

// GetStatusOn is what each employee holds on one day (see HeldOn and EmployedOn): the raw total, not normalised. The
// dashboard's three states and the allocation page's ?state= filter both count from this list.
func (s *Service) GetStatusOn(ctx context.Context, day time.Time) ([]EmployeeStatus, error) {
	statuses, err := s.repo.ListStatusOn(ctx, day)
	if err != nil {
		return nil, fmt.Errorf("failed to get the status of the day: %w", err)
	}
	return statuses, nil
}

// todayStates is where each employee stands today, for a range that includes today; nil when it does not, since the
// page only filters rows by a state that is true of the day it is showing. Its rows are project resources, exactly the
// people the dashboard counts, so a state here always names a counted person.
func (s *Service) todayStates(ctx context.Context, months []time.Time) (map[int]AllocationState, error) {
	today := bizdate.Today(time.Now())
	if len(months) == 0 || today.Before(monthStartOf(months[0])) || today.After(monthEndOf(months[len(months)-1])) {
		return nil, nil
	}
	statuses, err := s.GetStatusOn(ctx, today)
	if err != nil {
		return nil, err
	}
	states := make(map[int]AllocationState, len(statuses))
	for _, st := range statuses {
		states[st.EmployeeID] = st.State()
	}
	return states, nil
}

// GetMonthlyAllocations gets all employees' allocations for a month or a period
// (aggregated per employee, see aggregateMonthly).
func (s *Service) GetMonthlyAllocations(ctx context.Context, months []time.Time) ([]*MonthlyAllocation, error) {
	result := make([]*MonthlyAllocation, 0)
	_, err := s.perEmployeeMonths(ctx, months, func(emp *EmployeeInfo, perMonth []*MonthlyAllocation) {
		result = append(result, aggregateMonthly(perMonth))
	})
	if err != nil {
		return nil, err
	}
	// The dashboard links here with ?state=, so each row carries the state the dashboard counted; a person who is not
	// employed today has none and is in no state's list.
	states, err := s.todayStates(ctx, months)
	if err != nil {
		return nil, err
	}
	for _, row := range result {
		row.TodayState = states[row.EmployeeID]
	}
	return result, nil
}

// ValidateMonthlyAllocations validates all employees' allocations for a month or period.
func (s *Service) ValidateMonthlyAllocations(ctx context.Context, months []time.Time) (*AllocationValidationResult, error) {
	result := &AllocationValidationResult{Month: months[0], Issues: make([]AllocationIssue, 0)}
	total, err := s.perEmployeeMonths(ctx, months, func(emp *EmployeeInfo, perMonth []*MonthlyAllocation) {
		if issue := aggregateIssue(perMonth); issue != nil {
			result.Issues = append(result.Issues, *issue)
			result.InvalidCount++
		} else {
			result.ValidCount++
		}
	})
	if err != nil {
		return nil, err
	}
	result.TotalEmployees = total
	return result, nil
}

// GetProjectAllocations gets all employee allocations for a project in a given month
func (s *Service) GetProjectAllocations(ctx context.Context, projectID int, monthStr string) ([]*MonthlyAllocation, error) {
	month, err := time.Parse("2006-01", monthStr)
	if err != nil {
		return nil, ErrMonthFormat
	}

	assignments, err := s.repo.ListAssignmentsByProject(ctx, projectID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to get project assignments: %w", err)
	}

	allocations := make([]*MonthlyAllocation, 0)
	for _, assignment := range assignments {
		empAssignments, err := s.repo.ListAssignmentsByEmployee(ctx, assignment.EmployeeID, true)
		if err != nil {
			continue
		}

		empAllocations := s.CalculateMonthlyAllocation(empAssignments, month)
		totalPct := 0
		for _, a := range empAllocations {
			totalPct += a.Percentage
		}

		// Convert ProjectAllocation to ProjectAllocationDetail
		projectDetails := make([]ProjectAllocationDetail, 0, len(empAllocations))
		for _, a := range empAllocations {
			projectDetails = append(projectDetails, ProjectAllocationDetail{
				ProjectID:  a.ProjectID,
				Percentage: a.Percentage,
			})
		}

		allocations = append(allocations, &MonthlyAllocation{
			EmployeeID:   assignment.EmployeeID,
			Month:        month,
			Projects:     projectDetails,
			TotalPct:     totalPct,
		})
	}

	return allocations, nil
}

// GetUnallocatedEmployees gets employees who are not fully allocated for a month
func (s *Service) GetUnallocatedEmployees(ctx context.Context, monthStr string) ([]*EmployeeInfo, error) {
	month, err := time.Parse("2006-01", monthStr)
	if err != nil {
		return nil, ErrMonthFormat
	}

	employees, err := s.repo.ListEmployeesForMonths(ctx, []time.Time{month})
	if err != nil {
		return nil, fmt.Errorf("failed to list employees: %w", err)
	}

	unallocated := make([]*EmployeeInfo, 0)
	for _, emp := range employees {
		assignments, err := s.repo.ListAssignmentsByEmployee(ctx, emp.ID, true)
		if err != nil {
			continue
		}

		allocations := s.CalculateMonthlyAllocation(assignments, month)
		totalPct := 0
		for _, a := range allocations {
			totalPct += a.Percentage
		}

		if totalPct < 100 {
			unallocated = append(unallocated, emp)
		}
	}

	return unallocated, nil
}

// RecalculateMonthlyAllocations recalculates all monthly allocations for the given months
func (s *Service) RecalculateMonthlyAllocations(ctx context.Context, months []time.Time) error {
	// This is a no-op for now as allocations are calculated on-the-fly
	// In the future, this could pre-compute and cache allocations
	return nil
}

// Certification operations

// CreateCertification creates a certification record for an employee in a project
func (s *Service) CreateCertification(ctx context.Context, req *CreateCertificationRequest) (*EmployeeProjectCertification, error) {
	// Validate employee exists
	employee, err := s.repo.GetEmployeeInfo(ctx, req.EmployeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate employee: %w", err)
	}
	if employee == nil {
		return nil, apperrors.EmployeeNotFound
	}

	// Validate project exists
	project, err := s.repo.GetProjectInfo(ctx, req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate project: %w", err)
	}
	if project == nil {
		return nil, apperrors.ProjectNotFound
	}

	// Parse certified_at
	certifiedAt, err := time.Parse("2006-01-02", req.CertifiedAt)
	if err != nil {
		return nil, ErrCertifiedAtFormat
	}

	cert := &EmployeeProjectCertification{
		EmployeeID:  req.EmployeeID,
		ProjectID:   req.ProjectID,
		Level:       req.Level,
		CertifiedAt: certifiedAt,
	}

	if req.Notes != "" {
		cert.Notes = &req.Notes
	}

	err = s.repo.CreateCertification(ctx, cert)
	if err != nil {
		return nil, fmt.Errorf("failed to create certification: %w", err)
	}

	return cert, nil
}

// GetCertificationsByEmployee gets all certifications for an employee
func (s *Service) GetCertificationsByEmployee(ctx context.Context, employeeID int) ([]*EmployeeProjectCertification, error) {
	return s.repo.GetCertificationsByEmployee(ctx, employeeID)
}

// GetCertificationsByProject gets all certifications for a project
func (s *Service) GetCertificationsByProject(ctx context.Context, projectID int) ([]*EmployeeProjectCertification, error) {
	return s.repo.GetCertificationsByProject(ctx, projectID)
}

// DeleteCertification deletes a certification record
func (s *Service) DeleteCertification(ctx context.Context, id int) error {
	return s.repo.DeleteCertification(ctx, id)
}

// Client Certification operations

// CreateClientCertification creates a client certification record for an employee
func (s *Service) CreateClientCertification(ctx context.Context, req *CreateClientCertificationRequest) (*EmployeeClientCertification, error) {
	// Validate employee exists
	employee, err := s.repo.GetEmployeeInfo(ctx, req.EmployeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate employee: %w", err)
	}
	if employee == nil {
		return nil, apperrors.EmployeeNotFound
	}

	// Validate client exists
	client, err := s.repo.GetClientInfo(ctx, req.ClientID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate client: %w", err)
	}
	if client == nil {
		return nil, apperrors.ClientNotFound
	}

	// Parse certified_at
	certifiedAt, err := time.Parse("2006-01-02", req.CertifiedAt)
	if err != nil {
		return nil, ErrCertifiedAtFormat
	}

	cert := &EmployeeClientCertification{
		EmployeeID:  req.EmployeeID,
		ClientID:    req.ClientID,
		Level:       req.Level,
		CertifiedAt: certifiedAt,
	}

	if req.Notes != "" {
		cert.Notes = &req.Notes
	}

	err = s.repo.CreateClientCertification(ctx, cert)
	if err != nil {
		return nil, fmt.Errorf("failed to create client certification: %w", err)
	}

	return cert, nil
}

// GetClientCertificationsByEmployee gets all client certifications for an employee
func (s *Service) GetClientCertificationsByEmployee(ctx context.Context, employeeID int) ([]*EmployeeClientCertification, error) {
	return s.repo.GetClientCertificationsByEmployee(ctx, employeeID)
}

// GetClientCertificationsByClient gets all certifications for a client
func (s *Service) GetClientCertificationsByClient(ctx context.Context, clientID int) ([]*EmployeeClientCertification, error) {
	return s.repo.GetClientCertificationsByClient(ctx, clientID)
}

// GetClientCertificationByID gets a client certification by ID
func (s *Service) GetClientCertificationByID(ctx context.Context, id int) (*EmployeeClientCertification, error) {
	return s.repo.GetClientCertificationByID(ctx, id)
}

// UpdateClientCertification updates a client certification
func (s *Service) UpdateClientCertification(ctx context.Context, id int, req *UpdateCertificationRequest) (*EmployeeClientCertification, error) {
	cert, err := s.repo.GetClientCertificationByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get client certification: %w", err)
	}

	if req.Level != "" {
		cert.Level = req.Level
	}

	if req.CertifiedAt != "" {
		certifiedAt, err := time.Parse("2006-01-02", req.CertifiedAt)
		if err != nil {
			return nil, ErrCertifiedAtFormat
		}
		cert.CertifiedAt = certifiedAt
	}

	if req.Notes != "" {
		cert.Notes = &req.Notes
	}

	err = s.repo.UpdateClientCertification(ctx, id, cert.Level, cert.CertifiedAt, cert.Notes)
	if err != nil {
		return nil, fmt.Errorf("failed to update client certification: %w", err)
	}

	return cert, nil
}

// DeleteClientCertification deletes a client certification record
func (s *Service) DeleteClientCertification(ctx context.Context, id int) error {
	return s.repo.DeleteClientCertification(ctx, id)
}

// GetCertificationsOfEmployees gets the client and project certifications of several employees in one go, for the
// screens that list many people with theirs (one request instead of one per person).
func (s *Service) GetCertificationsOfEmployees(ctx context.Context, employeeIDs []int) (*EmployeeAllCertifications, error) {
	out := &EmployeeAllCertifications{ClientCertifications: []*EmployeeClientCertification{}, ProjectCertifications: []*EmployeeProjectCertification{}}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	clientCerts, err := s.repo.GetClientCertificationsByEmployees(ctx, employeeIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get client certifications: %w", err)
	}
	projectCerts, err := s.repo.GetCertificationsByEmployees(ctx, employeeIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get project certifications: %w", err)
	}
	out.ClientCertifications, out.ProjectCertifications = clientCerts, projectCerts
	return out, nil
}

// GetEmployeeAllCertifications gets all certifications (client + project) for an employee
func (s *Service) GetEmployeeAllCertifications(ctx context.Context, employeeID int) (*EmployeeAllCertifications, error) {
	clientCerts, err := s.repo.GetClientCertificationsByEmployee(ctx, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get client certifications: %w", err)
	}

	projectCerts, err := s.repo.GetCertificationsByEmployee(ctx, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project certifications: %w", err)
	}

	// 按客户分组
	clientCertByClient := make(map[int][]*EmployeeClientCertification)
	for _, cert := range clientCerts {
		clientCertByClient[cert.ClientID] = append(clientCertByClient[cert.ClientID], cert)
	}

	// 按项目分组
	projectCertByProject := make(map[int][]*EmployeeProjectCertification)
	for _, cert := range projectCerts {
		projectCertByProject[cert.ProjectID] = append(projectCertByProject[cert.ProjectID], cert)
	}

	return &EmployeeAllCertifications{
		ClientCertifications:             clientCerts,
		ProjectCertifications:            projectCerts,
		ClientCertificationsByClient:     clientCertByClient,
		ProjectCertificationsByProject:   projectCertByProject,
	}, nil
}

// Tracking Note operations

func normalizeTrackingCategory(cat string) string {
	switch strings.TrimSpace(cat) {
	case "cert", "billing", "transfer", "onboarding", "general":
		return strings.TrimSpace(cat)
	default:
		return "general"
	}
}

func (s *Service) ListTrackingNotes(ctx context.Context, filter *TrackingNoteFilter) ([]*AssignmentTrackingNote, error) {
	if filter.EmployeeID == nil && filter.ProjectID == nil && filter.AssignmentID == nil {
		return nil, ErrTrackingNoteFilterRequired
	}
	if filter.EmployeeID != nil {
		if err := s.requireEmployeeInScope(ctx, *filter.EmployeeID); err != nil {
			return nil, err
		}
	}
	if filter.AssignmentID != nil {
		a, err := s.repo.GetAssignmentByID(ctx, *filter.AssignmentID)
		if err != nil {
			return nil, err
		}
		if a == nil {
			return nil, apperrors.AssignmentNotFound
		}
		if err := s.requireAssignmentInScope(ctx, a); err != nil {
			return nil, err
		}
	}
	return s.repo.ListTrackingNotes(ctx, filter)
}

func (s *Service) CreateTrackingNote(ctx context.Context, req *CreateTrackingNoteRequest, operator string) (*AssignmentTrackingNote, error) {
	if req.EmployeeID <= 0 {
		return nil, apperrors.Required("employee_id")
	}
	if err := s.requireEmployeeInScope(ctx, req.EmployeeID); err != nil {
		return nil, err
	}
	emp, err := s.repo.GetEmployeeInfo(ctx, req.EmployeeID)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, apperrors.EmployeeNotFound
	}

	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, ErrTrackingNoteContentRequired
	}
	if utf8.RuneCountInString(content) > 2000 {
		return nil, ErrTrackingNoteContentTooLong
	}

	eventDate := bizdate.Today(time.Now())
	if strings.TrimSpace(req.EventDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(req.EventDate))
		if err != nil {
			return nil, ErrTrackingNoteDateFormat
		}
		eventDate = t
	}

	var projName *string
	if req.AssignmentID != nil && *req.AssignmentID > 0 {
		a, err := s.repo.GetAssignmentByID(ctx, *req.AssignmentID)
		if err != nil {
			return nil, err
		}
		if a == nil || a.EmployeeID != req.EmployeeID {
			return nil, apperrors.AssignmentNotFound
		}
		if req.ProjectID == nil {
			pid := a.ProjectID
			req.ProjectID = &pid
		}
	}
	if req.ProjectID != nil && *req.ProjectID > 0 {
		p, err := s.repo.GetProjectInfo(ctx, *req.ProjectID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, apperrors.ProjectNotFound
		}
		projName = &p.Name
	}

	note := &AssignmentTrackingNote{
		EmployeeID:   req.EmployeeID,
		ProjectID:    req.ProjectID,
		AssignmentID: req.AssignmentID,
		Category:     normalizeTrackingCategory(req.Category),
		Content:      content,
		IsPinned:     req.IsPinned,
		CreatedBy:    operator,
		UpdatedBy:    operator,
		EmployeeName: emp.Name,
		EmployeeNo:   emp.EmployeeNo,
		ProjectName:  projName,
	}

	if err := s.repo.CreateTrackingNote(ctx, note, eventDate); err != nil {
		return nil, err
	}
	return note, nil
}

func (s *Service) UpdateTrackingNote(ctx context.Context, id int, req *UpdateTrackingNoteRequest, operator string) (*AssignmentTrackingNote, error) {
	note, err := s.repo.GetTrackingNoteByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if note == nil {
		return nil, ErrTrackingNoteNotFound
	}
	if err := s.requireEmployeeInScope(ctx, note.EmployeeID); err != nil {
		return nil, ErrTrackingNoteNotFound
	}

	eventDate, err := time.Parse("2006-01-02", note.EventDate)
	if err != nil {
		eventDate = bizdate.Today(time.Now())
	}

	if req.Category != nil {
		note.Category = normalizeTrackingCategory(*req.Category)
	}
	if req.EventDate != nil && strings.TrimSpace(*req.EventDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.EventDate))
		if err != nil {
			return nil, ErrTrackingNoteDateFormat
		}
		eventDate = t
	}
	if req.Content != nil {
		content := strings.TrimSpace(*req.Content)
		if content == "" {
			return nil, ErrTrackingNoteContentRequired
		}
		if utf8.RuneCountInString(content) > 2000 {
			return nil, ErrTrackingNoteContentTooLong
		}
		note.Content = content
	}
	if req.IsPinned != nil {
		note.IsPinned = *req.IsPinned
	}
	note.UpdatedBy = operator

	if err := s.repo.UpdateTrackingNote(ctx, note, eventDate); err != nil {
		return nil, err
	}
	return note, nil
}

func (s *Service) DeleteTrackingNote(ctx context.Context, id int, operator string) error {
	note, err := s.repo.GetTrackingNoteByID(ctx, id)
	if err != nil {
		return err
	}
	if note == nil {
		return ErrTrackingNoteNotFound
	}
	if err := s.requireEmployeeInScope(ctx, note.EmployeeID); err != nil {
		return ErrTrackingNoteNotFound
	}
	return s.repo.DeleteTrackingNote(ctx, id, operator)
}

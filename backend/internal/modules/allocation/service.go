package allocation

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// JoinProject assigns an employee to a project
func (s *Service) JoinProject(ctx context.Context, req *CreateAssignmentRequest, createdBy string) (*ProjectAssignment, error) {
	// Validate employee exists
	employee, err := s.repo.GetEmployeeInfo(ctx, req.EmployeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate employee: %w", err)
	}
	if employee == nil {
		return nil, errors.New("employee not found")
	}

	// Validate project exists
	project, err := s.repo.GetProjectInfo(ctx, req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate project: %w", err)
	}
	if project == nil {
		return nil, errors.New("project not found")
	}

	// Check for existing active assignment
	existing, err := s.repo.GetAssignmentByEmployeeProject(ctx, req.EmployeeID, req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing assignment: %w", err)
	}
	if existing != nil && existing.Status != AssignmentStatusLeft {
		return nil, errors.New("employee already assigned to this project")
	}

	// Parse join date
	joinDate, err := time.Parse("2006-01-02", req.JoinDate)
	if err != nil {
		return nil, fmt.Errorf("invalid join_date format: %w", err)
	}

	// Validate allocation percentage
	if req.AllocationPct < 0 || req.AllocationPct > 100 {
		return nil, errors.New("allocation_pct must be between 0 and 100")
	}

	assignment := &ProjectAssignment{
		EmployeeID:    req.EmployeeID,
		ProjectID:     req.ProjectID,
		Status:        AssignmentStatusActive,
		JoinDate:      joinDate,
		AllocationPct: req.AllocationPct,
	}

	if req.Role != "" {
		assignment.Role = &req.Role
	}
	if req.PlannedLeave != "" {
		t, err := time.Parse("2006-01-02", req.PlannedLeave)
		if err != nil {
			return nil, fmt.Errorf("invalid planned_leave format: %w", err)
		}
		assignment.PlannedLeave = &t
	}
	if req.Notes != "" {
		assignment.Notes = &req.Notes
	}

	err = s.repo.CreateAssignment(ctx, assignment)
	if err != nil {
		return nil, fmt.Errorf("failed to create assignment: %w", err)
	}

	// Load related data
	assignment.Employee = employee
	assignment.Project = project

	return assignment, nil
}

// LeaveProject marks an assignment as left
func (s *Service) LeaveProject(ctx context.Context, assignmentID int, req *LeaveProjectRequest) (*ProjectAssignment, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, assignmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, errors.New("assignment not found")
	}

	if assignment.Status == AssignmentStatusLeft {
		return nil, errors.New("employee already left this project")
	}

	// Parse leave date
	leaveDate, err := time.Parse("2006-01-02", req.LeaveDate)
	if err != nil {
		return nil, fmt.Errorf("invalid leave_date format: %w", err)
	}

	// Validate leave date is after join date
	if leaveDate.Before(assignment.JoinDate) {
		return nil, errors.New("leave_date must be after join_date")
	}

	err = s.repo.UpdateAssignmentStatus(ctx, assignmentID, AssignmentStatusLeft, &leaveDate)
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
		return nil, errors.New("assignment not found")
	}

	// Load related data
	employee, _ := s.repo.GetEmployeeInfo(ctx, assignment.EmployeeID)
	project, _ := s.repo.GetProjectInfo(ctx, assignment.ProjectID)
	assignment.Employee = employee
	assignment.Project = project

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

// UpdateAssignment updates assignment details
func (s *Service) UpdateAssignment(ctx context.Context, id int, req *UpdateAssignmentRequest) (*ProjectAssignment, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, errors.New("assignment not found")
	}

	if assignment.Status == AssignmentStatusLeft {
		return nil, errors.New("cannot update left assignment")
	}

	if req.Role != "" {
		assignment.Role = &req.Role
	}
	if req.AllocationPct > 0 {
		if req.AllocationPct > 100 {
			return nil, errors.New("allocation_pct must be between 0 and 100")
		}
		assignment.AllocationPct = req.AllocationPct
	}
	if req.PlannedLeave != "" {
		t, err := time.Parse("2006-01-02", req.PlannedLeave)
		if err != nil {
			return nil, fmt.Errorf("invalid planned_leave format: %w", err)
		}
		assignment.PlannedLeave = &t
	}
	if req.ProjectLevel != "" {
		assignment.ProjectLevel = &req.ProjectLevel
	}
	if req.Notes != "" {
		assignment.Notes = &req.Notes
	}

	err = s.repo.UpdateAssignment(ctx, assignment)
	if err != nil {
		return nil, fmt.Errorf("failed to update assignment: %w", err)
	}

	return assignment, nil
}

// DeleteAssignment soft deletes an assignment
func (s *Service) DeleteAssignment(ctx context.Context, id int) error {
	return s.repo.DeleteAssignment(ctx, id)
}

// CreateAdjustment creates an allocation adjustment record
func (s *Service) CreateAdjustment(ctx context.Context, req *CreateAdjustmentRequest, createdBy string) (*AllocationAdjustment, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, req.AssignmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	if assignment == nil {
		return nil, errors.New("assignment not found")
	}

	// Parse month
	month, err := time.Parse("2006-01-02", req.Month)
	if err != nil {
		return nil, fmt.Errorf("invalid month format: %w", err)
	}
	// Normalize to first day of month
	month = time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)

	// Validate adjusted percentage
	if req.AdjustedPct < 0 || req.AdjustedPct > 100 {
		return nil, errors.New("adjusted_pct must be between 0 and 100")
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
			return nil, fmt.Errorf("invalid month format: %w", err)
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
func (s *Service) ApproveAdjustment(ctx context.Context, id int, approvedBy int) error {
	return s.repo.ApproveAdjustment(ctx, id, approvedBy)
}

// GetEmployeeAllocations gets all allocations for an employee in a specific month
func (s *Service) GetEmployeeAllocations(ctx context.Context, employeeID int, monthStr string) (*MonthlyAllocation, error) {
	month, err := time.Parse("2006-01", monthStr)
	if err != nil {
		return nil, fmt.Errorf("invalid month format: %w", err)
	}

	employee, err := s.repo.GetEmployeeInfo(ctx, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get employee: %w", err)
	}
	if employee == nil {
		return nil, errors.New("employee not found")
	}

	// Get all assignments for employee
	assignments, err := s.repo.ListAssignmentsByEmployee(ctx, employeeID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignments: %w", err)
	}

	// Calculate allocations for the month
	allocations := s.CalculateMonthlyAllocation(assignments, month)

	result := &MonthlyAllocation{
		EmployeeID:   employeeID,
		EmployeeName: employee.Name,
		Month:        month,
		TotalPct:     0,
		Projects:     make([]ProjectAllocationDetail, 0),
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

	// Ensure total does not exceed 100%
	if result.TotalPct > 100 {
		// Reduce from the largest project
		maxIdx := 0
		for i := range result.Projects {
			if result.Projects[i].Percentage > result.Projects[maxIdx].Percentage {
				maxIdx = i
			}
		}
		result.Projects[maxIdx].Percentage -= (result.TotalPct - 100)
		result.TotalPct = 100
	}

	result.IsValid = result.TotalPct == 100

	return result, nil
}

// GetMonthlyAllocations gets all employees' allocations for a specific month
func (s *Service) GetMonthlyAllocations(ctx context.Context, monthStr string) ([]*MonthlyAllocation, error) {
	month, err := time.Parse("2006-01", monthStr)
	if err != nil {
		return nil, fmt.Errorf("invalid month format: %w", err)
	}

	employees, err := s.repo.ListActiveEmployees(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list employees: %w", err)
	}

	result := make([]*MonthlyAllocation, 0, len(employees))
	for _, emp := range employees {
		assignments, err := s.repo.ListAssignmentsByEmployee(ctx, emp.ID, true)
		if err != nil {
			continue
		}

		allocations := s.CalculateMonthlyAllocation(assignments, month)
		if len(allocations) == 0 {
			// Employee has no allocations for this month
			result = append(result, &MonthlyAllocation{
				EmployeeID:   emp.ID,
				EmployeeName: emp.Name,
				Month:        month,
				TotalPct:     0,
				IsValid:      false,
				Projects:     []ProjectAllocationDetail{},
			})
			continue
		}

		totalPct := 0
		projectDetailsMap := make(map[int]ProjectAllocationDetail)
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
			// Find role from assignment
			for _, a := range assignments {
				if a.ProjectID == alloc.ProjectID {
					if a.Role != nil {
						detail.Role = *a.Role
					}
					break
				}
			}
			// Merge by project_id to avoid duplicates
			if existing, ok := projectDetailsMap[alloc.ProjectID]; ok {
				existing.Percentage += alloc.Percentage
				projectDetailsMap[alloc.ProjectID] = existing
			} else {
				projectDetailsMap[alloc.ProjectID] = detail
			}
		}

		// Convert map to slice
		projectDetails := make([]ProjectAllocationDetail, 0, len(projectDetailsMap))
		for _, detail := range projectDetailsMap {
			projectDetails = append(projectDetails, detail)
			totalPct += detail.Percentage
		}

		// Ensure total does not exceed 100% (safety check for rounding issues)
		if totalPct > 100 {
			// Reduce from the largest project
			maxIdx := 0
			for i := range projectDetails {
				if projectDetails[i].Percentage > projectDetails[maxIdx].Percentage {
					maxIdx = i
				}
			}
			projectDetails[maxIdx].Percentage -= (totalPct - 100)
			totalPct = 100
		}

		result = append(result, &MonthlyAllocation{
			EmployeeID:   emp.ID,
			EmployeeName: emp.Name,
			Month:        month,
			TotalPct:     totalPct,
			IsValid:      totalPct == 100,
			Projects:     projectDetails,
		})
	}

	return result, nil
}

// ValidateMonthlyAllocations validates all employees' allocations for a month
func (s *Service) ValidateMonthlyAllocations(ctx context.Context, monthStr string) (*AllocationValidationResult, error) {
	month, err := time.Parse("2006-01", monthStr)
	if err != nil {
		return nil, fmt.Errorf("invalid month format: %w", err)
	}

	employees, err := s.repo.ListActiveEmployees(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list employees: %w", err)
	}

	result := &AllocationValidationResult{
		Month:          month,
		TotalEmployees: len(employees),
		Issues:         make([]AllocationIssue, 0),
	}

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

		if totalPct != 100 {
			issue := AllocationIssue{
				EmployeeID:   emp.ID,
				EmployeeName: emp.Name,
				TotalPct:     totalPct,
			}
			if totalPct > 100 {
				issue.IssueType = "over_allocated"
				issue.Message = fmt.Sprintf("Over-allocated: %d%% (exceeds 100%%)", totalPct)
			} else {
				issue.IssueType = "under_allocated"
				issue.Message = fmt.Sprintf("Under-allocated: %d%% (below 100%%)", totalPct)
			}
			result.Issues = append(result.Issues, issue)
			result.InvalidCount++
		} else {
			result.ValidCount++
		}
	}

	return result, nil
}

// GetProjectAllocations gets all employee allocations for a project in a given month
func (s *Service) GetProjectAllocations(ctx context.Context, projectID int, monthStr string) ([]*MonthlyAllocation, error) {
	month, err := time.Parse("2006-01", monthStr)
	if err != nil {
		return nil, fmt.Errorf("invalid month format: %w", err)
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
		return nil, fmt.Errorf("invalid month format: %w", err)
	}

	employees, err := s.repo.ListActiveEmployees(ctx)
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

// RecalculateMonthlyAllocations recalculates all monthly allocations for a given month
func (s *Service) RecalculateMonthlyAllocations(ctx context.Context, monthStr string) error {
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
		return nil, errors.New("employee not found")
	}

	// Validate project exists
	project, err := s.repo.GetProjectInfo(ctx, req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate project: %w", err)
	}
	if project == nil {
		return nil, errors.New("project not found")
	}

	// Parse certified_at
	certifiedAt, err := time.Parse("2006-01-02", req.CertifiedAt)
	if err != nil {
		return nil, fmt.Errorf("invalid certified_at format: %w", err)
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
		return nil, errors.New("employee not found")
	}

	// Validate client exists
	client, err := s.repo.GetClientInfo(ctx, req.ClientID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate client: %w", err)
	}
	if client == nil {
		return nil, errors.New("client not found")
	}

	// Parse certified_at
	certifiedAt, err := time.Parse("2006-01-02", req.CertifiedAt)
	if err != nil {
		return nil, fmt.Errorf("invalid certified_at format: %w", err)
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
			return nil, fmt.Errorf("invalid certified_at format: %w", err)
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

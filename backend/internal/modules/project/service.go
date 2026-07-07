package project

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Service handles project business logic
type Service struct {
	repo *Repository
}

// NewService creates a new project service
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Client operations

func (s *Service) CreateClient(ctx context.Context, req *CreateClientRequest) (*Client, error) {
	client := &Client{
		Name:          req.Name,
		Status:        "active",
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}

	if req.ShortName != "" {
		client.ShortName = &req.ShortName
	}
	if req.Industry != "" {
		client.Industry = &req.Industry
	}
	if req.ContactPerson != "" {
		client.ContactPerson = &req.ContactPerson
	}
	if req.ContactEmail != "" {
		client.ContactEmail = &req.ContactEmail
	}
	if req.ContactPhone != "" {
		client.ContactPhone = &req.ContactPhone
	}
	if req.Address != "" {
		client.Address = &req.Address
	}
	if req.Notes != "" {
		client.Notes = &req.Notes
	}

	err := s.repo.CreateClient(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("failed to create client: %w", err)
	}

	return client, nil
}

func (s *Service) GetClient(ctx context.Context, id int) (*Client, error) {
	client, err := s.repo.GetClientByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get client: %w", err)
	}
	if client == nil {
		return nil, errors.New("client not found")
	}
	return client, nil
}

func (s *Service) ListClients(ctx context.Context, filter *ClientFilter) (*ClientListResponse, error) {
	clients, total, err := s.repo.ListClients(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list clients: %w", err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	return &ClientListResponse{
		Items:    clients,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *Service) UpdateClient(ctx context.Context, id int, req *UpdateClientRequest) (*Client, error) {
	client, err := s.repo.GetClientByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get client: %w", err)
	}
	if client == nil {
		return nil, errors.New("client not found")
	}

	if req.Name != "" {
		client.Name = req.Name
	}
	if req.ShortName != "" {
		client.ShortName = &req.ShortName
	}
	if req.Industry != "" {
		client.Industry = &req.Industry
	}
	if req.ContactPerson != "" {
		client.ContactPerson = &req.ContactPerson
	}
	if req.ContactEmail != "" {
		client.ContactEmail = &req.ContactEmail
	}
	if req.ContactPhone != "" {
		client.ContactPhone = &req.ContactPhone
	}
	if req.Address != "" {
		client.Address = &req.Address
	}
	if req.Notes != "" {
		client.Notes = &req.Notes
	}
	if req.Status != "" {
		client.Status = req.Status
	}

	err = s.repo.UpdateClient(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("failed to update client: %w", err)
	}

	return client, nil
}

// ImportClients bulk-imports clients, matching existing clients by name.
func (s *Service) ImportClients(ctx context.Context, req *ImportClientRequest) (*ImportClientResult, error) {
	result := &ImportClientResult{Total: len(req.Rows)}

	for _, row := range req.Rows {
		r := ImportClientResultRow{Name: row.Name}
		if row.Name == "" {
			r.Action = "error"
			r.Error = "name is required"
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		existing, err := s.repo.GetClientByName(ctx, row.Name)
		if err != nil {
			r.Action = "error"
			r.Error = err.Error()
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if existing != nil && !req.Overwrite {
			r.Action = "skipped"
			result.Skipped++
			result.Rows = append(result.Rows, r)
			continue
		}

		client := &Client{Name: row.Name, Status: "active"}
		if row.ShortName != "" {
			client.ShortName = &row.ShortName
		}
		if row.Industry != "" {
			client.Industry = &row.Industry
		}
		if row.ContactPerson != "" {
			client.ContactPerson = &row.ContactPerson
		}
		if row.ContactEmail != "" {
			client.ContactEmail = &row.ContactEmail
		}
		if row.ContactPhone != "" {
			client.ContactPhone = &row.ContactPhone
		}
		if row.Address != "" {
			client.Address = &row.Address
		}
		if row.Notes != "" {
			client.Notes = &row.Notes
		}

		if existing != nil {
			client.ID = existing.ID
			client.Status = existing.Status
			if err := s.repo.UpdateClient(ctx, client); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else {
			if err := s.repo.CreateClient(ctx, client); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "created"
				result.Created++
			}
		}
		result.Rows = append(result.Rows, r)
	}

	return result, nil
}

func (s *Service) DeleteClient(ctx context.Context, id int) error {
	// Check if client has active projects
	filter := &ProjectFilter{ClientID: &id, Status: "active"}
	projects, _, err := s.repo.ListProjects(ctx, filter)
	if err != nil {
		return fmt.Errorf("failed to check client projects: %w", err)
	}
	if len(projects) > 0 {
		return errors.New("cannot delete client with active projects")
	}

	return s.repo.DeleteClient(ctx, id)
}

// Project operations

func (s *Service) CreateProject(ctx context.Context, req *CreateProjectRequest, changedBy string) (*Project, error) {
	// Validate client exists
	client, err := s.repo.GetClientByID(ctx, req.ClientID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate client: %w", err)
	}
	if client == nil {
		return nil, errors.New("client not found")
	}

	project := &Project{
		ClientID: req.ClientID,
		Name:     req.Name,
		Status:   ProjectStatusPending,
	}

	if req.Code != "" {
		project.Code = &req.Code
	}
	if req.Description != "" {
		project.Description = &req.Description
	}
	if req.Phase != "" {
		project.Phase = &req.Phase
	}
	if req.OwnerID > 0 {
		// Validate owner exists
		owner, err := s.repo.GetProjectOwner(ctx, req.OwnerID)
		if err != nil {
			return nil, fmt.Errorf("failed to validate owner: %w", err)
		}
		if owner == nil {
			return nil, errors.New("owner not found")
		}
		project.OwnerID = &req.OwnerID
	}
	if req.StartDate != "" {
		t, err := time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			return nil, fmt.Errorf("invalid start_date format: %w", err)
		}
		project.StartDate = &t
	}
	if req.EndDate != "" {
		t, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			return nil, fmt.Errorf("invalid end_date format: %w", err)
		}
		project.EndDate = &t
	}
	if req.EstimatedEndDate != "" {
		t, err := time.Parse("2006-01-02", req.EstimatedEndDate)
		if err != nil {
			return nil, fmt.Errorf("invalid estimated_end_date format: %w", err)
		}
		project.EstimatedEndDate = &t
	}
	if req.ContractAmount > 0 {
		project.ContractAmount = &req.ContractAmount
	}
	if req.BillingType != "" {
		project.BillingType = &req.BillingType
	}
	if req.BillingFrequency != "" {
		project.BillingFrequency = &req.BillingFrequency
	}
	if req.Notes != "" {
		project.Notes = &req.Notes
	}

	err = s.repo.CreateProject(ctx, project)
	if err != nil {
		return nil, fmt.Errorf("failed to create project: %w", err)
	}

	// Log initial status
	log := &ProjectStatusLog{
		ProjectID: project.ID,
		NewStatus: string(ProjectStatusPending),
		ChangedBy: changedBy,
		ChangedAt: time.Now(),
	}
	s.repo.CreateStatusLog(ctx, log)

	return project, nil
}

func (s *Service) GetProject(ctx context.Context, id int) (*Project, error) {
	project, err := s.repo.GetProjectByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	if project == nil {
		return nil, errors.New("project not found")
	}

	// Load client info
	client, err := s.repo.GetClientByID(ctx, project.ClientID)
	if err == nil && client != nil {
		project.Client = client
	}

	// Load owner info
	if project.OwnerID != nil {
		owner, err := s.repo.GetProjectOwner(ctx, *project.OwnerID)
		if err == nil && owner != nil {
			project.Owner = owner
		}
	}

	return project, nil
}

func (s *Service) ListProjects(ctx context.Context, filter *ProjectFilter) (*ProjectListResponse, error) {
	projects, total, err := s.repo.ListProjects(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list projects: %w", err)
	}

	// Load related data
	for _, p := range projects {
		client, err := s.repo.GetClientByID(ctx, p.ClientID)
		if err == nil && client != nil {
			p.Client = client
		}
		if p.OwnerID != nil {
			owner, err := s.repo.GetProjectOwner(ctx, *p.OwnerID)
			if err == nil && owner != nil {
				p.Owner = owner
			}
		}
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	return &ProjectListResponse{
		Items:    projects,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *Service) UpdateProject(ctx context.Context, id int, req *UpdateProjectRequest) (*Project, error) {
	project, err := s.repo.GetProjectByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	if project == nil {
		return nil, errors.New("project not found")
	}

	if req.Name != "" {
		project.Name = req.Name
	}
	if req.Code != "" {
		project.Code = &req.Code
	}
	if req.Description != "" {
		project.Description = &req.Description
	}
	if req.Phase != "" {
		project.Phase = &req.Phase
	}
	if req.OwnerID > 0 {
		owner, err := s.repo.GetProjectOwner(ctx, req.OwnerID)
		if err != nil {
			return nil, fmt.Errorf("failed to validate owner: %w", err)
		}
		if owner == nil {
			return nil, errors.New("owner not found")
		}
		project.OwnerID = &req.OwnerID
	}
	if req.StartDate != "" {
		t, err := time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			return nil, fmt.Errorf("invalid start_date format: %w", err)
		}
		project.StartDate = &t
	}
	if req.EndDate != "" {
		t, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			return nil, fmt.Errorf("invalid end_date format: %w", err)
		}
		project.EndDate = &t
	}
	if req.EstimatedEndDate != "" {
		t, err := time.Parse("2006-01-02", req.EstimatedEndDate)
		if err != nil {
			return nil, fmt.Errorf("invalid estimated_end_date format: %w", err)
		}
		project.EstimatedEndDate = &t
	}
	if req.ContractAmount > 0 {
		project.ContractAmount = &req.ContractAmount
	}
	if req.BillingType != "" {
		project.BillingType = &req.BillingType
	}
	if req.BillingFrequency != "" {
		project.BillingFrequency = &req.BillingFrequency
	}
	if req.Notes != "" {
		project.Notes = &req.Notes
	}

	err = s.repo.UpdateProject(ctx, project)
	if err != nil {
		return nil, fmt.Errorf("failed to update project: %w", err)
	}

	return project, nil
}

func (s *Service) ChangeProjectStatus(ctx context.Context, id int, req *ChangeProjectStatusRequest, changedBy string) error {
	project, err := s.repo.GetProjectByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get project: %w", err)
	}
	if project == nil {
		return errors.New("project not found")
	}

	oldStatus := string(project.Status)
	newStatus := req.Status

	// Validate status transition
	validStatuses := []ProjectStatus{
		ProjectStatusPending, ProjectStatusActive, ProjectStatusCompleted,
		ProjectStatusCancelled, ProjectStatusOnHold,
	}
	var isValid bool
	for _, vs := range validStatuses {
		if string(vs) == newStatus {
			isValid = true
			break
		}
	}
	if !isValid {
		return fmt.Errorf("invalid status: %s", newStatus)
	}

	err = s.repo.UpdateProjectStatus(ctx, id, ProjectStatus(newStatus))
	if err != nil {
		return fmt.Errorf("failed to update project status: %w", err)
	}

	// Log status change
	log := &ProjectStatusLog{
		ProjectID: id,
		OldStatus: &oldStatus,
		NewStatus: newStatus,
		Reason:    &req.Reason,
		ChangedBy: changedBy,
		ChangedAt: time.Now(),
	}
	return s.repo.CreateStatusLog(ctx, log)
}

func (s *Service) DeleteProject(ctx context.Context, id int) error {
	return s.repo.DeleteProject(ctx, id)
}

// ImportProjects bulk-imports projects. ClientName must resolve to an existing
// client (missing clients are treated as an error, not auto-created).
// OwnerEmployeeNo, if provided, must resolve to an existing employee.
// Rows are matched to existing projects by Code when provided, otherwise by
// (client, name).
func (s *Service) ImportProjects(ctx context.Context, req *ImportProjectRequest) (*ImportProjectResult, error) {
	result := &ImportProjectResult{Total: len(req.Rows)}

	for _, row := range req.Rows {
		r := ImportProjectResultRow{Name: row.Name, Code: row.Code}

		if row.Name == "" {
			r.Action = "error"
			r.Error = "name is required"
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if row.ClientName == "" {
			r.Action = "error"
			r.Error = "client_name is required"
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		client, err := s.repo.GetClientByName(ctx, row.ClientName)
		if err != nil {
			r.Action = "error"
			r.Error = err.Error()
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if client == nil {
			r.Action = "error"
			r.Error = fmt.Sprintf("client not found: %s", row.ClientName)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		var ownerID *int
		if row.OwnerEmployeeNo != "" {
			owner, err := s.repo.GetEmployeeByEmployeeNo(ctx, row.OwnerEmployeeNo)
			if err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			if owner == nil {
				r.Action = "error"
				r.Error = fmt.Sprintf("owner employee not found: %s", row.OwnerEmployeeNo)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			ownerID = &owner.ID
		}

		var existing *Project
		if row.Code != "" {
			existing, err = s.repo.GetProjectByCode(ctx, row.Code)
		} else {
			existing, err = s.repo.GetProjectByClientAndName(ctx, client.ID, row.Name)
		}
		if err != nil {
			r.Action = "error"
			r.Error = err.Error()
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if existing != nil && !req.Overwrite {
			r.Action = "skipped"
			result.Skipped++
			result.Rows = append(result.Rows, r)
			continue
		}

		project := &Project{
			ClientID: client.ID,
			Name:     row.Name,
			OwnerID:  ownerID,
		}
		if row.Code != "" {
			project.Code = &row.Code
		}
		if row.Description != "" {
			project.Description = &row.Description
		}
		if row.Phase != "" {
			project.Phase = &row.Phase
		}
		if row.StartDate != "" {
			t, err := time.Parse("2006-01-02", row.StartDate)
			if err != nil {
				r.Action = "error"
				r.Error = "invalid start_date format"
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.StartDate = &t
		}
		if row.EndDate != "" {
			t, err := time.Parse("2006-01-02", row.EndDate)
			if err != nil {
				r.Action = "error"
				r.Error = "invalid end_date format"
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.EndDate = &t
		}
		if row.EstimatedEndDate != "" {
			t, err := time.Parse("2006-01-02", row.EstimatedEndDate)
			if err != nil {
				r.Action = "error"
				r.Error = "invalid estimated_end_date format"
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.EstimatedEndDate = &t
		}
		if row.ContractAmount > 0 {
			project.ContractAmount = &row.ContractAmount
		}
		if row.BillingType != "" {
			project.BillingType = &row.BillingType
		}
		if row.BillingFrequency != "" {
			project.BillingFrequency = &row.BillingFrequency
		}
		if row.Notes != "" {
			project.Notes = &row.Notes
		}

		if existing != nil {
			project.ID = existing.ID
			project.Status = existing.Status
			if err := s.repo.UpdateProject(ctx, project); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else {
			project.Status = ProjectStatusPending
			if err := s.repo.CreateProject(ctx, project); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "created"
				result.Created++
			}
		}
		result.Rows = append(result.Rows, r)
	}

	return result, nil
}

func (s *Service) GetProjectStatusLogs(ctx context.Context, projectID int) ([]*ProjectStatusLog, error) {
	return s.repo.GetStatusLogs(ctx, projectID)
}

// Attachment operations

func (s *Service) CreateAttachment(ctx context.Context, projectID int, req *CreateAttachmentRequest, uploadedBy string) (*ProjectAttachment, error) {
	// Validate project exists
	project, err := s.repo.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate project: %w", err)
	}
	if project == nil {
		return nil, errors.New("project not found")
	}

	att := &ProjectAttachment{
		ProjectID:  projectID,
		Name:       req.Name,
		UploadedBy: &uploadedBy,
		UploadedAt: time.Now(),
	}

	if req.FileType != "" {
		att.FileType = &req.FileType
	}
	if req.FilePath != "" {
		att.FilePath = &req.FilePath
	}
	if req.FileSize > 0 {
		att.FileSize = &req.FileSize
	}
	if req.Description != "" {
		att.Description = &req.Description
	}

	err = s.repo.CreateAttachment(ctx, att)
	if err != nil {
		return nil, fmt.Errorf("failed to create attachment: %w", err)
	}

	return att, nil
}

func (s *Service) GetAttachments(ctx context.Context, projectID int) ([]*ProjectAttachment, error) {
	return s.repo.GetAttachments(ctx, projectID)
}

func (s *Service) DeleteAttachment(ctx context.Context, id int) error {
	return s.repo.DeleteAttachment(ctx, id)
}
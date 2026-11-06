package project

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// allowedProjectTransitions is the single source of truth for project status
// changes; it must match `statusTransitions` in
// frontend/src/modules/project/pages/ProjectListPage.tsx.
var allowedProjectTransitions = map[ProjectStatus][]ProjectStatus{
	ProjectStatusPending:   {ProjectStatusActive, ProjectStatusCancelled},
	ProjectStatusActive:    {ProjectStatusCompleted, ProjectStatusOnHold, ProjectStatusCancelled},
	ProjectStatusOnHold:    {ProjectStatusActive, ProjectStatusCancelled},
	ProjectStatusCompleted: {},
	ProjectStatusCancelled: {ProjectStatusPending},
}

// checkProjectTransition returns ErrInvalidProjectStatus for an unknown target
// status and ErrInvalidStatusTransition (wrapped with from/to) when not allowed.
func checkProjectTransition(from, to ProjectStatus) error {
	if _, ok := allowedProjectTransitions[to]; !ok {
		return ErrInvalidProjectStatus.With("status", string(to))
	}
	for _, a := range allowedProjectTransitions[from] {
		if a == to {
			return nil
		}
	}
	return ErrInvalidStatusTransition.With("from", string(from), "to", string(to))
}

const (
	maxClientOwnerName  = 100
	maxClientOwnerPhone = 50
	// The saved customer entity a project is invoiced to: the name and the note match the columns of invoice_parties.
	maxInvoicePartyName    = 255
	maxInvoicePartyNote    = 255
	maxInvoicePartyAddress = 2000
	maxInvoicePartyOptions = 1000
)

// normalizeOptionalText trims s and returns nil for empty text, or an error
// result (ok=false) when the trimmed text is longer than max runes.
func normalizeOptionalText(s string, max int) (*string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	if utf8.RuneCountInString(s) > max {
		return nil, false
	}
	return &s, true
}

// resolveInvoiceParty turns what the project form sent into the party id to store. An entity typed in the form is
// saved to the shared list first (one entry per name and address, as the toolbox does it), a picked one must still
// exist. nil means the project has no entity of its own.
func (s *Service) resolveInvoiceParty(ctx context.Context, clientID int, inline *InvoicePartyInput, chosen *int, by string) (*int, error) {
	if inline != nil {
		if strings.TrimSpace(inline.Name) == "" {
			return nil, ErrInvoicePartyNameMissing
		}
		party := &InvoicePartyInfo{
			Name:    strings.TrimSpace(inline.Name),
			Address: strings.TrimSpace(inline.Address),
			Note:    strings.TrimSpace(inline.Note),
		}
		for _, l := range []struct {
			field string
			value string
			max   int
		}{
			{"invoice_party_name", party.Name, maxInvoicePartyName},
			{"invoice_party_address", party.Address, maxInvoicePartyAddress},
			{"invoice_party_note", party.Note, maxInvoicePartyNote},
		} {
			if utf8.RuneCountInString(l.value) > l.max {
				return nil, invoicePartyFieldTooLong(l.field, l.max)
			}
		}
		id, err := s.repo.UpsertInvoiceParty(ctx, party, clientID, by)
		if err != nil {
			return nil, err
		}
		return &id, nil
	}
	if chosen != nil && *chosen > 0 {
		party, err := s.repo.GetInvoiceParty(ctx, *chosen)
		if err != nil {
			return nil, err
		}
		if party == nil {
			return nil, ErrInvoicePartyNotFound
		}
		return chosen, nil
	}
	return nil, nil
}

// ListInvoicePartyOptions returns the entities a project form may offer: the ones already used by a project the
// caller can see.
func (s *Service) ListInvoicePartyOptions(ctx context.Context, keyword string, limit int) ([]*InvoicePartyInfo, error) {
	if limit <= 0 || limit > maxInvoicePartyOptions {
		limit = maxInvoicePartyOptions
	}
	return s.repo.ListInvoicePartyOptions(ctx, strings.TrimSpace(keyword), limit)
}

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
		Name:      req.Name,
		Status:    "active",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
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
		return nil, ErrClientNotFound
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
		return nil, ErrClientNotFound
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
		if req.Status != "active" && req.Status != "inactive" {
			return nil, ErrInvalidClientStatus
		}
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
			r.fail(ErrClientNameRequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if err := row.checkLengths(); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		existing, err := s.repo.GetClientByName(ctx, row.Name)
		if err != nil {
			r.fail(err)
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
				r.fail(err)
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else {
			if err := s.repo.CreateClient(ctx, client); err != nil {
				r.fail(err)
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
		return ErrClientHasActiveProjects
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
		return nil, ErrProjectClientNotFound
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
			return nil, ErrOwnerNotFound
		}
		project.OwnerID = &req.OwnerID
	}
	if req.ProjectManagerID > 0 {
		pm, err := s.repo.GetProjectOwner(ctx, req.ProjectManagerID)
		if err != nil {
			return nil, fmt.Errorf("failed to validate project manager: %w", err)
		}
		if pm == nil {
			return nil, ErrOwnerNotFound
		}
		project.ProjectManagerID = &req.ProjectManagerID
	}
	var ok bool
	if project.ClientOwnerName, ok = normalizeOptionalText(req.ClientOwnerName, maxClientOwnerName); !ok {
		return nil, ErrClientOwnerNameTooLong
	}
	if project.ClientOwnerPhone, ok = normalizeOptionalText(req.ClientOwnerPhone, maxClientOwnerPhone); !ok {
		return nil, ErrClientOwnerPhoneTooLong
	}
	if req.StartDate != "" {
		t, err := time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			return nil, invalidDate("start_date")
		}
		project.StartDate = &t
	}
	if req.EndDate != "" {
		t, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			return nil, invalidDate("end_date")
		}
		project.EndDate = &t
	}
	if req.EstimatedEndDate != "" {
		t, err := time.Parse("2006-01-02", req.EstimatedEndDate)
		if err != nil {
			return nil, invalidDate("estimated_end_date")
		}
		project.EstimatedEndDate = &t
	}
	if req.ContractAmount > 0 {
		project.ContractAmount = &req.ContractAmount
	}
	if err := checkBilling(req.BillingType, req.BillingFrequency); err != nil {
		return nil, err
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

	// A project is always attributed to a BU; checked last so the field errors above keep their precedence.
	if req.BUID <= 0 {
		return nil, apperrors.Required("bu_id")
	}
	bu, err := s.repo.GetBUByID(ctx, req.BUID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate BU: %w", err)
	}
	if bu == nil {
		return nil, ErrBUNotFound
	}
	project.BUID = &req.BUID

	partyID, err := s.resolveInvoiceParty(ctx, project.ClientID, req.InvoiceParty, req.InvoicePartyID, changedBy)
	if err != nil {
		return nil, err
	}
	project.InvoicePartyID = partyID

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

	// Answer with the saved row: the entity is joined from invoice_parties, as it is in the detail answer.
	return s.GetProject(ctx, project.ID)
}

// ProjectInScope reports whether the request may see the project (see package datascope). The /projects/:id
// routes call it before their handler, so a project outside the caller's reach reads as "not found".
func (s *Service) ProjectInScope(ctx context.Context, id int) (bool, error) {
	ok, err := s.repo.ProjectInScope(ctx, id)
	if err != nil {
		return false, fmt.Errorf("failed to check the project scope: %w", err)
	}
	return ok, nil
}

func (s *Service) GetProject(ctx context.Context, id int) (*Project, error) {
	project, err := s.repo.GetProjectByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	if project == nil {
		return nil, ErrProjectNotFound
	}

	// Load client info
	client, err := s.repo.GetClientByID(ctx, project.ClientID)
	if err == nil && client != nil {
		project.Client = client
	}

	// Load owner info and BU attribution
	if project.OwnerID != nil {
		owner, err := s.repo.GetProjectOwner(ctx, *project.OwnerID)
		if err == nil && owner != nil {
			project.Owner = owner
		}
	}
	if project.BUID != nil {
		bu, err := s.repo.GetBUByID(ctx, *project.BUID)
		if err == nil && bu != nil {
			project.BU = bu
		}
	}
	if project.ProjectManagerID != nil {
		pm, err := s.repo.GetProjectOwner(ctx, *project.ProjectManagerID)
		if err == nil && pm != nil {
			project.ProjectManager = pm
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
		if p.BUID != nil {
			bu, err := s.repo.GetBUByID(ctx, *p.BUID)
			if err == nil && bu != nil {
				p.BU = bu
			}
		}
		if p.ProjectManagerID != nil {
			pm, err := s.repo.GetProjectOwner(ctx, *p.ProjectManagerID)
			if err == nil && pm != nil {
				p.ProjectManager = pm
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

func (s *Service) UpdateProject(ctx context.Context, id int, req *UpdateProjectRequest, changedBy string) (*Project, error) {
	project, err := s.repo.GetProjectByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	if project == nil {
		return nil, ErrProjectNotFound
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
	if req.OwnerID != nil {
		if *req.OwnerID > 0 {
			owner, err := s.repo.GetProjectOwner(ctx, *req.OwnerID)
			if err != nil {
				return nil, fmt.Errorf("failed to validate owner: %w", err)
			}
			if owner == nil {
				return nil, ErrOwnerNotFound
			}
			project.OwnerID = req.OwnerID
		} else {
			project.OwnerID = nil
		}
	}
	if req.ProjectManagerID != nil {
		if *req.ProjectManagerID > 0 {
			pm, err := s.repo.GetProjectOwner(ctx, *req.ProjectManagerID)
			if err != nil {
				return nil, fmt.Errorf("failed to validate project manager: %w", err)
			}
			if pm == nil {
				return nil, ErrOwnerNotFound
			}
			project.ProjectManagerID = req.ProjectManagerID
		} else {
			project.ProjectManagerID = nil
		}
	}
	// A project always has a BU, so an update can move it but not clear it.
	if req.BUID != nil {
		if *req.BUID <= 0 {
			return nil, apperrors.Required("bu_id")
		}
		bu, err := s.repo.GetBUByID(ctx, *req.BUID)
		if err != nil {
			return nil, fmt.Errorf("failed to validate BU: %w", err)
		}
		if bu == nil {
			return nil, ErrBUNotFound
		}
		project.BUID = req.BUID
	}
	if req.ClientOwnerName != nil {
		v, ok := normalizeOptionalText(*req.ClientOwnerName, maxClientOwnerName)
		if !ok {
			return nil, ErrClientOwnerNameTooLong
		}
		project.ClientOwnerName = v
	}
	if req.ClientOwnerPhone != nil {
		v, ok := normalizeOptionalText(*req.ClientOwnerPhone, maxClientOwnerPhone)
		if !ok {
			return nil, ErrClientOwnerPhoneTooLong
		}
		project.ClientOwnerPhone = v
	}
	if req.StartDate != "" {
		t, err := time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			return nil, invalidDate("start_date")
		}
		project.StartDate = &t
	}
	if req.EndDate != "" {
		t, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			return nil, invalidDate("end_date")
		}
		project.EndDate = &t
	}
	if req.EstimatedEndDate != "" {
		t, err := time.Parse("2006-01-02", req.EstimatedEndDate)
		if err != nil {
			return nil, invalidDate("estimated_end_date")
		}
		project.EstimatedEndDate = &t
	}
	if req.ContractAmount > 0 {
		project.ContractAmount = &req.ContractAmount
	}
	if err := checkBilling(req.BillingType, req.BillingFrequency); err != nil {
		return nil, err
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
	// The party: an entity typed in the form replaces it, a chosen id sets it or (0) clears it, neither keeps it.
	if req.InvoiceParty != nil || req.InvoicePartyID != nil {
		partyID, err := s.resolveInvoiceParty(ctx, project.ClientID, req.InvoiceParty, req.InvoicePartyID, changedBy)
		if err != nil {
			return nil, err
		}
		project.InvoicePartyID = partyID
	}

	err = s.repo.UpdateProject(ctx, project)
	if err != nil {
		return nil, fmt.Errorf("failed to update project: %w", err)
	}

	return s.GetProject(ctx, id)
}

func (s *Service) ChangeProjectStatus(ctx context.Context, id int, req *ChangeProjectStatusRequest, changedBy string) error {
	project, err := s.repo.GetProjectByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get project: %w", err)
	}
	if project == nil {
		return ErrProjectNotFound
	}

	oldStatus := string(project.Status)
	newStatus := req.Status

	if err := checkProjectTransition(project.Status, ProjectStatus(newStatus)); err != nil {
		return err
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
			r.fail(ErrProjectNameRequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if row.ClientName == "" {
			r.fail(ErrImportClientRequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if err := row.checkLengths(); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		client, err := s.repo.GetClientByName(ctx, row.ClientName)
		if err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if client == nil {
			r.fail(ErrImportClientNotFound.With("client", row.ClientName))
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		var ownerID *int
		if row.OwnerEmployeeNo != "" {
			owner, err := s.repo.GetEmployeeByEmployeeNo(ctx, row.OwnerEmployeeNo)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			if owner == nil {
				r.fail(ErrImportOwnerNotFound.With("employee_no", row.OwnerEmployeeNo))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			ownerID = &owner.ID
		}

		var pmID *int
		if row.ProjectManagerEmployeeNo != "" {
			pm, err := s.repo.GetEmployeeByEmployeeNo(ctx, row.ProjectManagerEmployeeNo)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			if pm == nil {
				r.fail(ErrImportOwnerNotFound.With("employee_no", row.ProjectManagerEmployeeNo))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			pmID = &pm.ID
		}

		var existing *Project
		if row.Code != "" {
			existing, err = s.repo.GetProjectByCode(ctx, row.Code)
		} else {
			existing, err = s.repo.GetProjectByClientAndName(ctx, client.ID, row.Name)
		}
		if err != nil {
			r.fail(err)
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
			ClientID:         client.ID,
			Name:             row.Name,
			OwnerID:          ownerID,
			ProjectManagerID: pmID,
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
				r.fail(invalidDate("start_date"))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.StartDate = &t
		}
		if row.EndDate != "" {
			t, err := time.Parse("2006-01-02", row.EndDate)
			if err != nil {
				r.fail(invalidDate("end_date"))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.EndDate = &t
		}
		if row.EstimatedEndDate != "" {
			t, err := time.Parse("2006-01-02", row.EstimatedEndDate)
			if err != nil {
				r.fail(invalidDate("estimated_end_date"))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.EstimatedEndDate = &t
		}
		if row.ContractAmount > 0 {
			project.ContractAmount = &row.ContractAmount
		}
		if err := checkBilling(row.BillingType, row.BillingFrequency); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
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
		if row.ClientOwnerName != "" {
			v, ok := normalizeOptionalText(row.ClientOwnerName, maxClientOwnerName)
			if !ok {
				r.fail(ErrClientOwnerNameTooLong)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.ClientOwnerName = v
		}
		if row.ClientOwnerPhone != "" {
			v, ok := normalizeOptionalText(row.ClientOwnerPhone, maxClientOwnerPhone)
			if !ok {
				r.fail(ErrClientOwnerPhoneTooLong)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			project.ClientOwnerPhone = v
		}

		// A project always has a BU; resolved after the field checks so a row is reported for its own mistakes first.
		if strings.TrimSpace(row.BUName) == "" {
			r.fail(ErrImportBURequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		bu, err := s.repo.GetBUByName(ctx, strings.TrimSpace(row.BUName))
		if err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if bu == nil {
			r.fail(ErrImportBUNotFound.With("bu", strings.TrimSpace(row.BUName)))
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		project.BUID = &bu.ID

		if existing != nil {
			project.ID = existing.ID
			project.Status = existing.Status
			if project.ClientOwnerName == nil {
				project.ClientOwnerName = existing.ClientOwnerName
			}
			if project.ClientOwnerPhone == nil {
				project.ClientOwnerPhone = existing.ClientOwnerPhone
			}
			project.InvoicePartyID = existing.InvoicePartyID
			if err := s.repo.UpdateProject(ctx, project); err != nil {
				r.fail(err)
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else {
			project.Status = ProjectStatusPending
			if err := s.repo.CreateProject(ctx, project); err != nil {
				r.fail(err)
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
		return nil, ErrProjectNotFound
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

package employee

import (
	"context"
	"errors"
	"fmt"
	"go.uber.org/zap"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrEmployeeNotFound       = errors.New("employee not found")
	ErrEmployeeNoRequired     = errors.New("employee number is required")
	ErrEmployeeNameRequired   = errors.New("employee name is required")
	ErrDuplicateEmployeeNo    = errors.New("employee number already exists")
	ErrDuplicateWeComUserID   = errors.New("wecom_userid already exists")
	ErrEmployeeAlreadyResigned = errors.New("employee already resigned")
	ErrInvalidResignDate      = errors.New("invalid resign date")
)

// Service handles employee business logic
type Service struct {
	repo   *Repository
	dbPool *pgxpool.Pool
}

// NewService creates a new employee service
func NewService(repo *Repository, dbPool *pgxpool.Pool) *Service {
	return &Service{repo: repo, dbPool: dbPool}
}

// Create creates a new employee
func (s *Service) Create(ctx context.Context, req *CreateEmployeeRequest, changedBy string) (*Employee, error) {
	if req.Name == "" {
		return nil, ErrEmployeeNameRequired
	}
	if req.EmployeeNo == "" {
		return nil, ErrEmployeeNoRequired
	}

	// Check for duplicate employee_no
	existing, err := s.repo.GetByEmployeeNo(ctx, req.EmployeeNo)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrDuplicateEmployeeNo
	}

	// Check for duplicate wecom_userid
	if req.WeComUserID != "" {
		existing, err := s.repo.GetByWeComUserID(ctx, req.WeComUserID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, ErrDuplicateWeComUserID
		}
	}

	emp := &Employee{
		Name:       req.Name,
		EmployeeNo: req.EmployeeNo,
		Status:     StatusActive,
	}

	// Set base_level (default to junior if not specified)
	if req.BaseLevel != "" {
		emp.BaseLevel = BaseLevel(req.BaseLevel)
	} else {
		emp.BaseLevel = LevelJunior
	}

	// Set optional fields
	if req.WeComUserID != "" {
		emp.WeComUserID = &req.WeComUserID
	}
	if req.Email != "" {
		emp.Email = &req.Email
	}
	if req.Phone != "" {
		emp.Phone = &req.Phone
	}
	if req.Telephone != "" {
		emp.Telephone = &req.Telephone
	}
	if req.Avatar != "" {
		emp.Avatar = &req.Avatar
	}
	if req.ThumbAvatar != "" {
		emp.ThumbAvatar = &req.ThumbAvatar
	}
	if req.QRCode != "" {
		emp.QRCode = &req.QRCode
	}
	if req.Gender != "" {
		emp.Gender = &req.Gender
	}
	if req.EnglishName != "" {
		emp.EnglishName = &req.EnglishName
	}
	if req.Alias != "" {
		emp.Alias = &req.Alias
	}
	if req.Position != "" {
		emp.Position = &req.Position
	}
	if req.ExternalPosition != "" {
		emp.ExternalPosition = &req.ExternalPosition
	}
	if req.MainDepartmentID != 0 {
		emp.MainDepartmentID = &req.MainDepartmentID
	}
	emp.HideMobile = req.HideMobile
	if req.HireDate != "" {
		if t, err := time.Parse("2006-01-02", req.HireDate); err == nil {
			emp.HireDate = &t
		}
	}
	if req.BirthDate != "" {
		if t, err := time.Parse("2006-01-02", req.BirthDate); err == nil {
			emp.BirthDate = &t
		}
	}
	if req.IdentityNumber != "" {
		emp.IdentityNumber = &req.IdentityNumber
	}
	if req.Address != "" {
		emp.Address = &req.Address
	}
	if req.EmergencyContact != "" {
		emp.EmergencyContact = &req.EmergencyContact
	}
	if req.EmergencyPhone != "" {
		emp.EmergencyPhone = &req.EmergencyPhone
	}
	if len(req.TechStack) > 0 {
		emp.TechStack = req.TechStack
	} else {
		emp.TechStack = []string{}
	}

	if err := s.repo.Create(ctx, emp); err != nil {
		return nil, err
	}

	// Assign departments
	for _, deptID := range req.DepartmentIDs {
		isPrimary := deptID == req.PrimaryDeptID
		if err := s.repo.AssignDepartment(ctx, emp.ID, deptID, false, isPrimary); err != nil {
			// The employee row is already created; don't fail the request.
			zap.L().Warn("failed to assign department to new employee",
				zap.Int("employee_id", emp.ID), zap.Int("department_id", deptID), zap.Error(err))
		}
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: emp.ID,
		Action:     "create",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     "Employee created",
	})

	// Reload departments for the response. The write has already succeeded, so
	// a failure here is logged rather than turned into an error response.
	s.loadDepartmentsBestEffort(ctx, emp)

	return emp, nil
}

// loadDepartmentsBestEffort attaches the employee's departments, logging (not
// returning) a load failure. Only for responses after a successful write.
func (s *Service) loadDepartmentsBestEffort(ctx context.Context, emp *Employee) {
	depts, err := s.repo.GetEmployeeDepartments(ctx, emp.ID)
	if err != nil {
		zap.L().Warn("failed to reload employee departments", zap.Int("employee_id", emp.ID), zap.Error(err))
		return
	}
	emp.Departments = depts
}

// IsEmployeeInDepartments reports whether the employee belongs to at least
// one of the given departments (used for data_scope checks).
func (s *Service) IsEmployeeInDepartments(ctx context.Context, employeeID int, deptIDs []int) bool {
	if len(deptIDs) == 0 {
		return false
	}
	for _, d := range s.repo.listEmployeeDepartmentIDs(ctx, employeeID) {
		for _, id := range deptIDs {
			if d == id {
				return true
			}
		}
	}
	return false
}

// GetByID gets an employee by ID
func (s *Service) GetByID(ctx context.Context, id int) (*Employee, error) {
	emp, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, ErrEmployeeNotFound
	}

	// Load departments
	depts, err := s.repo.GetEmployeeDepartments(ctx, emp.ID)
	if err != nil {
		return nil, err
	}
	emp.Departments = depts

	// Ensure departments is never nil (use empty slice instead)
	if emp.Departments == nil {
		emp.Departments = []*EmployeeDepartment{}
	}

		// Compute display title
		displayTitle := computeDisplayTitle(emp)
		emp.DisplayTitle = &displayTitle
	return emp, nil
}

// List lists employees with filtering
func (s *Service) List(ctx context.Context, filter *EmployeeFilter) (*EmployeeListResponse, error) {
	if filter == nil {
		filter = &EmployeeFilter{}
	}

	items, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	// Load departments for each employee
	for _, emp := range items {
		depts, err := s.repo.GetEmployeeDepartments(ctx, emp.ID)
		if err != nil {
			return nil, err
		}
		emp.Departments = depts
	}

	return &EmployeeListResponse{
		Items:    items,
		Total:    total,
		Page:     filter.Page,
		PageSize: filter.PageSize,
	}, nil
}

// Update updates an employee
func (s *Service) Update(ctx context.Context, id int, req *UpdateEmployeeRequest, changedBy string) (*Employee, error) {
	emp, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, ErrEmployeeNotFound
	}

	// Track changes for audit
	changes := make([]AuditLog, 0)

	// Update fields - always update if provided in request
	if req.Name != "" {
		if req.Name != emp.Name {
			changes = append(changes, AuditLog{
				FieldName: "name",
				OldValue:  emp.Name,
				NewValue:  req.Name,
			})
		}
		emp.Name = req.Name
	}

	// Update email (allow clearing by setting to empty)
	if req.Email != "" {
		if emp.Email == nil || req.Email != *emp.Email {
			oldVal := ""
			if emp.Email != nil {
				oldVal = *emp.Email
			}
			changes = append(changes, AuditLog{FieldName: "email", OldValue: oldVal, NewValue: req.Email})
		}
		emp.Email = &req.Email
	}

	// Update phone
	if req.Phone != "" {
		if emp.Phone == nil || req.Phone != *emp.Phone {
			oldVal := ""
			if emp.Phone != nil {
				oldVal = *emp.Phone
			}
			changes = append(changes, AuditLog{FieldName: "phone", OldValue: oldVal, NewValue: req.Phone})
		}
		emp.Phone = &req.Phone
	}

	// Update telephone
	if req.Telephone != "" {
		if emp.Telephone == nil || req.Telephone != *emp.Telephone {
			emp.Telephone = &req.Telephone
		}
	}

	// Update position
	if req.Position != "" {
		if emp.Position == nil || req.Position != *emp.Position {
			oldVal := ""
			if emp.Position != nil {
				oldVal = *emp.Position
			}
			changes = append(changes, AuditLog{FieldName: "position", OldValue: oldVal, NewValue: req.Position})
		}
		emp.Position = &req.Position
	}

	// Update external_position
	if req.ExternalPosition != "" {
		if emp.ExternalPosition == nil || req.ExternalPosition != *emp.ExternalPosition {
			emp.ExternalPosition = &req.ExternalPosition
		}
	}

	// Update english_name
	if req.EnglishName != "" {
		if emp.EnglishName == nil || req.EnglishName != *emp.EnglishName {
			emp.EnglishName = &req.EnglishName
		}
	}

	// Update alias
	if req.Alias != "" {
		if emp.Alias == nil || req.Alias != *emp.Alias {
			emp.Alias = &req.Alias
		}
	}

	// Update avatar
	if req.Avatar != "" {
		emp.Avatar = &req.Avatar
	}

	// Update thumb_avatar
	if req.ThumbAvatar != "" {
		emp.ThumbAvatar = &req.ThumbAvatar
	}

	// Update qrcode
	if req.QRCode != "" {
		emp.QRCode = &req.QRCode
	}

	// Update gender
	if req.Gender != "" {
		emp.Gender = &req.Gender
	}

	// Update main_department_id
	if req.MainDepartmentID != 0 {
		emp.MainDepartmentID = &req.MainDepartmentID
	}

	// Update hide_mobile (always update since it's a boolean)
	emp.HideMobile = req.HideMobile

	// Update hire_date
	if req.HireDate != "" {
		if t, err := time.Parse("2006-01-02", req.HireDate); err == nil {
			emp.HireDate = &t
		}
	}

	// Update birth_date
	if req.BirthDate != "" {
		if t, err := time.Parse("2006-01-02", req.BirthDate); err == nil {
			emp.BirthDate = &t
		}
	}

	// Update address
	if req.Address != "" {
		emp.Address = &req.Address
	}

	// Update emergency_contact
	if req.EmergencyContact != "" {
		emp.EmergencyContact = &req.EmergencyContact
	}

	// Update emergency_phone
	if req.EmergencyPhone != "" {
		emp.EmergencyPhone = &req.EmergencyPhone
	}

	// Update base_level
	if req.BaseLevel != "" {
		if emp.BaseLevel != BaseLevel(req.BaseLevel) {
			changes = append(changes, AuditLog{FieldName: "base_level", OldValue: string(emp.BaseLevel), NewValue: req.BaseLevel})
		}
		emp.BaseLevel = BaseLevel(req.BaseLevel)
	}

	// Update tech_stack (always overwrite; nil means no change, empty slice clears it)
	if req.TechStack != nil {
		emp.TechStack = req.TechStack
	}

	if err := s.repo.Update(ctx, emp); err != nil {
		return nil, err
	}

		// Update departments if provided (including empty array to remove all)
		if req.DepartmentIDs != nil {

			// Validate: primary_dept_id must be in department_ids
			effectivePrimaryDeptID := req.PrimaryDeptID
			if effectivePrimaryDeptID > 0 {
				found := false
				for _, deptID := range *req.DepartmentIDs {
					if deptID == effectivePrimaryDeptID {
						found = true
						break
					}
				}
				if !found {
					// If primary_dept_id is not in department_ids, use first department or 0
					if len(*req.DepartmentIDs) > 0 {
						effectivePrimaryDeptID = (*req.DepartmentIDs)[0]
					zap.L().Debug("primary dept not in department_ids, using first dept instead",
						zap.Int("employee_id", emp.ID), zap.Int("primary_dept_id", req.PrimaryDeptID), zap.Int("effective_primary_dept_id", effectivePrimaryDeptID))
					} else {
						effectivePrimaryDeptID = 0
					}
				}
			}

			// First, remove all existing department assignments
		existingDepts, err := s.repo.GetEmployeeDepartments(ctx, emp.ID)
		if err != nil {
			return nil, err
		}
			for _, ed := range existingDepts {
			if err := s.repo.RemoveDepartment(ctx, emp.ID, ed.DepartmentID); err != nil {
				return nil, err
			}
			}
			// Then assign new departments
			for _, deptID := range *req.DepartmentIDs {
				isPrimary := effectivePrimaryDeptID > 0 && deptID == effectivePrimaryDeptID
				if err := s.repo.AssignDepartment(ctx, emp.ID, deptID, false, isPrimary); err != nil {
				return nil, err
				}
			}
		}

	// Write audit logs
	now := time.Now()
	for _, change := range changes {
		s.repo.CreateAuditLog(ctx, &AuditLog{
			EmployeeID: emp.ID,
			Action:     "update",
			FieldName:  change.FieldName,
			OldValue:   change.OldValue,
			NewValue:   change.NewValue,
			ChangedBy:  changedBy,
			ChangedAt:  now,
		})
	}

	// Reload departments for the response. The write has already succeeded, so
	// a failure here is logged rather than turned into an error response.
	s.loadDepartmentsBestEffort(ctx, emp)

	return emp, nil
}

// Delete deletes an employee (soft delete)
func (s *Service) Delete(ctx context.Context, id int, changedBy string) error {
	emp, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if emp == nil {
		return ErrEmployeeNotFound
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: id,
		Action:     "delete",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     "Employee deleted",
	})

	return nil
}

// AssignDepartment assigns employee to a department
func (s *Service) AssignDepartment(ctx context.Context, employeeID int, req *AssignDepartmentRequest, changedBy string) error {
	emp, err := s.repo.GetByID(ctx, employeeID)
	if err != nil {
		return err
	}
	if emp == nil {
		return ErrEmployeeNotFound
	}

	if err := s.repo.AssignDepartment(ctx, employeeID, req.DepartmentID, req.IsLeader, req.IsPrimary); err != nil {
		return err
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID,
		Action:     "assign_department",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     fmt.Sprintf("Assigned to department %d", req.DepartmentID),
	})

	return nil
}

// RemoveDepartment removes employee from a department
func (s *Service) RemoveDepartment(ctx context.Context, employeeID, departmentID int, changedBy string) error {
	if err := s.repo.RemoveDepartment(ctx, employeeID, departmentID); err != nil {
		return err
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID,
		Action:     "remove_department",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     fmt.Sprintf("Removed from department %d", departmentID),
	})

	return nil
}

// Resign handles employee resignation
func (s *Service) Resign(ctx context.Context, id int, req *ResignRequest, changedBy string) (*Employee, error) {
	emp, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, ErrEmployeeNotFound
	}

	if emp.Status == StatusResigned {
		return nil, ErrEmployeeAlreadyResigned
	}

	// Parse resign date
	resignDate, err := time.Parse("2006-01-02", req.ResignDate)
	if err != nil {
		return nil, ErrInvalidResignDate
	}

	emp.Status = StatusResigned
	emp.ResignDate = &resignDate

	if err := s.repo.Update(ctx, emp); err != nil {
		return nil, err
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: id,
		Action:     "resign",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     fmt.Sprintf("Employee resigned. Reason: %s", req.Reason),
	})

	// Reload departments for the response. The write has already succeeded, so
	// a failure here is logged rather than turned into an error response.
	s.loadDepartmentsBestEffort(ctx, emp)

	return emp, nil
}

// GetAuditLogs gets audit logs for an employee
func (s *Service) GetAuditLogs(ctx context.Context, employeeID int, limit int) (*AuditLogListResponse, error) {
	logs, err := s.repo.GetAuditLogs(ctx, employeeID, limit)
	if err != nil {
		return nil, err
	}

	return &AuditLogListResponse{
		Items: logs,
		Total: len(logs),
	}, nil
}

// Import bulk-imports employees. If overwrite=false and duplicates exist, returns them without importing.
// If overwrite=true, existing records are updated.
func (s *Service) Import(ctx context.Context, req *ImportRequest, changedBy string) (*ImportResult, error) {
	result := &ImportResult{Total: len(req.Rows)}

	// Collect all employee_nos to check duplicates in one query
	nos := make([]string, 0, len(req.Rows))
	for _, row := range req.Rows {
		if row.EmployeeNo != "" {
			nos = append(nos, row.EmployeeNo)
		}
	}
	existing, err := s.repo.GetByEmployeeNos(ctx, nos)
	if err != nil {
		return nil, err
	}

	// If not overwriting, surface duplicates and stop
	if !req.Overwrite {
		dups := make([]string, 0)
		for no := range existing {
			dups = append(dups, no)
		}
		if len(dups) > 0 {
			result.Duplicates = dups
			return result, nil
		}
	}

	for _, row := range req.Rows {
		r := ImportResultRow{EmployeeNo: row.EmployeeNo, Name: row.Name}
		if row.EmployeeNo == "" || row.Name == "" {
			r.Action = "error"
			r.Error = "employee_no and name are required"
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if emp, exists := existing[row.EmployeeNo]; exists && req.Overwrite {
			// Update
			updateReq := &UpdateEmployeeRequest{
				Name:        row.Name,
				Gender:      row.Gender,
				Email:       row.Email,
				Phone:       row.Phone,
				Telephone:   row.Telephone,
				Alias:       row.Alias,
				Position:    row.Position,
				BaseLevel:   row.BaseLevel,
				HireDate:    row.HireDate,
				DepartmentIDs: func() *[]int {
					if len(row.DepartmentIDs) > 0 {
						return &row.DepartmentIDs
					}
					return nil
				}(),
			}
			if _, err := s.Update(ctx, emp.ID, updateReq, changedBy); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else if _, exists := existing[row.EmployeeNo]; exists {
			r.Action = "skipped"
			result.Skipped++
		} else {
			// Create
			createReq := &CreateEmployeeRequest{
				Name:          row.Name,
				EmployeeNo:    row.EmployeeNo,
				WeComUserID:   row.WeComUserID,
				Gender:        row.Gender,
				Email:         row.Email,
				Phone:         row.Phone,
				Telephone:     row.Telephone,
				Alias:         row.Alias,
				Position:      row.Position,
				BaseLevel:     row.BaseLevel,
				HireDate:      row.HireDate,
				DepartmentIDs: row.DepartmentIDs,
			}
			if _, err := s.Create(ctx, createReq, changedBy); err != nil {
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

// GetByWeComUserID gets an employee by WeCom user ID
func (s *Service) GetByWeComUserID(ctx context.Context, wecomUserID string) (*Employee, error) {
	return s.repo.GetByWeComUserID(ctx, wecomUserID)
}

// UpsertByWeComUserID creates or updates employee by WeCom user ID (for sync)
func (s *Service) UpsertByWeComUserID(ctx context.Context, wecomUserID string, name string, position string, avatar string, changedBy string) (*Employee, error) {
	existing, err := s.repo.GetByWeComUserID(ctx, wecomUserID)
	if err != nil {
		return nil, err
	}

	if existing != nil {
		// Update existing
		existing.Name = name
		if position != "" {
			existing.Position = &position
		}
		if avatar != "" {
			existing.Avatar = &avatar
		}

		if err := s.repo.Update(ctx, existing); err != nil {
			return nil, err
		}

		return existing, nil
	}

	// Create new - generate employee_no from wecom_userid
	emp := &Employee{
		Name:       name,
		EmployeeNo: wecomUserID, // Use wecom_userid as employee_no initially
		WeComUserID: &wecomUserID,
		Status:     StatusActive,
	}
	if position != "" {
		emp.Position = &position
	}
	if avatar != "" {
		emp.Avatar = &avatar
	}

	if err := s.repo.Create(ctx, emp); err != nil {
		return nil, err
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: emp.ID,
		Action:     "create",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     "Employee created from WeCom sync",
	})

	return emp, nil
}

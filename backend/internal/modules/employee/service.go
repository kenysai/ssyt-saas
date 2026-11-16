package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/modules/assignmentlog"
	"github.com/dgt-saas/backend/internal/modules/company"
	"github.com/dgt-saas/backend/internal/modules/posting"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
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

// CreateOptions lets a caller join the creation to its own work in the same transaction.
type CreateOptions struct {
	// BeforeInsert runs first in the transaction, before the company row is locked: a caller that locks its own
	// rows keeps its lock order (its rows, then the company).
	BeforeInsert func(ctx context.Context, tx pgx.Tx) error
	// AfterInsert runs before the commit; an error rolls the employee back (and its number is not used up).
	AfterInsert func(ctx context.Context, tx pgx.Tx, emp *Employee) error
	// AuditRemark replaces the remark of the "create" audit row.
	AuditRemark string
}

// Create creates a new employee
func (s *Service) Create(ctx context.Context, req *CreateEmployeeRequest, changedBy string) (*Employee, error) {
	return s.CreateWith(ctx, req, changedBy, CreateOptions{})
}

// CreateWith is Create with the caller's own work joined to the transaction (see CreateOptions).
func (s *Service) CreateWith(ctx context.Context, req *CreateEmployeeRequest, changedBy string, opt CreateOptions) (*Employee, error) {
	if req.Name == "" {
		return nil, ErrEmployeeNameRequired
	}
	gender, err := normalizeGender(req.Gender)
	if err != nil {
		return nil, err
	}
	if err := checkBaseLevel(req.BaseLevel); err != nil {
		return nil, err
	}
	hireDate, err := parseDate("hire_date", req.HireDate)
	if err != nil {
		return nil, err
	}
	birthDate, err := parseDate("birth_date", req.BirthDate)
	if err != nil {
		return nil, err
	}

	// Every department must exist before anything is written, as in Update: an unknown one used to be dropped
	// silently, leaving the employee created without it.
	if err := s.checkDepartments(ctx, req.DepartmentIDs); err != nil {
		return nil, err
	}

	// Resolve the company: explicit, else the WeCom-synced one.
	var companyID int
	if req.CompanyID != nil {
		companyID = *req.CompanyID
	} else {
		id, err := company.SyncedCompanyID(ctx, s.dbPool)
		if err != nil {
			return nil, err
		}
		companyID = id
	}
	if companyID == 0 {
		return nil, ErrCompanyRequired
	}
	if ok, err := s.repo.companyExists(ctx, companyID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrCompanyNotFound
	}

	// Base地: one of the two channels, and a code that names a live district.
	city, _, err := selectCity(req.DistrictCode, &req.BaseCity)
	if err != nil {
		return nil, err
	}
	if city.code != nil {
		if err := s.checkDistrict(ctx, *city.code); err != nil {
			return nil, err
		}
	}
	var workplaceID *int
	if req.WorkplaceID != nil && *req.WorkplaceID != 0 {
		ref, err := s.repo.workplaceRef(ctx, *req.WorkplaceID)
		if err != nil {
			return nil, err
		}
		if err := checkWorkplace(ref, true); err != nil {
			return nil, err
		}
		workplaceID = &ref.ID
	}

	if req.ProjectID != nil {
		if ok, err := s.repo.projectExists(ctx, *req.ProjectID); err != nil {
			return nil, err
		} else if !ok {
			return nil, ErrProjectNotFound
		}
	}

	// An explicit employee_no must be unique; otherwise it is generated below.
	if req.EmployeeNo != "" {
		existing, err := s.repo.GetByEmployeeNo(ctx, req.EmployeeNo)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, ErrDuplicateEmployeeNo
		}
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
		Name:              req.Name,
		EmployeeNo:        req.EmployeeNo,
		CompanyID:         &companyID,
		WorkplaceID:       workplaceID,
		BaseCity:          city.text,
		DistrictCode:      city.code,
		Status:            StatusActive,
		IsProjectResource: true,
	}
	if req.IsProjectResource != nil {
		emp.IsProjectResource = *req.IsProjectResource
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
	if gender != "" {
		emp.Gender = &gender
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
	emp.HireDate = hireDate
	emp.BirthDate = birthDate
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

	// Number generation and insert share one transaction. The company row is locked first in every case (by the
	// generator, or by LockCompany for an employee with its own number): concurrent creations of the company
	// serialize instead of deadlocking (see company.LockCompany).
	tx, err := s.dbPool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if opt.BeforeInsert != nil {
		if err := opt.BeforeInsert(ctx, tx); err != nil {
			return nil, err
		}
	}
	if emp.EmployeeNo == "" {
		no, err := company.GenerateEmployeeNo(ctx, tx, companyID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrCompanyNotFound // deleted since it was checked
		}
		if err != nil {
			return nil, err
		}
		emp.EmployeeNo = no
	} else if err := company.LockCompany(ctx, tx, companyID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCompanyNotFound // deleted since it was checked
	} else if err != nil {
		return nil, err
	}
	if err := s.repo.createWith(ctx, tx, emp); err != nil {
		return nil, err
	}
	if req.ProjectID != nil {
		// A new person has no other assignments, so there is no share to balance: 100%.
		joinDate := bizdate.Today(time.Now())
		if emp.HireDate != nil {
			joinDate = *emp.HireDate
		}
		var assignmentID int
		if err := tx.QueryRow(ctx, `
			INSERT INTO project_assignments (employee_id, project_id, status, join_date, allocation_pct, created_at, updated_at)
			VALUES ($1, $2, 'active', $3, 100, NOW(), NOW()) RETURNING id`, emp.ID, *req.ProjectID, joinDate).Scan(&assignmentID); err != nil {
			return nil, fmt.Errorf("assign the new employee to the project: %w", err)
		}
		// The history of the assignment is written with it: no record, no assignment.
		if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
			Action: assignmentlog.ActionJoin, EmployeeID: emp.ID, ProjectID: *req.ProjectID, AssignmentID: assignmentID,
			EffectiveDate: &joinDate, After: map[string]any{"allocation_pct": 100, "via": "employee_create"},
			OperatorID: changedBy,
		}); err != nil {
			return nil, fmt.Errorf("log the new employee's assignment: %w", err)
		}
	}
	// The departments belong to the person from the hiring date on, and are written with the person: without an
	// explicit main department, the first one is the main one.
	if len(req.DepartmentIDs) > 0 {
		depts := make([]posting.Dept, 0, len(req.DepartmentIDs))
		for _, deptID := range req.DepartmentIDs {
			depts = append(depts, posting.Dept{DepartmentID: deptID})
		}
		from := bizdate.Today(time.Now())
		if emp.HireDate != nil {
			from = *emp.HireDate
		}
		if err := posting.Apply(ctx, tx, posting.Change{
			EmployeeID:    emp.ID,
			Departments:   depts,
			PrimaryID:     pickPrimaryDept(req.PrimaryDeptID, 0, req.DepartmentIDs),
			EffectiveDate: from,
			Source:        posting.SourceManual,
			Reason:        "新建员工",
			ChangedBy:     changedBy,
		}); err != nil {
			return nil, err
		}
	}
	if opt.AfterInsert != nil {
		if err := opt.AfterInsert(ctx, tx, emp); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	// Create audit log
	remark := "Employee created"
	if opt.AuditRemark != "" {
		remark = opt.AuditRemark
	}
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: emp.ID,
		Action:     "create",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     remark,
	})

	// Reload departments for the response. The write has already succeeded, so
	// a failure here is logged rather than turned into an error response.
	s.loadDepartmentsBestEffort(ctx, emp)
	if err := s.repo.loadCompanies(ctx, emp); err != nil {
		zap.L().Warn("failed to load employee company", zap.Int("employee_id", emp.ID), zap.Error(err))
	}
	if err := s.repo.loadWorkplaces(ctx, emp); err != nil {
		zap.L().Warn("failed to load employee workplace", zap.Int("employee_id", emp.ID), zap.Error(err))
	}
	if err := s.repo.loadDistricts(ctx, emp); err != nil {
		zap.L().Warn("failed to load employee district", zap.Int("employee_id", emp.ID), zap.Error(err))
	}

	return emp, nil
}

// ListOptions returns people for a picker: the same filter and data scope as List, with only the fields a
// picker needs.
func (s *Service) ListOptions(ctx context.Context, filter *EmployeeFilter) ([]*EmployeeOption, error) {
	items, _, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(items))
	for i, e := range items {
		ids[i] = e.ID
	}
	depts, err := s.repo.GetDepartmentsByEmployee(ctx, ids)
	if err != nil {
		return nil, err
	}
	if err := s.repo.loadDistricts(ctx, items...); err != nil {
		return nil, err
	}
	out := make([]*EmployeeOption, 0, len(items))
	for _, e := range items {
		opt := &EmployeeOption{ID: e.ID, Name: e.Name, EmployeeNo: e.EmployeeNo, Status: string(e.Status), DepartmentIDs: []int{},
			DistrictCode: e.DistrictCode, DistrictName: e.DistrictName}
		if e.Position != nil {
			opt.Position = *e.Position
		}
		for i, d := range depts[e.ID] {
			opt.DepartmentIDs = append(opt.DepartmentIDs, d.ID)
			if i == 0 {
				opt.DepartmentName = d.Name
			}
		}
		out = append(out, opt)
	}
	return out, nil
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

// IsEmployeeInManagedProjects reports whether the employee is assigned to a project
// owned or managed by managerEmpID.
func (s *Service) IsEmployeeInManagedProjects(ctx context.Context, employeeID, managerEmpID int) bool {
	return s.repo.IsEmployeeInManagedProjects(ctx, employeeID, managerEmpID)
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
	if err := s.repo.loadCompanies(ctx, emp); err != nil {
		return nil, err
	}
	if err := s.repo.loadWorkplaces(ctx, emp); err != nil {
		return nil, err
	}
	if err := s.repo.loadDistricts(ctx, emp); err != nil {
		return nil, err
	}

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

	if err := s.repo.loadCompanies(ctx, items...); err != nil {
		return nil, err
	}
	if err := s.repo.loadWorkplaces(ctx, items...); err != nil {
		return nil, err
	}
	if err := s.repo.loadProjects(ctx, items...); err != nil {
		return nil, err
	}
	if err := s.repo.loadDistricts(ctx, items...); err != nil {
		return nil, err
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
	gender, err := normalizeGender(req.Gender)
	if err != nil {
		return nil, err
	}
	if err := checkBaseLevel(req.BaseLevel); err != nil {
		return nil, err
	}
	hireDate, err := parseDate("hire_date", req.HireDate)
	if err != nil {
		return nil, err
	}
	birthDate, err := parseDate("birth_date", req.BirthDate)
	if err != nil {
		return nil, err
	}
	// The day the departments of this edit apply from. A day the record cannot tell apart from the ones it already
	// holds is refused there (posting.effectiveDate) rather than clamped or guessed at here.
	deptDate := bizdate.Today(time.Now())
	if req.EffectiveDate != "" {
		day, err := parseDate("effective_date", req.EffectiveDate)
		if err != nil {
			return nil, err
		}
		deptDate = *day
	}

	// Every department must exist before anything is written: the departments are replaced after the employee row
	// is saved, so an unknown one found then would leave the employee saved without their departments.
	if req.DepartmentIDs != nil {
		if err := s.checkDepartments(ctx, *req.DepartmentIDs); err != nil {
			return nil, err
		}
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
	if gender != "" {
		emp.Gender = &gender
	}

	// Update main_department_id
	if req.MainDepartmentID != 0 {
		emp.MainDepartmentID = &req.MainDepartmentID
	}

	// Update hide_mobile (always update since it's a boolean)
	emp.HideMobile = req.HideMobile

	// Internal staff can be kept out of the project input reports; nil = unchanged.
	if req.IsProjectResource != nil && emp.IsProjectResource != *req.IsProjectResource {
		changes = append(changes, AuditLog{
			FieldName: "is_project_resource",
			OldValue:  fmt.Sprint(emp.IsProjectResource),
			NewValue:  fmt.Sprint(*req.IsProjectResource),
		})
		emp.IsProjectResource = *req.IsProjectResource
	}

	// Update hire_date
	if hireDate != nil {
		emp.HireDate = hireDate
	}

	// Update birth_date
	if birthDate != nil {
		emp.BirthDate = birthDate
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

	// Update company (only when provided). employee_no is not editable here.
	companyChanged := req.CompanyID != nil && (emp.CompanyID == nil || *emp.CompanyID != *req.CompanyID)
	if companyChanged {
		ok, err := s.repo.companyExists(ctx, *req.CompanyID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrCompanyNotFound
		}
		old := ""
		if emp.CompanyID != nil {
			old = fmt.Sprint(*emp.CompanyID)
		}
		changes = append(changes, AuditLog{FieldName: "company_id", OldValue: old, NewValue: fmt.Sprint(*req.CompanyID)})
		emp.CompanyID = req.CompanyID
	}

	// Workplace: nil = unchanged, 0 = clear. Any live workplace may be chosen: it no longer has to belong to the
	// employee's company.
	if newWorkplaceID := resolveWorkplace(emp.WorkplaceID, req.WorkplaceID); req.WorkplaceID != nil {
		workplaceChanged := !sameInt(newWorkplaceID, emp.WorkplaceID)
		var newName string
		if newWorkplaceID != nil {
			ref, err := s.repo.workplaceRef(ctx, *newWorkplaceID)
			if err != nil {
				return nil, err
			}
			if err := checkWorkplace(ref, workplaceChanged); err != nil {
				return nil, err
			}
			newName = ref.Name
		}
		if workplaceChanged {
			var oldName string
			if emp.WorkplaceID != nil {
				if oldName, err = s.repo.workplaceName(ctx, *emp.WorkplaceID); err != nil {
					return nil, err
				}
			}
			// Names, not ids: the trail stays readable after a workplace is renamed or deleted.
			changes = append(changes, AuditLog{FieldName: "workplace", OldValue: oldName, NewValue: newName})
		}
		emp.WorkplaceID = newWorkplaceID
	}

	// Base地: the dictionary code and the hand-typed city are exclusive (see selectCity), so a request that mentions
	// either channel resolves both. The trail records it by display name, so a code and a text read as one field.
	if city, changed, err := selectCity(req.DistrictCode, req.BaseCity); err != nil {
		return nil, err
	} else if changed {
		if city.code != nil {
			if err := s.checkDistrict(ctx, *city.code); err != nil {
				return nil, err
			}
		}
		if !sameString(emp.DistrictCode, city.code) || !sameString(emp.BaseCity, city.text) {
			oldName, err := s.cityName(ctx, citySelection{code: emp.DistrictCode, text: emp.BaseCity})
			if err != nil {
				return nil, err
			}
			newName, err := s.cityName(ctx, city)
			if err != nil {
				return nil, err
			}
			changes = append(changes, AuditLog{FieldName: "base_city", OldValue: oldName, NewValue: newName})
		}
		emp.DistrictCode, emp.BaseCity = city.code, city.text
	}

	if err := s.repo.Update(ctx, emp); err != nil {
		return nil, err
	}

	// Update departments if provided (including empty array to remove all)
	if req.DepartmentIDs != nil {

		existingDepts, err := s.repo.GetEmployeeDepartments(ctx, emp.ID)
		if err != nil {
			return nil, err
		}
		existingPrimary := 0
		for _, ed := range existingDepts {
			if ed.IsPrimary {
				existingPrimary = ed.DepartmentID
			}
		}
		// The requested primary wins; otherwise keep the current one if it is still
		// assigned, otherwise fall back to the first department.
		effectivePrimaryDeptID := pickPrimaryDept(req.PrimaryDeptID, existingPrimary, *req.DepartmentIDs)

		// The history says which department left and which one joined, by name, and whether the main department
		// moved: the rows are replaced wholesale, so without this the change is invisible afterwards.
		ids := make([]int, 0, len(existingDepts)+len(*req.DepartmentIDs))
		for _, ed := range existingDepts {
			ids = append(ids, ed.DepartmentID)
		}
		ids = append(ids, *req.DepartmentIDs...)
		names, err := s.repo.departmentNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		wanted := make(map[int]bool, len(*req.DepartmentIDs))
		for _, id := range *req.DepartmentIDs {
			wanted[id] = true
		}
		assigned := make(map[int]bool, len(existingDepts))
		for _, ed := range existingDepts {
			assigned[ed.DepartmentID] = true
			if !wanted[ed.DepartmentID] {
				changes = append(changes, AuditLog{FieldName: "department", OldValue: names[ed.DepartmentID]})
			}
		}
		for _, id := range *req.DepartmentIDs {
			if !assigned[id] {
				changes = append(changes, AuditLog{FieldName: "department", NewValue: names[id]})
			}
		}
		if effectivePrimaryDeptID != existingPrimary {
			changes = append(changes, AuditLog{
				FieldName: "primary_department",
				OldValue:  names[existingPrimary],
				NewValue:  names[effectivePrimaryDeptID],
			})
		}

		// Replace all existing department assignments. The edit has no leader marks of its own: who leads a
		// department is departments.leader_id.
		if err := s.changeDepartments(ctx, emp.ID, changedBy, deptDate, "编辑员工资料", func([]posting.Dept, int) ([]posting.Dept, int) {
			depts := make([]posting.Dept, 0, len(*req.DepartmentIDs))
			for _, deptID := range *req.DepartmentIDs {
				depts = append(depts, posting.Dept{DepartmentID: deptID})
			}
			return depts, effectivePrimaryDeptID
		}); err != nil {
			return nil, err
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
	if err := s.repo.loadWorkplaces(ctx, emp); err != nil {
		zap.L().Warn("failed to load employee workplace", zap.Int("employee_id", emp.ID), zap.Error(err))
	}
	if err := s.repo.loadDistricts(ctx, emp); err != nil {
		zap.L().Warn("failed to load employee district", zap.Int("employee_id", emp.ID), zap.Error(err))
	}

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

	if err := s.checkDepartments(ctx, []int{req.DepartmentID}); err != nil {
		return err
	}

	names, err := s.repo.departmentNames(ctx, []int{req.DepartmentID})
	if err != nil {
		return err
	}

	date, err := departmentChangeDate(req.EffectiveDate)
	if err != nil {
		return err
	}

	// The set to keep is today's set plus this department, and the main department stays as it is unless this one is
	// asked to be it: joining a second department does not move the main one.
	err = s.changeDepartments(ctx, employeeID, changedBy, date, "加入部门", func(current []posting.Dept, primary int) ([]posting.Dept, int) {
		depts := make([]posting.Dept, 0, len(current)+1)
		seen := false
		for _, d := range current {
			if d.DepartmentID == req.DepartmentID {
				seen = true
			}
			depts = append(depts, d)
		}
		if !seen {
			depts = append(depts, posting.Dept{DepartmentID: req.DepartmentID})
		}
		if req.IsPrimary {
			primary = req.DepartmentID
		}
		return depts, primary
	})
	if err != nil {
		return err
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID,
		Action:     "assign_department",
		FieldName:  "department",
		NewValue:   names[req.DepartmentID],
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
	})

	return nil
}

// changeDepartments changes a person's departments as of date, in a transaction of its own: the current set is read
// there and the change written there, so the record and the current view are written together and two callers cannot
// overwrite each other's departments. build is given today's set and main department and returns the set to keep.
func (s *Service) changeDepartments(ctx context.Context, employeeID int, changedBy string, date time.Time, reason string,
	build func(current []posting.Dept, primary int) ([]posting.Dept, int)) error {
	tx, err := s.dbPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	current, primary, err := posting.Current(ctx, tx, employeeID)
	if err != nil {
		return err
	}
	depts, primaryAfter := build(current, primary)

	if err := posting.Apply(ctx, tx, posting.Change{
		EmployeeID:    employeeID,
		Departments:   depts,
		PrimaryID:     primaryAfter,
		EffectiveDate: date,
		Source:        posting.SourceManual,
		Reason:        reason,
		ChangedBy:     changedBy,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// departmentChangeDate is the day a department change applies from: today unless the request named a day. A day the
// record cannot tell apart from the ones it already holds is refused there (posting.effectiveDate) rather than
// clamped or guessed at here.
func departmentChangeDate(effectiveDate string) (time.Time, error) {
	if effectiveDate == "" {
		return bizdate.Today(time.Now()), nil
	}
	day, err := parseDate("effective_date", effectiveDate)
	if err != nil {
		return time.Time{}, err
	}
	return *day, nil
}

// checkDepartments returns ErrDepartmentNotFound (with the id) for the first id that is not a live department.
func (s *Service) checkDepartments(ctx context.Context, ids []int) error {
	missing, err := s.repo.missingDepartment(ctx, ids)
	if err != nil {
		return err
	}
	if missing != 0 {
		return ErrDepartmentNotFound.With("id", missing)
	}
	return nil
}

// RemoveDepartment removes employee from a department
func (s *Service) RemoveDepartment(ctx context.Context, employeeID, departmentID int, effectiveDate, changedBy string) error {
	names, err := s.repo.departmentNames(ctx, []int{departmentID})
	if err != nil {
		return err
	}

	date, err := departmentChangeDate(effectiveDate)
	if err != nil {
		return err
	}

	err = s.changeDepartments(ctx, employeeID, changedBy, date, "移出部门", func(current []posting.Dept, primary int) ([]posting.Dept, int) {
		depts := make([]posting.Dept, 0, len(current))
		for _, d := range current {
			if d.DepartmentID != departmentID {
				depts = append(depts, d)
			}
		}
		if primary == departmentID {
			primary = 0 // the main department left: nobody is the main one, as before
		}
		return depts, primary
	})
	if err != nil {
		return err
	}

	// Create audit log
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID,
		Action:     "remove_department",
		FieldName:  "department",
		OldValue:   names[departmentID],
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
	})

	return nil
}

// Resign handles employee resignation
func (s *Service) Resign(ctx context.Context, id int, req *ResignRequest, changedBy string) (*ResignResponse, error) {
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

	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > assignmentlog.MaxRemarkLength {
		return nil, apperrors.TooLong("reason", assignmentlog.MaxRemarkLength)
	}

	res, err := s.repo.resign(ctx, id, resignDate, reason, req.ReturnAssets, changedBy)
	if err != nil {
		return nil, err
	}
	emp.Status = StatusResigned
	emp.ResignDate = &resignDate

	// Reload departments for the response. The write has already succeeded, so
	// a failure here is logged rather than turned into an error response.
	s.loadDepartmentsBestEffort(ctx, emp)

	return &ResignResponse{Employee: emp, EndedAssignments: res.EndedAssignments, ReturnedAssets: res.ReturnedAssets}, nil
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

// Import bulk-imports employees. If overwrite=false, existing employee_nos are skipped while new rows are created.
// If overwrite=true, existing records are updated.
func (s *Service) Import(ctx context.Context, req *ImportRequest, changedBy string, scopes ...ImportScope) (*ImportResult, error) {
	var scope ImportScope
	if len(scopes) > 0 {
		scope = scopes[0]
	}
	allowedDepts := make(map[int]bool, len(scope.DepartmentIDs))
	for _, id := range scope.DepartmentIDs {
		allowedDepts[id] = true
	}

	result := &ImportResult{Total: len(req.Rows)}

	// Rows with a role only merge a tech stack into an existing employee; they are matched by name.
	var roleNames []string
	for _, row := range req.Rows {
		if strings.TrimSpace(row.Role) != "" {
			roleNames = append(roleNames, NormalizeRoleName(row.Name))
		}
	}
	var roleTargets map[string][]*techStackTarget
	if len(roleNames) > 0 {
		var err error
		if roleTargets, err = s.repo.techStackTargets(ctx, roleNames); err != nil {
			return nil, err
		}
	}

	// Collect all employee_nos to check duplicates in one query
	nos := make([]string, 0, len(req.Rows))
	for _, row := range req.Rows {
		if row.EmployeeNo != "" && strings.TrimSpace(row.Role) == "" {
			nos = append(nos, row.EmployeeNo)
		}
	}
	existing, err := s.repo.GetByEmployeeNos(ctx, nos)
	if err != nil {
		return nil, err
	}

	if !req.Overwrite && len(existing) > 0 {
		dups := make([]string, 0, len(existing))
		for no := range existing {
			dups = append(dups, no)
		}
		result.Duplicates = dups
	}

	// Workplaces are read once for the whole import and matched by name: names are unique across all of them.
	var workplaces importWorkplaces
	for _, row := range req.Rows {
		if strings.TrimSpace(row.Workplace) != "" {
			if workplaces, err = s.repo.importWorkplaces(ctx); err != nil {
				return nil, err
			}
			break
		}
	}

	for _, row := range req.Rows {
		if strings.TrimSpace(row.Role) != "" {
			s.importRoleRow(ctx, &row, roleTargets, scope, changedBy, result)
			continue
		}
		r := ImportResultRow{EmployeeNo: row.EmployeeNo, Name: row.Name}
		if row.Name == "" {
			r.fail(ErrEmployeeNameRequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if err := checkImportLengths(&row); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		// Rows without employee_no are always new employees (number generated by Create).
		emp, exists := existing[row.EmployeeNo]
		isUpdate := row.EmployeeNo != "" && exists && req.Overwrite
		isSkip := row.EmployeeNo != "" && exists && !req.Overwrite

		// Department data_scope enforcement: department-scoped callers may only assign departments in their scope,
		// and may only overwrite employees who already belong to their scope.
		if !isSkip && scope.DataScope == "department" {
			outOfScope := false
			for _, deptID := range row.DepartmentIDs {
				if !allowedDepts[deptID] {
					outOfScope = true
					break
				}
			}
			if !outOfScope && isUpdate && !s.IsEmployeeInDepartments(ctx, emp.ID, scope.DepartmentIDs) {
				outOfScope = true
			}
			if outOfScope {
				r.fail(apperrors.Forbidden)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
		} else if !isSkip && scope.DataScope == "own" {
			r.fail(apperrors.Forbidden)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		// A workplace cell is matched by name across all workplaces: it no longer has to belong to the employee's
		// (or a new row's default) company.
		var workplaceID *int
		if text := strings.TrimSpace(row.Workplace); text != "" && !isSkip {
			id, err := workplaces.find(text)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			workplaceID = &id
		}

		if isUpdate {
			// Update
			updateReq := &UpdateEmployeeRequest{
				Name:          row.Name,
				Gender:        row.Gender,
				Email:         row.Email,
				Phone:         row.Phone,
				Telephone:     row.Telephone,
				EnglishName:   row.EnglishName,
				Alias:         row.Alias,
				Position:      row.Position,
				BaseLevel:     row.BaseLevel,
				TechStack:     row.TechStack,
				HireDate:      row.HireDate,
				PrimaryDeptID: row.PrimaryDeptID,
				WorkplaceID:   workplaceID, // nil (empty cell) leaves it unchanged
				DepartmentIDs: func() *[]int {
					if len(row.DepartmentIDs) > 0 {
						return &row.DepartmentIDs
					}
					return nil
				}(),
			}
			// An empty cell leaves the base city as it is, like every other column of an overwrite.
			if city := strings.TrimSpace(row.BaseCity); city != "" {
				updateReq.BaseCity = &city
			}
			if _, err := s.Update(ctx, emp.ID, updateReq, changedBy); err != nil {
				r.fail(importRowError(err, strings.TrimSpace(row.Workplace)))
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else if isSkip {
			r.Action = "skipped"
			result.Skipped++
		} else {
			// Create
			// The import has always created a row whose department ids are not all known without those departments
			// (the dialog warns about them beforehand), unlike Create through the API, which refuses them.
			knownDepts := make([]int, 0, len(row.DepartmentIDs))
			for _, id := range row.DepartmentIDs {
				if missing, err := s.repo.missingDepartment(ctx, []int{id}); err != nil || missing == 0 { // a database error stays: Create reports it
					knownDepts = append(knownDepts, id)
				}
			}
			createReq := &CreateEmployeeRequest{
				Name:          row.Name,
				EmployeeNo:    row.EmployeeNo,
				WeComUserID:   row.WeComUserID,
				Gender:        row.Gender,
				Email:         row.Email,
				Phone:         row.Phone,
				Telephone:     row.Telephone,
				EnglishName:   row.EnglishName,
				Alias:         row.Alias,
				Position:      row.Position,
				BaseLevel:     row.BaseLevel,
				TechStack:     row.TechStack,
				HireDate:      row.HireDate,
				DepartmentIDs: knownDepts,
				PrimaryDeptID: row.PrimaryDeptID,
				WorkplaceID:   workplaceID,
				BaseCity:      row.BaseCity,
			}
			if created, err := s.Create(ctx, createReq, changedBy); err != nil {
				r.fail(importRowError(err, strings.TrimSpace(row.Workplace)))
				result.Errors++
			} else {
				r.EmployeeNo = created.EmployeeNo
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

	// Create new in the WeCom-synced company with a generated employee_no.
	companyID, err := company.SyncedCompanyID(ctx, s.dbPool)
	if err != nil {
		return nil, err
	}
	if companyID == 0 {
		return nil, ErrCompanyRequired
	}
	emp := &Employee{
		Name:        name,
		CompanyID:   &companyID,
		WeComUserID: &wecomUserID,
		Status:      StatusActive,
	}
	if position != "" {
		emp.Position = &position
	}
	if avatar != "" {
		emp.Avatar = &avatar
	}

	tx, err := s.dbPool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	no, err := company.GenerateEmployeeNo(ctx, tx, companyID)
	if err != nil {
		return nil, err
	}
	emp.EmployeeNo = no
	if err := s.repo.createWith(ctx, tx, emp); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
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

// BaseCitySuggestions returns the options of the Base地 field for the caller's data scope: the maintained
// active cities in list order, then other texts employees already use.
func (s *Service) BaseCitySuggestions(ctx context.Context, scoped bool, deptIDs []int) ([]BaseCitySuggestion, error) {
	listed, err := s.repo.listedBaseCities(ctx)
	if err != nil {
		return nil, err
	}
	used, err := s.repo.baseCityUsage(ctx, scoped, deptIDs)
	if err != nil {
		return nil, err
	}
	return mergeBaseCitySuggestions(listed, used), nil
}

package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/modules/employment"
	"github.com/dgt-saas/backend/internal/pkg/sorting"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository handles employee data access
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository creates a new employee repository
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Create creates a new employee
func (r *Repository) Create(ctx context.Context, emp *Employee) error {
	return r.createWith(ctx, r.pool, emp)
}

// rowQuerier is satisfied by *pgxpool.Pool and pgx.Tx.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *Repository) createWith(ctx context.Context, q rowQuerier, emp *Employee) error {
	query := `
		INSERT INTO employees (
			name, employee_no, wecom_userid, email, phone, telephone, avatar, thumb_avatar, qrcode,
			gender, english_name, alias, position, external_position, main_department_id, hide_mobile,
			base_level, tech_stack, status, hire_date, birth_date, identity_number, address,
			emergency_contact, emergency_phone, company_id, workplace_id, base_city, district_code, is_project_resource, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $31)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := q.QueryRow(ctx, query,
		emp.Name,
		emp.EmployeeNo,
		emp.WeComUserID,
		emp.Email,
		emp.Phone,
		emp.Telephone,
		emp.Avatar,
		emp.ThumbAvatar,
		emp.QRCode,
		emp.Gender,
		emp.EnglishName,
		emp.Alias,
		emp.Position,
		emp.ExternalPosition,
		emp.MainDepartmentID,
		emp.HideMobile,
		emp.BaseLevel,
		emp.TechStack,
		emp.Status,
		emp.HireDate,
		emp.BirthDate,
		emp.IdentityNumber,
		emp.Address,
		emp.EmergencyContact,
		emp.EmergencyPhone,
		emp.CompanyID,
		emp.WorkplaceID,
		emp.BaseCity,
		emp.DistrictCode,
		emp.IsProjectResource,
		now,
	).Scan(&emp.ID, &emp.CreatedAt, &emp.UpdatedAt)

	if err != nil {
		if e := constraintError(err); e != nil {
			return e
		}
		return fmt.Errorf("failed to create employee: %w", err)
	}

	return nil
}

// GetByID gets an employee by ID
func (r *Repository) GetByID(ctx context.Context, id int) (*Employee, error) {
	query := `
		SELECT e.id, e.name, e.employee_no,
			COALESCE(
				NULLIF(e.wecom_userid, ''),
				(SELECT pc.wecom_id FROM wecom_sync_pending_changes pc
				 WHERE pc.entity_type = 'employee' AND pc.local_entity_id = e.id AND pc.change_type <> 'delete'
				 ORDER BY pc.id DESC LIMIT 1)
			) AS wecom_userid,
			e.email, e.phone, e.telephone, e.avatar, e.thumb_avatar, e.qrcode,
			e.gender, e.english_name, e.alias, e.position, e.external_position, e.main_department_id, e.hide_mobile,
			e.base_level, e.tech_stack, e.status, e.hire_date, e.resign_date, e.birth_date, e.identity_number, e.address,
			e.emergency_contact, e.emergency_phone, e.wecom_status, e.company_id, e.workplace_id, e.base_city, e.district_code, e.is_project_resource,
			e.created_at, e.updated_at, e.deleted_at
		FROM employees e
		WHERE e.id = $1 AND e.deleted_at IS NULL
	`

	emp := &Employee{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&emp.ID, &emp.Name, &emp.EmployeeNo, &emp.WeComUserID, &emp.Email, &emp.Phone, &emp.Telephone,
		&emp.Avatar, &emp.ThumbAvatar, &emp.QRCode, &emp.Gender, &emp.EnglishName, &emp.Alias,
		&emp.Position, &emp.ExternalPosition, &emp.MainDepartmentID, &emp.HideMobile,
		&emp.BaseLevel, &emp.TechStack, &emp.Status, &emp.HireDate, &emp.ResignDate, &emp.BirthDate, &emp.IdentityNumber,
		&emp.Address, &emp.EmergencyContact, &emp.EmergencyPhone, &emp.WeComStatus, &emp.CompanyID,
		&emp.WorkplaceID, &emp.BaseCity, &emp.DistrictCode, &emp.IsProjectResource, &emp.CreatedAt, &emp.UpdatedAt, &emp.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get employee: %w", err)
	}

	return emp, nil
}

// GetByEmployeeNo gets an employee by employee number
func (r *Repository) GetByEmployeeNo(ctx context.Context, employeeNo string) (*Employee, error) {
	query := `
		SELECT id, name, employee_no, wecom_userid, email, phone, telephone, avatar, thumb_avatar, qrcode,
			gender, english_name, alias, position, external_position, main_department_id, hide_mobile,
			base_level, tech_stack, status, hire_date, resign_date, birth_date, identity_number, address,
			emergency_contact, emergency_phone, wecom_status, company_id, workplace_id, base_city, district_code, is_project_resource,
			created_at, updated_at, deleted_at
		FROM employees
		WHERE employee_no = $1 AND deleted_at IS NULL
	`

	emp := &Employee{}
	err := r.pool.QueryRow(ctx, query, employeeNo).Scan(
		&emp.ID, &emp.Name, &emp.EmployeeNo, &emp.WeComUserID, &emp.Email, &emp.Phone, &emp.Telephone,
		&emp.Avatar, &emp.ThumbAvatar, &emp.QRCode, &emp.Gender, &emp.EnglishName, &emp.Alias,
		&emp.Position, &emp.ExternalPosition, &emp.MainDepartmentID, &emp.HideMobile,
		&emp.BaseLevel, &emp.TechStack, &emp.Status, &emp.HireDate, &emp.ResignDate, &emp.BirthDate, &emp.IdentityNumber,
		&emp.Address, &emp.EmergencyContact, &emp.EmergencyPhone, &emp.WeComStatus, &emp.CompanyID,
		&emp.WorkplaceID, &emp.BaseCity, &emp.DistrictCode, &emp.IsProjectResource, &emp.CreatedAt, &emp.UpdatedAt, &emp.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get employee by employee_no: %w", err)
	}

	return emp, nil
}

// GetByWeComUserID gets an employee by WeCom user ID
func (r *Repository) GetByWeComUserID(ctx context.Context, wecomUserID string) (*Employee, error) {
	query := `
		SELECT id, name, employee_no, wecom_userid, email, phone, telephone, avatar, thumb_avatar, qrcode,
			gender, english_name, alias, position, external_position, main_department_id, hide_mobile,
			base_level, tech_stack, status, hire_date, resign_date, birth_date, identity_number, address,
			emergency_contact, emergency_phone, wecom_status, company_id, workplace_id, base_city, district_code, is_project_resource,
			created_at, updated_at, deleted_at
		FROM employees
		WHERE wecom_userid = $1 AND deleted_at IS NULL
	`

	emp := &Employee{}
	err := r.pool.QueryRow(ctx, query, wecomUserID).Scan(
		&emp.ID, &emp.Name, &emp.EmployeeNo, &emp.WeComUserID, &emp.Email, &emp.Phone, &emp.Telephone,
		&emp.Avatar, &emp.ThumbAvatar, &emp.QRCode, &emp.Gender, &emp.EnglishName, &emp.Alias,
		&emp.Position, &emp.ExternalPosition, &emp.MainDepartmentID, &emp.HideMobile,
		&emp.BaseLevel, &emp.TechStack, &emp.Status, &emp.HireDate, &emp.ResignDate, &emp.BirthDate, &emp.IdentityNumber,
		&emp.Address, &emp.EmergencyContact, &emp.EmergencyPhone, &emp.WeComStatus, &emp.CompanyID,
		&emp.WorkplaceID, &emp.BaseCity, &emp.DistrictCode, &emp.IsProjectResource, &emp.CreatedAt, &emp.UpdatedAt, &emp.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get employee by wecom_userid: %w", err)
	}

	return emp, nil
}

// The columns the employee list may be sorted by. Department, company, workplace, title and project columns are
// resolved after the page is read, so they are not sortable here.
var employeeSortFields = map[string]string{
	"employee_no": "e.employee_no",
	"name":        "e.name",
	"base_city":   "e.base_city",
	"hire_date":   "e.hire_date",
	"resign_date": "e.resign_date",
	"status": `CASE e.status
		WHEN 'active' THEN 0
		WHEN 'pending' THEN 1
		WHEN 'resigned' THEN 2
		WHEN 'inactive' THEN 3
		ELSE 4
	END`,
}

const employeeDefaultOrder = `CASE e.status
		WHEN 'active' THEN 0
		WHEN 'pending' THEN 1
		WHEN 'resigned' THEN 2
		WHEN 'inactive' THEN 3
		ELSE 4
	END, e.name, e.id`

// List lists employees with filtering
func (r *Repository) List(ctx context.Context, filter *EmployeeFilter) ([]*Employee, int, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "e.deleted_at IS NULL")

	if filter.Name != "" {
		conditions = append(conditions, fmt.Sprintf("e.name ILIKE $%d", argIndex))
		args = append(args, "%"+filter.Name+"%")
		argIndex++
	}

	if filter.EmployeeNo != "" {
		conditions = append(conditions, fmt.Sprintf("e.employee_no ILIKE $%d", argIndex))
		args = append(args, "%"+filter.EmployeeNo+"%")
		argIndex++
	}

	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("e.status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}

	// "On the payroll on a day" is not the same question as the stored status: a resignation dated in the
	// future is already status='resigned'.
	if filter.Employment != "" && filter.Employment != employment.All {
		conditions = append(conditions, employment.Condition("e", filter.Employment))
	}

	if filter.WeComUserID != "" {
		conditions = append(conditions, fmt.Sprintf("e.wecom_userid = $%d", argIndex))
		args = append(args, filter.WeComUserID)
		argIndex++
	}

	if filter.DepartmentID != nil {
		if *filter.DepartmentID == -1 {
			conditions = append(conditions, `NOT EXISTS (
				SELECT 1 FROM employee_departments ed
				JOIN departments d ON d.id = ed.department_id AND d.deleted_at IS NULL
				WHERE ed.employee_id = e.id
			)`)
		} else {
			conditions = append(conditions, fmt.Sprintf(`EXISTS (
				WITH RECURSIVE subdepts AS (
					SELECT id FROM departments WHERE id = $%d AND deleted_at IS NULL
					UNION ALL
					SELECT d.id FROM departments d JOIN subdepts s ON d.parent_id = s.id WHERE d.deleted_at IS NULL
				)
				SELECT 1 FROM employee_departments ed WHERE ed.employee_id = e.id AND ed.department_id IN (SELECT id FROM subdepts)
			)`, argIndex))
			args = append(args, *filter.DepartmentID)
			argIndex++
		}
	}

	if filter.ProjectID != nil {
		if *filter.ProjectID == -1 {
			conditions = append(conditions, `NOT EXISTS (
				SELECT 1 FROM project_assignments pa
				JOIN projects p ON p.id = pa.project_id AND p.deleted_at IS NULL
				WHERE pa.employee_id = e.id AND `+allocation.HeldOn("pa", employment.TodaySQL)+`
			)`)
		} else {
			conditions = append(conditions, fmt.Sprintf(`EXISTS (
				SELECT 1 FROM project_assignments pa
				JOIN projects p ON p.id = pa.project_id AND p.deleted_at IS NULL
				WHERE pa.employee_id = e.id AND pa.project_id = $%d AND `+allocation.HeldOn("pa", employment.TodaySQL)+`
			)`, argIndex))
			args = append(args, *filter.ProjectID)
			argIndex++
		}
	}

	if filter.SelfEmployeeID != nil {
		conditions = append(conditions, fmt.Sprintf(`(
			e.id = $%d OR EXISTS (
				SELECT 1 FROM project_assignments pa
				JOIN projects p ON p.id = pa.project_id AND p.deleted_at IS NULL
				WHERE pa.employee_id = e.id AND pa.deleted_at IS NULL
				  AND (p.owner_id = $%d OR p.project_manager_id = $%d)
			)
		)`, argIndex, argIndex, argIndex))
		args = append(args, *filter.SelfEmployeeID)
		argIndex++
	} else if filter.DeptScoped || len(filter.DepartmentIDs) > 0 {
		deptIDs := filter.DepartmentIDs
		if deptIDs == nil {
			deptIDs = []int{} // scoped to no departments: match nothing
		}
		conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM employee_departments ed WHERE ed.employee_id = e.id AND ed.department_id = ANY($%d))", argIndex))
		args = append(args, deptIDs)
		argIndex++
	}

	if filter.CompanyID != nil {
		conditions = append(conditions, fmt.Sprintf("e.company_id = $%d", argIndex))
		args = append(args, *filter.CompanyID)
		argIndex++
	}

	if filter.WorkplaceID != nil {
		if *filter.WorkplaceID == -1 {
			conditions = append(conditions, "e.workplace_id IS NULL")
		} else {
			conditions = append(conditions, fmt.Sprintf("e.workplace_id = $%d", argIndex))
			args = append(args, *filter.WorkplaceID)
			argIndex++
		}
	}

	// The Base地: nothing at all (the flag, which wins over either channel), or a city. The two channels are
	// exclusive, so asking for a code and a text at once can only match nobody.
	if filter.NoBaseCity {
		conditions = append(conditions, "e.base_city IS NULL AND e.district_code IS NULL")
	} else {
		if city := textkey.Clean(filter.BaseCity); city != "" {
			conditions = append(conditions, fmt.Sprintf("%s = %s", textkey.SQL("e.base_city"), textkey.SQL(fmt.Sprintf("$%d::text", argIndex))))
			args = append(args, city)
			argIndex++
		}
		// A code answers for itself and, when it is a province, for every city under it: that is what storing the
		// code buys over the text (a text can only be matched, never grouped).
		if code := strings.TrimSpace(filter.DistrictCode); code != "" {
			conditions = append(conditions, fmt.Sprintf(`(e.district_code = $%d OR e.district_code IN
				(SELECT d.code FROM districts d WHERE d.parent_code = $%d))`, argIndex, argIndex))
			args = append(args, code)
			argIndex++
		}
	}

	if filter.Gender != "" {
		conditions = append(conditions, fmt.Sprintf("e.gender = $%d", argIndex))
		args = append(args, filter.Gender)
		argIndex++
	}

	if position := textkey.Clean(filter.Position); position != "" {
		conditions = append(conditions, fmt.Sprintf("%s = %s", textkey.SQL("e.position"), textkey.SQL(fmt.Sprintf("$%d::text", argIndex))))
		args = append(args, position)
		argIndex++
	}

	if filter.BaseLevel != "" {
		conditions = append(conditions, fmt.Sprintf("e.base_level = $%d", argIndex))
		args = append(args, filter.BaseLevel)
		argIndex++
	}

	whereClause := strings.Join(conditions, " AND ")

	orderBy, err := sorting.OrderBy(filter.Sort, filter.Order, employeeSortFields, employeeDefaultOrder, "e.id")
	if err != nil {
		return nil, 0, err
	}

	// Get total count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM employees e WHERE %s", whereClause)
	var total int
	err = r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count employees: %w", err)
	}

	// Get paginated results
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	offset := (page - 1) * pageSize
	args = append(args, pageSize, offset)

	listQuery := fmt.Sprintf(`
		SELECT e.id, e.name, e.employee_no,
			COALESCE(
				NULLIF(e.wecom_userid, ''),
				(SELECT pc.wecom_id FROM wecom_sync_pending_changes pc
				 WHERE pc.entity_type = 'employee' AND pc.local_entity_id = e.id AND pc.change_type <> 'delete'
				 ORDER BY pc.id DESC LIMIT 1)
			) AS wecom_userid,
			e.email, e.phone, e.telephone,
			e.avatar, e.thumb_avatar, e.qrcode, e.gender, e.english_name, e.alias,
			e.position, e.external_position, e.main_department_id, e.hide_mobile, e.base_level,
			e.tech_stack, e.status, e.hire_date, e.resign_date, e.birth_date, e.identity_number, e.address,
			e.emergency_contact, e.emergency_phone, e.wecom_status, e.company_id, e.workplace_id, e.base_city, e.district_code, e.is_project_resource,
				e.created_at, e.updated_at, e.deleted_at
		FROM employees e
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, whereClause, orderBy, argIndex, argIndex+1)

	rows, err := r.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list employees: %w", err)
	}
	defer rows.Close()

	employees := make([]*Employee, 0)
	for rows.Next() {
		emp := &Employee{}
		err := rows.Scan(
			&emp.ID, &emp.Name, &emp.EmployeeNo, &emp.WeComUserID, &emp.Email, &emp.Phone, &emp.Telephone,
			&emp.Avatar, &emp.ThumbAvatar, &emp.QRCode, &emp.Gender, &emp.EnglishName, &emp.Alias,
			&emp.Position, &emp.ExternalPosition, &emp.MainDepartmentID, &emp.HideMobile, &emp.BaseLevel,
			&emp.TechStack, &emp.Status, &emp.HireDate, &emp.ResignDate, &emp.BirthDate, &emp.IdentityNumber,
			&emp.Address, &emp.EmergencyContact, &emp.EmergencyPhone, &emp.WeComStatus, &emp.CompanyID,
			&emp.WorkplaceID, &emp.BaseCity, &emp.DistrictCode, &emp.IsProjectResource, &emp.CreatedAt, &emp.UpdatedAt, &emp.DeletedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan employee: %w", err)
		}
		employees = append(employees, emp)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return employees, total, nil
}

// Update updates an employee
func (r *Repository) Update(ctx context.Context, emp *Employee) error {
	query := `
		UPDATE employees
		SET name = $2, email = $3, phone = $4, telephone = $5, avatar = $6, thumb_avatar = $7,
			qrcode = $8, gender = $9, english_name = $10, alias = $11, position = $12,
			external_position = $13, main_department_id = $14, hide_mobile = $15, base_level = $16,
			tech_stack = $17, hire_date = $18, birth_date = $19, identity_number = $20, address = $21,
			emergency_contact = $22, emergency_phone = $23, status = $24, resign_date = $25,
			company_id = $27, workplace_id = $28, base_city = $29, district_code = $31, is_project_resource = $30, updated_at = $26
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.pool.Exec(ctx, query,
		emp.ID, emp.Name, emp.Email, emp.Phone, emp.Telephone, emp.Avatar, emp.ThumbAvatar,
		emp.QRCode, emp.Gender, emp.EnglishName, emp.Alias, emp.Position, emp.ExternalPosition,
		emp.MainDepartmentID, emp.HideMobile, emp.BaseLevel, emp.TechStack, emp.HireDate, emp.BirthDate, emp.IdentityNumber,
		emp.Address, emp.EmergencyContact, emp.EmergencyPhone, emp.Status, emp.ResignDate, now, emp.CompanyID,
		emp.WorkplaceID, emp.BaseCity, emp.IsProjectResource, emp.DistrictCode,
	)

	if err != nil {
		if e := constraintError(err); e != nil {
			return e
		}
		return fmt.Errorf("failed to update employee: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrEmployeeNotFound
	}

	emp.UpdatedAt = now
	return nil
}

// Delete soft deletes an employee
func (r *Repository) Delete(ctx context.Context, id int) error {
	query := `UPDATE employees SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`

	now := time.Now()
	result, err := r.pool.Exec(ctx, query, id, now)

	if err != nil {
		return fmt.Errorf("failed to delete employee: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrEmployeeNotFound
	}

	return nil
}

// listEmployeeDepartmentIDs returns just the department IDs for an employee
// (lightweight, used for data_scope checks).
func (r *Repository) listEmployeeDepartmentIDs(ctx context.Context, employeeID int) []int {
	rows, err := r.pool.Query(ctx, `SELECT department_id FROM employee_departments WHERE employee_id = $1`, employeeID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	return ids
}

// GetEmployeeDepartments gets departments for an employee
func (r *Repository) GetEmployeeDepartments(ctx context.Context, employeeID int) ([]*EmployeeDepartment, error) {
	query := `
		SELECT ed.id, ed.employee_id, ed.department_id, ed.is_primary,
			d.id, d.name
		FROM employee_departments ed
		JOIN departments d ON d.id = ed.department_id
		WHERE ed.employee_id = $1 AND d.deleted_at IS NULL
		ORDER BY ed.is_primary DESC, d.name
	`

	rows, err := r.pool.Query(ctx, query, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get employee departments: %w", err)
	}
	defer rows.Close()

	depts := make([]*EmployeeDepartment, 0)
	for rows.Next() {
		ed := &EmployeeDepartment{Department: &DepartmentInfo{}}
		err := rows.Scan(
			&ed.ID, &ed.EmployeeID, &ed.DepartmentID, &ed.IsPrimary,
			&ed.Department.ID, &ed.Department.Name,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan employee department: %w", err)
		}
		depts = append(depts, ed)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate employee departments: %w", err)
	}

	return depts, nil
}

// CreateAuditLog creates an audit log entry
func (r *Repository) CreateAuditLog(ctx context.Context, log *AuditLog) error {
	query := `
		INSERT INTO employee_audit_logs (employee_id, action, field_name, old_value, new_value, changed_by, changed_at, remark)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`

	err := r.pool.QueryRow(ctx, query,
		log.EmployeeID, log.Action, log.FieldName, log.OldValue, log.NewValue,
		log.ChangedBy, log.ChangedAt, log.Remark,
	).Scan(&log.ID)

	if err != nil {
		return fmt.Errorf("failed to create audit log: %w", err)
	}

	return nil
}

// GetAuditLogs gets audit logs for an employee
func (r *Repository) GetAuditLogs(ctx context.Context, employeeID int, limit int) ([]*AuditLog, error) {
	if limit <= 0 {
		limit = 50
	}

	query := `
		SELECT id, employee_id, action, field_name, old_value, new_value, changed_by, changed_at, remark
		FROM employee_audit_logs
		WHERE employee_id = $1
		ORDER BY changed_at DESC
		LIMIT $2
	`

	rows, err := r.pool.Query(ctx, query, employeeID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get audit logs: %w", err)
	}
	defer rows.Close()

	logs := make([]*AuditLog, 0)
	for rows.Next() {
		log := &AuditLog{}
		err := rows.Scan(
			&log.ID, &log.EmployeeID, &log.Action, &log.FieldName, &log.OldValue,
			&log.NewValue, &log.ChangedBy, &log.ChangedAt, &log.Remark,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan audit log: %w", err)
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return logs, nil
}

// GetByEmployeeNos returns existing employees matching any of the given employee_nos
func (r *Repository) GetByEmployeeNos(ctx context.Context, nos []string) (map[string]*Employee, error) {
	if len(nos) == 0 {
		return map[string]*Employee{}, nil
	}
	placeholders := make([]string, len(nos))
	args := make([]any, len(nos))
	for i, no := range nos {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = no
	}
	query := fmt.Sprintf(`SELECT id, employee_no, name, company_id FROM employees WHERE employee_no IN (%s) AND deleted_at IS NULL`, strings.Join(placeholders, ","))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]*Employee)
	for rows.Next() {
		emp := &Employee{}
		if err := rows.Scan(&emp.ID, &emp.EmployeeNo, &emp.Name, &emp.CompanyID); err != nil {
			return nil, err
		}
		result[emp.EmployeeNo] = emp
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// loadCompanies fills emp.Company for the given employees with one query.
func (r *Repository) loadCompanies(ctx context.Context, emps ...*Employee) error {
	ids := make([]int, 0, len(emps))
	for _, e := range emps {
		if e.CompanyID != nil {
			ids = append(ids, *e.CompanyID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, name, COALESCE(NULLIF(display_name, ''), name) FROM companies WHERE id = ANY($1) AND deleted_at IS NULL`, ids)
	if err != nil {
		return fmt.Errorf("failed to load companies: %w", err)
	}
	defer rows.Close()
	byID := map[int]*CompanyInfo{}
	for rows.Next() {
		ci := &CompanyInfo{}
		if err := rows.Scan(&ci.ID, &ci.Name, &ci.DisplayName); err != nil {
			return err
		}
		byID[ci.ID] = ci
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range emps {
		if e.CompanyID != nil {
			e.Company = byID[*e.CompanyID]
		}
	}
	return nil
}

// companyExists reports whether a non-deleted company with the id exists.
func (r *Repository) projectExists(ctx context.Context, id int) (bool, error) {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&one)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (r *Repository) companyExists(ctx context.Context, id int) (bool, error) {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM companies WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&one)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// GetDepartmentsByEmployee returns the live departments of many employees in one query, primary first.
func (r *Repository) GetDepartmentsByEmployee(ctx context.Context, employeeIDs []int) (map[int][]DepartmentInfo, error) {
	out := make(map[int][]DepartmentInfo, len(employeeIDs))
	if len(employeeIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT ed.employee_id, d.id, d.name
		FROM employee_departments ed JOIN departments d ON d.id = ed.department_id
		WHERE ed.employee_id = ANY($1) AND d.deleted_at IS NULL
		ORDER BY ed.is_primary DESC, ed.department_id`, employeeIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get employee department ids: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var emp int
		var d DepartmentInfo
		if err := rows.Scan(&emp, &d.ID, &d.Name); err != nil {
			return nil, err
		}
		out[emp] = append(out[emp], d)
	}
	return out, rows.Err()
}

// constraintError is the client error for a write the database refused on one of the employees constraints, nil for
// anything else: the workplace does not (or no longer) belong to the employee's company (e.g. under a concurrent
// change), the company is gone, the district code names no dictionary row, the Base地 carries a code and a text at
// once, or the employee number or WeCom account is taken (the unique indexes also cover soft-deleted employees,
// which the checks before the write do not see).
func constraintError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return nil
	}
	switch {
	case pgErr.Code == "23503" && pgErr.ConstraintName == "fk_employees_workplace":
		return ErrWorkplaceNotFound
	case pgErr.Code == "23503" && pgErr.ConstraintName == "employees_company_id_fkey":
		return ErrCompanyNotFound
	case pgErr.Code == "23503" && pgErr.ConstraintName == "employees_district_code_fkey":
		return ErrEmployeeDistrictUnknown
	case pgErr.Code == "23514" && pgErr.ConstraintName == "chk_employees_district_exclusive":
		return ErrEmployeeCityConflict
	case pgErr.Code == "23505" && pgErr.ConstraintName == "employees_employee_no_key":
		return ErrDuplicateEmployeeNo
	case pgErr.Code == "23505" && pgErr.ConstraintName == "employees_wecom_userid_key":
		return ErrDuplicateWeComUserID
	}
	return nil
}

// missingDepartment returns the first of ids that is not a live department (0 = all exist).
func (r *Repository) missingDepartment(ctx context.Context, ids []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id FROM departments WHERE id = ANY($1) AND deleted_at IS NULL`, ids)
	if err != nil {
		return 0, fmt.Errorf("failed to check departments: %w", err)
	}
	defer rows.Close()
	live := map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		live[id] = true
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if !live[id] {
			return id, nil
		}
	}
	return 0, nil
}

// departmentNames returns the names of the given departments, deleted ones included: the change history keeps
// names, so a later rename or deletion does not turn an old row into an id no one can look up.
func (r *Repository) departmentNames(ctx context.Context, ids []int) (map[int]string, error) {
	names := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM departments WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read department names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("failed to scan department name: %w", err)
		}
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate department names: %w", err)
	}
	return names, nil
}

// workplaceRef is what validating an employee's workplace needs.
type workplaceRef struct {
	ID       int
	Name     string
	IsActive bool
}

// workplaceRef reads a non-deleted workplace; nil when there is none.
func (r *Repository) workplaceRef(ctx context.Context, id int) (*workplaceRef, error) {
	w := &workplaceRef{}
	err := r.pool.QueryRow(ctx, `SELECT id, name, is_active FROM workplaces WHERE id = $1 AND deleted_at IS NULL`, id).
		Scan(&w.ID, &w.Name, &w.IsActive)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load workplace: %w", err)
	}
	return w, nil
}

// workplaceName returns the name of a workplace even when it has been deleted since (for the audit trail).
func (r *Repository) workplaceName(ctx context.Context, id int) (string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `SELECT name FROM workplaces WHERE id = $1`, id).Scan(&name)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return name, err
}

// IsEmployeeInManagedProjects reports whether the employee is assigned to at least
// one project owned or managed by managerEmpID.
func (r *Repository) IsEmployeeInManagedProjects(ctx context.Context, employeeID, managerEmpID int) bool {
	if employeeID <= 0 || managerEmpID <= 0 {
		return false
	}
	var one int
	err := r.pool.QueryRow(ctx, `
		SELECT 1 FROM project_assignments pa
		JOIN projects p ON p.id = pa.project_id AND p.deleted_at IS NULL
		WHERE pa.employee_id = $1 AND pa.deleted_at IS NULL
		  AND (p.owner_id = $2 OR p.project_manager_id = $2)
		LIMIT 1
	`, employeeID, managerEmpID).Scan(&one)
	return err == nil
}

// loadWorkplaces fills emp.Workplace for the given employees with one query. A workplace deleted after
// it was picked is still shown (no deleted_at filter) so the field does not silently turn empty.
func (r *Repository) loadWorkplaces(ctx context.Context, emps ...*Employee) error {
	ids := make([]int, 0, len(emps))
	for _, e := range emps {
		if e.WorkplaceID != nil {
			ids = append(ids, *e.WorkplaceID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM workplaces WHERE id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("failed to load workplaces: %w", err)
	}
	defer rows.Close()
	byID := map[int]*WorkplaceInfo{}
	for rows.Next() {
		wi := &WorkplaceInfo{}
		if err := rows.Scan(&wi.ID, &wi.Name); err != nil {
			return err
		}
		byID[wi.ID] = wi
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range emps {
		if e.WorkplaceID != nil {
			e.Workplace = byID[*e.WorkplaceID]
		}
	}
	return nil
}

// loadProjects fills emp.Projects with each employee's assignments held today, using one query. Projects that
// were deleted are left out, and so is an assignment that has ended or has not started yet.
func (r *Repository) loadProjects(ctx context.Context, emps ...*Employee) error {
	byEmp := make(map[int]*Employee, len(emps))
	ids := make([]int, 0, len(emps))
	for _, e := range emps {
		byEmp[e.ID] = e
		ids = append(ids, e.ID)
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT pa.employee_id, pa.id, p.id, p.name, COALESCE(p.code, ''), COALESCE(pa.allocation_pct, 0),
			COALESCE(pa.role, ''), to_char(pa.join_date, 'YYYY-MM-DD')
		FROM project_assignments pa
		JOIN projects p ON p.id = pa.project_id AND p.deleted_at IS NULL
		WHERE pa.employee_id = ANY($1) AND `+allocation.HeldOn("pa", employment.TodaySQL)+`
		ORDER BY pa.employee_id, pa.join_date, pa.id`, ids)
	if err != nil {
		return fmt.Errorf("failed to load employee projects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var empID int
		pi := &ProjectInfo{}
		if err := rows.Scan(&empID, &pi.AssignmentID, &pi.ID, &pi.Name, &pi.Code, &pi.AllocationPct, &pi.Role, &pi.JoinDate); err != nil {
			return err
		}
		if e := byEmp[empID]; e != nil {
			e.Projects = append(e.Projects, pi)
		}
	}
	return rows.Err()
}

// districtExists reports whether code names a live row of the dictionary. A row switched off (is_active) is not a
// reason to refuse a code somebody already has, so only deletion counts here.
func (r *Repository) districtExists(ctx context.Context, code string) (bool, error) {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM districts WHERE code = $1 AND deleted_at IS NULL`, code).Scan(&one)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// districtDisplayNames reads the display name of each dictionary code: "省 / 市" for a city, the name alone for a
// province (北京, 香港). A row deleted after it was picked still answers, like a workplace: the Base地 of an
// employee must not go blank because the dictionary moved on.
func (r *Repository) districtDisplayNames(ctx context.Context, codes []string) (map[string]string, error) {
	names := make(map[string]string, len(codes))
	if len(codes) == 0 {
		return names, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT d.code, CASE WHEN p.code IS NULL THEN d.name ELSE p.name || ' / ' || d.name END
		FROM districts d
		LEFT JOIN districts p ON p.code = d.parent_code
		WHERE d.code = ANY($1)`, codes)
	if err != nil {
		return nil, fmt.Errorf("failed to read district names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code, name string
		if err := rows.Scan(&code, &name); err != nil {
			return nil, fmt.Errorf("failed to scan district name: %w", err)
		}
		names[code] = name
	}
	return names, rows.Err()
}

// loadDistricts fills emp.DistrictName for the given employees with one query.
func (r *Repository) loadDistricts(ctx context.Context, emps ...*Employee) error {
	codes := make([]string, 0, len(emps))
	for _, e := range emps {
		if e.DistrictCode != nil {
			codes = append(codes, *e.DistrictCode)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	names, err := r.districtDisplayNames(ctx, codes)
	if err != nil {
		return err
	}
	for _, e := range emps {
		if e.DistrictCode == nil {
			continue
		}
		if name, ok := names[*e.DistrictCode]; ok {
			n := name
			e.DistrictName = &n
		}
	}
	return nil
}

// baseCityUsage returns the distinct base_city texts of non-deleted employees with how many use each,
// within the department scope when scoped.
func (r *Repository) baseCityUsage(ctx context.Context, scoped bool, deptIDs []int) ([]BaseCitySuggestion, error) {
	q := `SELECT e.base_city, COUNT(*) FROM employees e WHERE e.deleted_at IS NULL AND e.base_city IS NOT NULL`
	var args []any
	if scoped {
		if deptIDs == nil {
			deptIDs = []int{} // scoped to no departments: nobody
		}
		q += ` AND EXISTS (SELECT 1 FROM employee_departments ed WHERE ed.employee_id = e.id AND ed.department_id = ANY($1))`
		args = append(args, deptIDs)
	}
	rows, err := r.pool.Query(ctx, q+` GROUP BY e.base_city`, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to count base cities: %w", err)
	}
	defer rows.Close()
	var out []BaseCitySuggestion
	for rows.Next() {
		var s BaseCitySuggestion
		if err := rows.Scan(&s.Value, &s.Count); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// listedBaseCities returns the maintained active cities in list order.
func (r *Repository) listedBaseCities(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT name FROM base_cities WHERE deleted_at IS NULL AND is_active ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("failed to list base cities: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// importWorkplaces maps the key of a workplace name to its id: names are unique across all workplaces, so a row
// resolves the same way whatever company it lands in.
type importWorkplaces map[string]int

// find resolves the text of an import cell to a workplace by name, ignoring case and whitespace like the unique
// index does (so there is at most one). Inactive workplaces are found too; whether they may be chosen is the
// employee rules' call.
func (m importWorkplaces) find(text string) (int, error) {
	text = strings.TrimSpace(text)
	if id, ok := m[textkey.Key(text)]; ok {
		return id, nil
	}
	return 0, ErrImportWorkplaceNotFound.With("workplace", text)
}

// importWorkplaces reads every live workplace in one query.
func (r *Repository) importWorkplaces(ctx context.Context) (importWorkplaces, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM workplaces WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("failed to load workplaces: %w", err)
	}
	defer rows.Close()
	out := importWorkplaces{}
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[textkey.Key(name)] = id
	}
	return out, rows.Err()
}

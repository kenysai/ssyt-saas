package allocation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Assignment operations

func (r *Repository) CreateAssignment(ctx context.Context, assignment *ProjectAssignment) error {
	query := `
		INSERT INTO project_assignments (employee_id, project_id, role, status, join_date,
			planned_leave, allocation_pct, project_level, notes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		assignment.EmployeeID, assignment.ProjectID, assignment.Role, assignment.Status,
		assignment.JoinDate, assignment.PlannedLeave, assignment.AllocationPct,
		assignment.ProjectLevel, assignment.Notes, now,
	).Scan(&assignment.ID, &assignment.CreatedAt, &assignment.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create assignment: %w", err)
	}
	return nil
}

func (r *Repository) GetAssignmentByID(ctx context.Context, id int) (*ProjectAssignment, error) {
	query := `
		SELECT id, employee_id, project_id, role, status, join_date, leave_date, planned_leave,
			allocation_pct, project_level, notes, created_at, updated_at, deleted_at
		FROM project_assignments WHERE id = $1 AND deleted_at IS NULL
	`

	assignment := &ProjectAssignment{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&assignment.ID, &assignment.EmployeeID, &assignment.ProjectID, &assignment.Role,
		&assignment.Status, &assignment.JoinDate, &assignment.LeaveDate, &assignment.PlannedLeave,
		&assignment.AllocationPct, &assignment.ProjectLevel, &assignment.Notes,
		&assignment.CreatedAt, &assignment.UpdatedAt, &assignment.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	return assignment, nil
}

func (r *Repository) GetAssignmentByEmployeeProject(ctx context.Context, employeeID, projectID int) (*ProjectAssignment, error) {
	query := `
		SELECT id, employee_id, project_id, role, status, join_date, leave_date, planned_leave,
			allocation_pct, project_level, notes, created_at, updated_at, deleted_at
		FROM project_assignments
		WHERE employee_id = $1 AND project_id = $2 AND deleted_at IS NULL
	`

	assignment := &ProjectAssignment{}
	err := r.pool.QueryRow(ctx, query, employeeID, projectID).Scan(
		&assignment.ID, &assignment.EmployeeID, &assignment.ProjectID, &assignment.Role,
		&assignment.Status, &assignment.JoinDate, &assignment.LeaveDate, &assignment.PlannedLeave,
		&assignment.AllocationPct, &assignment.ProjectLevel, &assignment.Notes,
		&assignment.CreatedAt, &assignment.UpdatedAt, &assignment.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get assignment: %w", err)
	}
	return assignment, nil
}

func (r *Repository) ListAssignments(ctx context.Context, filter *AssignmentFilter) ([]*ProjectAssignment, int, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "a.deleted_at IS NULL")

	if filter.EmployeeID != nil {
		conditions = append(conditions, fmt.Sprintf("a.employee_id = $%d", argIndex))
		args = append(args, *filter.EmployeeID)
		argIndex++
	}
	if filter.ProjectID != nil {
		conditions = append(conditions, fmt.Sprintf("a.project_id = $%d", argIndex))
		args = append(args, *filter.ProjectID)
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("a.status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}

	whereClause := strings.Join(conditions, " AND ")

	// Count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM project_assignments a WHERE %s", whereClause)
	var total int
	err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count assignments: %w", err)
	}

	// List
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
		SELECT a.id, a.employee_id, a.project_id, a.role, a.status, a.join_date, a.leave_date,
			a.planned_leave, a.allocation_pct, a.project_level, a.notes, a.created_at, a.updated_at, a.deleted_at
		FROM project_assignments a WHERE %s ORDER BY a.join_date DESC LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	rows, err := r.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list assignments: %w", err)
	}
	defer rows.Close()

	assignments := make([]*ProjectAssignment, 0)
	for rows.Next() {
		a := &ProjectAssignment{}
		err := rows.Scan(
			&a.ID, &a.EmployeeID, &a.ProjectID, &a.Role, &a.Status,
			&a.JoinDate, &a.LeaveDate, &a.PlannedLeave, &a.AllocationPct, &a.ProjectLevel, &a.Notes,
			&a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan assignment: %w", err)
		}
		assignments = append(assignments, a)
	}

	return assignments, total, nil
}

func (r *Repository) ListAssignmentsByEmployee(ctx context.Context, employeeID int, includeLeft bool) ([]*ProjectAssignment, error) {
	query := `
		SELECT id, employee_id, project_id, role, status, join_date, leave_date, planned_leave,
			allocation_pct, notes, created_at, updated_at, deleted_at
		FROM project_assignments
		WHERE employee_id = $1 AND deleted_at IS NULL
	`

	if !includeLeft {
		query += " AND status != 'left'"
	}

	query += " ORDER BY join_date DESC"

	rows, err := r.pool.Query(ctx, query, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to list employee assignments: %w", err)
	}
	defer rows.Close()

	assignments := make([]*ProjectAssignment, 0)
	for rows.Next() {
		a := &ProjectAssignment{}
		err := rows.Scan(
			&a.ID, &a.EmployeeID, &a.ProjectID, &a.Role, &a.Status,
			&a.JoinDate, &a.LeaveDate, &a.PlannedLeave, &a.AllocationPct, &a.Notes,
			&a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan assignment: %w", err)
		}
		assignments = append(assignments, a)
	}

	return assignments, nil
}

func (r *Repository) UpdateAssignment(ctx context.Context, assignment *ProjectAssignment) error {
	query := `
		UPDATE project_assignments SET role = $2, allocation_pct = $3, planned_leave = $4,
			project_level = $5, notes = $6, updated_at = $7
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.pool.Exec(ctx, query,
		assignment.ID, assignment.Role, assignment.AllocationPct,
		assignment.PlannedLeave, assignment.ProjectLevel, assignment.Notes, now,
	)

	if err != nil {
		return fmt.Errorf("failed to update assignment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("assignment not found")
	}

	assignment.UpdatedAt = now
	return nil
}

func (r *Repository) UpdateAssignmentStatus(ctx context.Context, id int, status AssignmentStatus, leaveDate *time.Time) error {
	query := `UPDATE project_assignments SET status = $2, leave_date = $3, updated_at = $4 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.pool.Exec(ctx, query, id, status, leaveDate, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update assignment status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("assignment not found")
	}
	return nil
}

func (r *Repository) DeleteAssignment(ctx context.Context, id int) error {
	query := `UPDATE project_assignments SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.pool.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete assignment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("assignment not found")
	}
	return nil
}

// Adjustment operations

func (r *Repository) CreateAdjustment(ctx context.Context, adjustment *AllocationAdjustment) error {
	query := `
		INSERT INTO allocation_adjustments (assignment_id, employee_id, project_id, month,
			original_pct, adjusted_pct, reason, approved_by, approved_at, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, created_at
	`

	err := r.pool.QueryRow(ctx, query,
		adjustment.AssignmentID, adjustment.EmployeeID, adjustment.ProjectID, adjustment.Month,
		adjustment.OriginalPct, adjustment.AdjustedPct, adjustment.Reason,
		adjustment.ApprovedBy, adjustment.ApprovedAt, adjustment.CreatedBy, adjustment.CreatedAt,
	).Scan(&adjustment.ID, &adjustment.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to create adjustment: %w", err)
	}
	return nil
}

func (r *Repository) GetAdjustmentByID(ctx context.Context, id int) (*AllocationAdjustment, error) {
	query := `
		SELECT id, assignment_id, employee_id, project_id, month, original_pct, adjusted_pct,
			reason, approved_by, approved_at, created_by, created_at
		FROM allocation_adjustments WHERE id = $1
	`

	adj := &AllocationAdjustment{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&adj.ID, &adj.AssignmentID, &adj.EmployeeID, &adj.ProjectID, &adj.Month,
		&adj.OriginalPct, &adj.AdjustedPct, &adj.Reason,
		&adj.ApprovedBy, &adj.ApprovedAt, &adj.CreatedBy, &adj.CreatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get adjustment: %w", err)
	}
	return adj, nil
}

func (r *Repository) ListAdjustments(ctx context.Context, employeeID *int, month *time.Time) ([]*AllocationAdjustment, error) {
	var conditions []string
	var args []any
	argIndex := 1

	if employeeID != nil {
		conditions = append(conditions, fmt.Sprintf("employee_id = $%d", argIndex))
		args = append(args, *employeeID)
		argIndex++
	}
	if month != nil {
		conditions = append(conditions, fmt.Sprintf("month = $%d", argIndex))
		args = append(args, *month)
		argIndex++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT id, assignment_id, employee_id, project_id, month, original_pct, adjusted_pct,
			reason, approved_by, approved_at, created_by, created_at
		FROM allocation_adjustments %s ORDER BY created_at DESC
	`, whereClause)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list adjustments: %w", err)
	}
	defer rows.Close()

	adjustments := make([]*AllocationAdjustment, 0)
	for rows.Next() {
		adj := &AllocationAdjustment{}
		err := rows.Scan(
			&adj.ID, &adj.AssignmentID, &adj.EmployeeID, &adj.ProjectID, &adj.Month,
			&adj.OriginalPct, &adj.AdjustedPct, &adj.Reason,
			&adj.ApprovedBy, &adj.ApprovedAt, &adj.CreatedBy, &adj.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan adjustment: %w", err)
		}
		adjustments = append(adjustments, adj)
	}

	return adjustments, nil
}

func (r *Repository) ApproveAdjustment(ctx context.Context, id int, approvedBy int) error {
	query := `UPDATE allocation_adjustments SET approved_by = $2, approved_at = $3 WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id, approvedBy, time.Now())
	if err != nil {
		return fmt.Errorf("failed to approve adjustment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("adjustment not found")
	}
	return nil
}

// Snapshot operations

func (r *Repository) CreateOrUpdateSnapshot(ctx context.Context, snapshot *AllocationSnapshot) error {
	query := `
		INSERT INTO allocation_snapshots (employee_id, month, total_pct, is_valid, projects, computed_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (employee_id, month) DO UPDATE SET
			total_pct = EXCLUDED.total_pct,
			is_valid = EXCLUDED.is_valid,
			projects = EXCLUDED.projects,
			updated_at = EXCLUDED.updated_at
		RETURNING id, updated_at
	`

	err := r.pool.QueryRow(ctx, query,
		snapshot.EmployeeID, snapshot.Month, snapshot.TotalPct, snapshot.IsValid,
		snapshot.Projects, snapshot.ComputedAt, snapshot.UpdatedAt,
	).Scan(&snapshot.ID, &snapshot.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create/update snapshot: %w", err)
	}
	return nil
}

func (r *Repository) GetSnapshot(ctx context.Context, employeeID int, month time.Time) (*AllocationSnapshot, error) {
	query := `
		SELECT id, employee_id, month, total_pct, is_valid, projects, computed_at, updated_at
		FROM allocation_snapshots WHERE employee_id = $1 AND month = $2
	`

	snap := &AllocationSnapshot{}
	err := r.pool.QueryRow(ctx, query, employeeID, month).Scan(
		&snap.ID, &snap.EmployeeID, &snap.Month, &snap.TotalPct, &snap.IsValid,
		&snap.Projects, &snap.ComputedAt, &snap.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get snapshot: %w", err)
	}
	return snap, nil
}

func (r *Repository) ListSnapshotsByMonth(ctx context.Context, month time.Time) ([]*AllocationSnapshot, error) {
	query := `
		SELECT id, employee_id, month, total_pct, is_valid, projects, computed_at, updated_at
		FROM allocation_snapshots WHERE month = $1 ORDER BY employee_id
	`

	rows, err := r.pool.Query(ctx, query, month)
	if err != nil {
		return nil, fmt.Errorf("failed to list snapshots: %w", err)
	}
	defer rows.Close()

	snapshots := make([]*AllocationSnapshot, 0)
	for rows.Next() {
		snap := &AllocationSnapshot{}
		err := rows.Scan(
			&snap.ID, &snap.EmployeeID, &snap.Month, &snap.TotalPct, &snap.IsValid,
			&snap.Projects, &snap.ComputedAt, &snap.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan snapshot: %w", err)
		}
		snapshots = append(snapshots, snap)
	}

	return snapshots, nil
}

// Related data helpers

func (r *Repository) GetEmployeeInfo(ctx context.Context, employeeID int) (*EmployeeInfo, error) {
	query := `SELECT id, name, employee_no FROM employees WHERE id = $1 AND deleted_at IS NULL`

	info := &EmployeeInfo{}
	err := r.pool.QueryRow(ctx, query, employeeID).Scan(&info.ID, &info.Name, &info.EmployeeNo)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get employee info: %w", err)
	}
	return info, nil
}

func (r *Repository) GetProjectInfo(ctx context.Context, projectID int) (*ProjectInfo, error) {
	query := `SELECT id, name, code FROM projects WHERE id = $1 AND deleted_at IS NULL`

	info := &ProjectInfo{}
	err := r.pool.QueryRow(ctx, query, projectID).Scan(&info.ID, &info.Name, &info.Code)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get project info: %w", err)
	}
	return info, nil
}

func (r *Repository) GetClientInfo(ctx context.Context, clientID int) (*ClientInfo, error) {
	query := `SELECT id, name FROM clients WHERE id = $1 AND deleted_at IS NULL`

	info := &ClientInfo{}
	err := r.pool.QueryRow(ctx, query, clientID).Scan(&info.ID, &info.Name)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get client info: %w", err)
	}
	return info, nil
}

func (r *Repository) ListActiveEmployees(ctx context.Context) ([]*EmployeeInfo, error) {
	query := `SELECT id, name, employee_no FROM employees WHERE status = 'active' AND deleted_at IS NULL ORDER BY name`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list active employees: %w", err)
	}
	defer rows.Close()

	employees := make([]*EmployeeInfo, 0)
	for rows.Next() {
		e := &EmployeeInfo{}
		err := rows.Scan(&e.ID, &e.Name, &e.EmployeeNo)
		if err != nil {
			return nil, fmt.Errorf("failed to scan employee: %w", err)
		}
		employees = append(employees, e)
	}

	return employees, nil
}
func (r *Repository) ListAssignmentsByProject(ctx context.Context, projectID int, includeLeft bool) ([]*ProjectAssignment, error) {
	query := `
		SELECT id, employee_id, project_id, role, status, join_date, leave_date, planned_leave,
			allocation_pct, project_level, notes, created_at, updated_at, deleted_at
		FROM project_assignments
		WHERE project_id = $1 AND deleted_at IS NULL
	`

	if !includeLeft {
		query += " AND status != 'left'"
	}

	query += " ORDER BY join_date DESC"

	rows, err := r.pool.Query(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list project assignments: %w", err)
	}
	defer rows.Close()

	assignments := make([]*ProjectAssignment, 0)
	for rows.Next() {
		a := &ProjectAssignment{}
		err := rows.Scan(
			&a.ID, &a.EmployeeID, &a.ProjectID, &a.Role, &a.Status,
			&a.JoinDate, &a.LeaveDate, &a.PlannedLeave, &a.AllocationPct, &a.ProjectLevel, &a.Notes,
			&a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan assignment: %w", err)
		}
		assignments = append(assignments, a)
	}

	return assignments, nil
}

// Certification operations

func (r *Repository) CreateCertification(ctx context.Context, cert *EmployeeProjectCertification) error {
	query := `
		INSERT INTO employee_project_certifications (employee_id, project_id, level, certified_at, notes, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at
	`

	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		cert.EmployeeID, cert.ProjectID, cert.Level, cert.CertifiedAt, cert.Notes, now,
	).Scan(&cert.ID, &cert.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to create certification: %w", err)
	}
	return nil
}

func (r *Repository) GetCertificationsByEmployee(ctx context.Context, employeeID int) ([]*EmployeeProjectCertification, error) {
	query := `
		SELECT c.id, c.employee_id, c.project_id, c.level, c.certified_at, c.notes, c.created_at, c.updated_at,
			p.id, p.name, p.code
		FROM employee_project_certifications c
		LEFT JOIN projects p ON p.id = c.project_id
		WHERE c.employee_id = $1 AND c.deleted_at IS NULL
		ORDER BY c.project_id, c.certified_at DESC
	`

	rows, err := r.pool.Query(ctx, query, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get certifications: %w", err)
	}
	defer rows.Close()

	certs := make([]*EmployeeProjectCertification, 0)
	for rows.Next() {
		c := &EmployeeProjectCertification{Project: &ProjectInfo{}}
		err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.ProjectID, &c.Level, &c.CertifiedAt, &c.Notes, &c.CreatedAt, &c.UpdatedAt,
			&c.Project.ID, &c.Project.Name, &c.Project.Code,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan certification: %w", err)
		}
		certs = append(certs, c)
	}

	return certs, nil
}

func (r *Repository) GetCertificationsByEmployeeProject(ctx context.Context, employeeID, projectID int) ([]*EmployeeProjectCertification, error) {
	query := `
		SELECT id, employee_id, project_id, level, certified_at, notes, created_at
		FROM employee_project_certifications
		WHERE employee_id = $1 AND project_id = $2
		ORDER BY certified_at DESC
	`

	rows, err := r.pool.Query(ctx, query, employeeID, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get certifications: %w", err)
	}
	defer rows.Close()

	certs := make([]*EmployeeProjectCertification, 0)
	for rows.Next() {
		c := &EmployeeProjectCertification{}
		err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.ProjectID, &c.Level, &c.CertifiedAt, &c.Notes, &c.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan certification: %w", err)
		}
		certs = append(certs, c)
	}

	return certs, nil
}

func (r *Repository) GetCertificationsByProject(ctx context.Context, projectID int) ([]*EmployeeProjectCertification, error) {
	query := `
		SELECT c.id, c.employee_id, c.project_id, c.level, c.certified_at, c.notes, c.created_at, c.updated_at,
			e.id, e.name, e.employee_no
		FROM employee_project_certifications c
		LEFT JOIN employees e ON e.id = c.employee_id
		WHERE c.project_id = $1 AND c.deleted_at IS NULL
		ORDER BY c.level, c.certified_at DESC
	`

	rows, err := r.pool.Query(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get certifications: %w", err)
	}
	defer rows.Close()

	certs := make([]*EmployeeProjectCertification, 0)
	for rows.Next() {
		c := &EmployeeProjectCertification{Employee: &EmployeeInfo{}}
		err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.ProjectID, &c.Level, &c.CertifiedAt, &c.Notes, &c.CreatedAt, &c.UpdatedAt,
			&c.Employee.ID, &c.Employee.Name, &c.Employee.EmployeeNo,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan certification: %w", err)
		}
		certs = append(certs, c)
	}

	return certs, nil
}

func (r *Repository) DeleteCertification(ctx context.Context, id int) error {
	query := `UPDATE employee_project_certifications SET deleted_at = NOW() WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete certification: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("certification not found")
	}
	return nil
}

// Client Certification operations

func (r *Repository) CreateClientCertification(ctx context.Context, cert *EmployeeClientCertification) error {
	query := `
		INSERT INTO employee_client_certifications (employee_id, client_id, level, certified_at, notes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		cert.EmployeeID, cert.ClientID, cert.Level, cert.CertifiedAt, cert.Notes, now, now,
	).Scan(&cert.ID, &cert.CreatedAt, &cert.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create client certification: %w", err)
	}
	return nil
}

func (r *Repository) GetClientCertificationsByEmployee(ctx context.Context, employeeID int) ([]*EmployeeClientCertification, error) {
	query := `
		SELECT c.id, c.employee_id, c.client_id, c.level, c.certified_at, c.notes, c.created_at, c.updated_at,
			cl.id, cl.name
		FROM employee_client_certifications c
		LEFT JOIN clients cl ON cl.id = c.client_id
		WHERE c.employee_id = $1 AND c.deleted_at IS NULL
		ORDER BY c.client_id, c.certified_at DESC
	`

	rows, err := r.pool.Query(ctx, query, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get client certifications: %w", err)
	}
	defer rows.Close()

	certs := make([]*EmployeeClientCertification, 0)
	for rows.Next() {
		c := &EmployeeClientCertification{Client: &ClientInfo{}}
		err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.ClientID, &c.Level, &c.CertifiedAt, &c.Notes, &c.CreatedAt, &c.UpdatedAt,
			&c.Client.ID, &c.Client.Name,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan client certification: %w", err)
		}
		certs = append(certs, c)
	}

	return certs, nil
}

func (r *Repository) GetClientCertificationsByClient(ctx context.Context, clientID int) ([]*EmployeeClientCertification, error) {
	query := `
		SELECT c.id, c.employee_id, c.client_id, c.level, c.certified_at, c.notes, c.created_at, c.updated_at,
			e.id, e.name, e.employee_no
		FROM employee_client_certifications c
		LEFT JOIN employees e ON e.id = c.employee_id
		WHERE c.client_id = $1 AND c.deleted_at IS NULL
		ORDER BY c.level, c.certified_at DESC
	`

	rows, err := r.pool.Query(ctx, query, clientID)
	if err != nil {
		return nil, fmt.Errorf("failed to get client certifications: %w", err)
	}
	defer rows.Close()

	certs := make([]*EmployeeClientCertification, 0)
	for rows.Next() {
		c := &EmployeeClientCertification{Employee: &EmployeeInfo{}}
		err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.ClientID, &c.Level, &c.CertifiedAt, &c.Notes, &c.CreatedAt, &c.UpdatedAt,
			&c.Employee.ID, &c.Employee.Name, &c.Employee.EmployeeNo,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan client certification: %w", err)
		}
		certs = append(certs, c)
	}

	return certs, nil
}

func (r *Repository) GetClientCertificationByID(ctx context.Context, id int) (*EmployeeClientCertification, error) {
	query := `
		SELECT c.id, c.employee_id, c.client_id, c.level, c.certified_at, c.notes, c.created_at, c.updated_at,
			cl.id, cl.name
		FROM employee_client_certifications c
		LEFT JOIN clients cl ON cl.id = c.client_id
		WHERE c.id = $1 AND c.deleted_at IS NULL
	`

	c := &EmployeeClientCertification{Client: &ClientInfo{}}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&c.ID, &c.EmployeeID, &c.ClientID, &c.Level, &c.CertifiedAt, &c.Notes, &c.CreatedAt, &c.UpdatedAt,
		&c.Client.ID, &c.Client.Name,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get client certification: %w", err)
	}

	return c, nil
}

func (r *Repository) UpdateClientCertification(ctx context.Context, id int, level string, certifiedAt time.Time, notes *string) error {
	query := `
		UPDATE employee_client_certifications
		SET level = $2, certified_at = $3, notes = $4, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`
	result, err := r.pool.Exec(ctx, query, id, level, certifiedAt, notes)
	if err != nil {
		return fmt.Errorf("failed to update client certification: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("client certification not found")
	}
	return nil
}

func (r *Repository) DeleteClientCertification(ctx context.Context, id int) error {
	query := `UPDATE employee_client_certifications SET deleted_at = NOW() WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete client certification: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("client certification not found")
	}
	return nil
}

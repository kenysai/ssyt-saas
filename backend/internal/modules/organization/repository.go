package organization

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/employment"
	"github.com/dgt-saas/backend/internal/modules/posting"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository handles department data access
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository creates a new department repository
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Create creates a new department
func (r *Repository) Create(ctx context.Context, dept *Department) error {
	query := `
		INSERT INTO departments (name, parent_id, leader_id, wx_dept_id, wx_parent_id, sort_order, department_leader, hide_dept, kind, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		dept.Name,
		dept.ParentID,
		dept.LeaderID,
		dept.WeComID,
		dept.WeComParentID,
		dept.OrderIndex,
		dept.DepartmentLeader,
		dept.HideDept,
		dept.Kind,
		now,
	).Scan(&dept.ID, &dept.CreatedAt, &dept.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create department: %w", err)
	}

	return nil
}

// GetByID gets a department by ID
func (r *Repository) GetByID(ctx context.Context, id int) (*Department, error) {
	query := `
		SELECT id, name, parent_id, leader_id, wx_dept_id, wx_parent_id, sort_order, department_leader, hide_dept, kind, created_at, updated_at, deleted_at
		FROM departments
		WHERE id = $1 AND deleted_at IS NULL
	`

	dept := &Department{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&dept.ID,
		&dept.Name,
		&dept.ParentID,
		&dept.LeaderID,
		&dept.WeComID,
		&dept.WeComParentID,
		&dept.OrderIndex,
		&dept.DepartmentLeader,
		&dept.HideDept,
		&dept.Kind,
		&dept.CreatedAt,
		&dept.UpdatedAt,
		&dept.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get department: %w", err)
	}

	return dept, nil
}

// GetByNameAndParentID gets a department by name under a given parent (nil = root level)
func (r *Repository) GetByNameAndParentID(ctx context.Context, name string, parentID *int) (*Department, error) {
	var query string
	var row pgx.Row
	if parentID == nil {
		query = `
			SELECT id, name, parent_id, leader_id, wx_dept_id, wx_parent_id, sort_order, department_leader, hide_dept, kind, created_at, updated_at, deleted_at
			FROM departments
			WHERE name = $1 AND parent_id IS NULL AND deleted_at IS NULL
		`
		row = r.pool.QueryRow(ctx, query, name)
	} else {
		query = `
			SELECT id, name, parent_id, leader_id, wx_dept_id, wx_parent_id, sort_order, department_leader, hide_dept, kind, created_at, updated_at, deleted_at
			FROM departments
			WHERE name = $1 AND parent_id = $2 AND deleted_at IS NULL
		`
		row = r.pool.QueryRow(ctx, query, name, *parentID)
	}

	dept := &Department{}
	err := row.Scan(
		&dept.ID,
		&dept.Name,
		&dept.ParentID,
		&dept.LeaderID,
		&dept.WeComID,
		&dept.WeComParentID,
		&dept.OrderIndex,
		&dept.DepartmentLeader,
		&dept.HideDept,
		&dept.Kind,
		&dept.CreatedAt,
		&dept.UpdatedAt,
		&dept.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get department by name and parent: %w", err)
	}

	return dept, nil
}

// GetByWeComID gets a department by WeCom ID
func (r *Repository) GetByWeComID(ctx context.Context, wecomID int) (*Department, error) {
	query := `
		SELECT id, name, parent_id, leader_id, wx_dept_id, wx_parent_id, sort_order, department_leader, hide_dept, kind, created_at, updated_at, deleted_at
		FROM departments
		WHERE wx_dept_id = $1 AND deleted_at IS NULL
	`

	dept := &Department{}
	err := r.pool.QueryRow(ctx, query, wecomID).Scan(
		&dept.ID,
		&dept.Name,
		&dept.ParentID,
		&dept.LeaderID,
		&dept.WeComID,
		&dept.WeComParentID,
		&dept.OrderIndex,
		&dept.DepartmentLeader,
		&dept.HideDept,
		&dept.Kind,
		&dept.CreatedAt,
		&dept.UpdatedAt,
		&dept.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get department by wecom_id: %w", err)
	}

	return dept, nil
}

// List lists all departments
func (r *Repository) List(ctx context.Context, filter *DepartmentFilter) ([]*Department, int, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "deleted_at IS NULL")

	if filter.Name != "" {
		conditions = append(conditions, fmt.Sprintf("name ILIKE $%d", argIndex))
		args = append(args, "%"+filter.Name+"%")
		argIndex++
	}

	if filter.ParentID != nil {
		conditions = append(conditions, fmt.Sprintf("parent_id = $%d", argIndex))
		args = append(args, *filter.ParentID)
		argIndex++
	}

	if filter.WeComID != 0 {
		conditions = append(conditions, fmt.Sprintf("wx_dept_id = $%d", argIndex))
		args = append(args, filter.WeComID)
		argIndex++
	}
	if scopeCond, scopeArg, ok := deptScopeCondition(ctx, "departments", argIndex); ok {
		conditions = append(conditions, scopeCond)
		args = append(args, scopeArg)
		argIndex++
	}

	whereClause := strings.Join(conditions, " AND ")

	// Get total count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM departments WHERE %s", whereClause)
	var total int
	err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count departments: %w", err)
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
		SELECT id, name, parent_id, leader_id, wx_dept_id, wx_parent_id, sort_order, department_leader, hide_dept, kind, created_at, updated_at, deleted_at
		FROM departments
		WHERE %s
		ORDER BY sort_order, name
		LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	rows, err := r.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list departments: %w", err)
	}
	defer rows.Close()

	departments := make([]*Department, 0)
	for rows.Next() {
		dept := &Department{}
		err := rows.Scan(
			&dept.ID,
			&dept.Name,
			&dept.ParentID,
			&dept.LeaderID,
			&dept.WeComID,
			&dept.WeComParentID,
			&dept.OrderIndex,
			&dept.DepartmentLeader,
			&dept.HideDept,
			&dept.Kind,
			&dept.CreatedAt,
			&dept.UpdatedAt,
			&dept.DeletedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan department: %w", err)
		}
		departments = append(departments, dept)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return departments, total, nil
}

// deptScopeCondition builds a SQL predicate restricting department table/alias `alias`
// to the caller's data scope (department or own).
func deptScopeCondition(ctx context.Context, alias string, argIndex int) (string, any, bool) {
	if selfEmpID, self := datascope.IsSelf(ctx); self {
		cond := fmt.Sprintf(`(
			EXISTS (
				SELECT 1 FROM employee_departments ed_s
				WHERE ed_s.department_id = %s.id AND ed_s.employee_id = $%d
			) OR EXISTS (
				SELECT 1 FROM employee_departments ed_s
				JOIN project_assignments pa_s ON pa_s.employee_id = ed_s.employee_id AND pa_s.deleted_at IS NULL
				JOIN projects p_s ON p_s.id = pa_s.project_id AND p_s.deleted_at IS NULL
				WHERE ed_s.department_id = %s.id AND (p_s.owner_id = $%d OR p_s.project_manager_id = $%d)
			)
		)`, alias, argIndex, alias, argIndex, argIndex)
		return cond, selfEmpID, true
	}
	if deptIDs, scoped := datascope.From(ctx); scoped {
		return fmt.Sprintf("%s.id = ANY($%d)", alias, argIndex), deptIDs, true
	}
	return "", nil, false
}

// GetTree gets all departments as a tree structure, each with the number of people employed today whose main and
// other departments it is. Usage counts every record instead, because that is what a delete has to move.
func (r *Repository) GetTree(ctx context.Context) ([]*Department, error) {
	whereClause := "d.deleted_at IS NULL"
	var args []any
	if scopeCond, scopeArg, ok := deptScopeCondition(ctx, "d", 1); ok {
		whereClause += " AND " + scopeCond
		args = append(args, scopeArg)
	}

	query := fmt.Sprintf(`
		SELECT d.id, d.name, d.parent_id, d.leader_id, d.wx_dept_id, d.wx_parent_id, d.sort_order, d.department_leader, d.hide_dept, d.kind,
		       d.created_at, d.updated_at, d.deleted_at,
		       (SELECT count(*) FROM employee_departments ed JOIN employees e ON e.id = ed.employee_id
		         WHERE ed.department_id = d.id AND %s)
		FROM departments d
		WHERE %s
		ORDER BY d.sort_order, d.name
	`, employment.EmployedOn("e", employment.TodaySQL), whereClause)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get departments for tree: %w", err)
	}
	defer rows.Close()

	allDepts := make([]*Department, 0)
	deptMap := make(map[int]*Department)

	for rows.Next() {
		dept := &Department{}
		var members int
		err := rows.Scan(
			&dept.ID,
			&dept.Name,
			&dept.ParentID,
			&dept.LeaderID,
			&dept.WeComID,
			&dept.WeComParentID,
			&dept.OrderIndex,
			&dept.DepartmentLeader,
			&dept.HideDept,
			&dept.Kind,
			&dept.CreatedAt,
			&dept.UpdatedAt,
			&dept.DeletedAt,
			&members,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan department: %w", err)
		}
		dept.MemberCount = &members
		allDepts = append(allDepts, dept)
		deptMap[dept.ID] = dept
	}

	// Check for row scan errors
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating department rows: %w", err)
	}

	// Build tree structure; if a scoped department's parent is outside the visible set,
	// promote it to a top-level node so its subtree is not dropped.
	rootDepts := make([]*Department, 0)
	for _, dept := range allDepts {
		if dept.ParentID == nil {
			rootDepts = append(rootDepts, dept)
		} else if parent, ok := deptMap[*dept.ParentID]; ok {
			parent.Children = append(parent.Children, dept)
		} else {
			rootDepts = append(rootDepts, dept)
		}
	}

	return rootDepts, nil
}

// Update updates a department
func (r *Repository) Update(ctx context.Context, dept *Department) error {
	query := `
		UPDATE departments
		SET name = $2, parent_id = $3, leader_id = $4, sort_order = $5, department_leader = $6, hide_dept = $7, kind = $8, updated_at = $9
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.pool.Exec(ctx, query,
		dept.ID,
		dept.Name,
		dept.ParentID,
		dept.LeaderID,
		dept.OrderIndex,
		dept.DepartmentLeader,
		dept.HideDept,
		dept.Kind,
		now,
	)

	if err != nil {
		return fmt.Errorf("failed to update department: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrDepartmentNotFound
	}

	dept.UpdatedAt = now
	return nil
}

// Delete soft deletes a department
func (r *Repository) Delete(ctx context.Context, id int) error {
	query := `
		UPDATE departments
		SET deleted_at = $2
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.pool.Exec(ctx, query, id, now)

	if err != nil {
		return fmt.Errorf("failed to delete department: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrDepartmentNotFound
	}

	return nil
}

// GetChildren gets child departments
func (r *Repository) GetChildren(ctx context.Context, parentID int) ([]*Department, error) {
	query := `
		SELECT id, name, parent_id, leader_id, wx_dept_id, wx_parent_id, sort_order, department_leader, hide_dept, kind, created_at, updated_at, deleted_at
		FROM departments
		WHERE parent_id = $1 AND deleted_at IS NULL
		ORDER BY sort_order, name
	`

	rows, err := r.pool.Query(ctx, query, parentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get child departments: %w", err)
	}
	defer rows.Close()

	departments := make([]*Department, 0)
	for rows.Next() {
		dept := &Department{}
		err := rows.Scan(
			&dept.ID,
			&dept.Name,
			&dept.ParentID,
			&dept.LeaderID,
			&dept.WeComID,
			&dept.WeComParentID,
			&dept.OrderIndex,
			&dept.DepartmentLeader,
			&dept.HideDept,
			&dept.Kind,
			&dept.CreatedAt,
			&dept.UpdatedAt,
			&dept.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan department: %w", err)
		}
		departments = append(departments, dept)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return departments, nil
}

// HasCycle checks if setting parent would create a cycle
func (r *Repository) HasCycle(ctx context.Context, deptID int, newParentID int) (bool, error) {
	// Walk up the tree from newParent to see if we reach deptID
	currentID := newParentID
	maxDepth := 100 // Prevent infinite loops

	for i := 0; i < maxDepth; i++ {
		if currentID == deptID {
			return true, nil // Would create a cycle
		}

		dept, err := r.GetByID(ctx, currentID)
		if err != nil {
			return false, err
		}
		if dept == nil || dept.ParentID == nil {
			break // Reached root or non-existent
		}
		currentID = *dept.ParentID
	}

	return false, nil
}

// GetDepartmentLeader gets the leader info for a department
func (r *Repository) GetDepartmentLeader(ctx context.Context, leaderID int) (*EmployeeInfo, error) {
	// position is optional: someone without one is still a leader
	query := `
		SELECT id, name, employee_no, COALESCE(position, '')
		FROM employees
		WHERE id = $1 AND deleted_at IS NULL
	`

	info := &EmployeeInfo{}
	err := r.pool.QueryRow(ctx, query, leaderID).Scan(
		&info.ID,
		&info.Name,
		&info.EmployeeNo,
		&info.Position,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get department leader: %w", err)
	}

	return info, nil
}

// MoveDepartment sets a department's parent and places it among its new siblings (index nil or out of range = last),
// renumbering their order, all in one transaction.
func (r *Repository) MoveDepartment(ctx context.Context, id int, parentID *int, index *int, kind string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id FROM departments
		WHERE deleted_at IS NULL AND id <> $2 AND parent_id IS NOT DISTINCT FROM $1::int
		ORDER BY sort_order, name, id
	`, parentID, id)
	if err != nil {
		return fmt.Errorf("failed to list the new siblings: %w", err)
	}
	siblings := make([]int, 0)
	for rows.Next() {
		var sid int
		if err := rows.Scan(&sid); err != nil {
			rows.Close()
			return fmt.Errorf("failed to scan a sibling: %w", err)
		}
		siblings = append(siblings, sid)
	}
	rows.Close() // before the next statement on this transaction
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to list the new siblings: %w", err)
	}

	pos := len(siblings)
	if index != nil && *index >= 0 && *index < pos {
		pos = *index
	}
	ordered := make([]int, 0, len(siblings)+1)
	ordered = append(ordered, siblings[:pos]...)
	ordered = append(ordered, id)
	ordered = append(ordered, siblings[pos:]...)

	res, err := tx.Exec(ctx, `UPDATE departments SET parent_id = $2, kind = $3, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id, parentID, kind)
	if err != nil {
		return fmt.Errorf("failed to set the parent: %w", err)
	}
	if res.RowsAffected() == 0 {
		return ErrDepartmentNotFound
	}
	res, err = tx.Exec(ctx, `
		UPDATE departments d SET sort_order = t.ord - 1, updated_at = NOW()
		FROM unnest($1::int[]) WITH ORDINALITY AS t(id, ord)
		WHERE d.id = t.id AND d.deleted_at IS NULL
	`, ordered)
	if err != nil {
		return fmt.Errorf("failed to set the order: %w", err)
	}
	if res.RowsAffected() != int64(len(ordered)) {
		return ErrDepartmentChanged
	}
	return tx.Commit(ctx)
}

// Usage counts what still points at a department.
func (r *Repository) Usage(ctx context.Context, id int) (*DepartmentUsage, error) {
	u := &DepartmentUsage{}
	err := r.pool.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM employee_departments ed JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL
		    WHERE ed.department_id = $1),
		  (SELECT count(*) FROM wecom_department_map WHERE department_id = $1),
		  (SELECT count(*) FROM departments WHERE parent_id = $1 AND deleted_at IS NULL),
		  (SELECT count(*) FROM projects WHERE bu_id = $1 AND deleted_at IS NULL)
	`, id).Scan(&u.Members, &u.Mappings, &u.Children, &u.Projects)
	if err != nil {
		return nil, fmt.Errorf("failed to count what uses the department: %w", err)
	}
	return u, nil
}

// DeleteMovingTo hands everything that pointed at a department over to another one and soft-deletes it, in one
// transaction: its people (someone already in the target is not added twice, and keeps being in it as their main
// department if it was the old one's), and the WeCom departments that stood for it.
func (r *Repository) DeleteMovingTo(ctx context.Context, id, targetID int, changedBy string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Everyone in the old department gets the change in their own record, by name, while both departments can still
	// be read. Someone already in the target did not move and gets no row.
	if _, err := tx.Exec(ctx, `
		INSERT INTO employee_audit_logs (employee_id, action, field_name, old_value, new_value, changed_by, changed_at, remark)
		  SELECT d.employee_id, 'update', 'department', src.name, dst.name, $3, NOW(), '部门合并'
		    FROM employee_departments d
		    JOIN departments src ON src.id = $1
		    JOIN departments dst ON dst.id = $2
		   WHERE d.department_id = $1
		     AND NOT EXISTS (SELECT 1 FROM employee_departments t
		                      WHERE t.department_id = $2 AND t.employee_id = d.employee_id)`, id, targetID, changedBy); err != nil {
		return fmt.Errorf("failed to write the merge into the employees' history: %w", err)
	}

	rows, err := tx.Query(ctx, `SELECT employee_id FROM employee_departments WHERE department_id = $1 ORDER BY employee_id`, id)
	if err != nil {
		return fmt.Errorf("failed to read the department's people: %w", err)
	}
	var employeeIDs []int
	for rows.Next() {
		var employeeID int
		if err := rows.Scan(&employeeID); err != nil {
			rows.Close()
			return fmt.Errorf("failed to read the department's people: %w", err)
		}
		employeeIDs = append(employeeIDs, employeeID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to read the department's people: %w", err)
	}

	// Then, one person at a time: they are in the target from today on and keep the main-department mark they had; a
	// person already in the target stays there.
	today := bizdate.Today(time.Now())
	for _, employeeID := range employeeIDs {
		current, primary, err := posting.Current(ctx, tx, employeeID)
		if err != nil {
			return fmt.Errorf("failed to read the employee's departments: %w", err)
		}
		moved := make([]posting.Dept, 0, len(current))
		inTarget := false
		for _, d := range current {
			if d.DepartmentID == id {
				continue
			}
			if d.DepartmentID == targetID {
				inTarget = true
			}
			moved = append(moved, d)
		}
		if !inTarget {
			moved = append(moved, posting.Dept{DepartmentID: targetID})
		}
		if primary == id {
			primary = targetID
		}
		if err := posting.Apply(ctx, tx, posting.Change{
			EmployeeID:    employeeID,
			Departments:   moved,
			PrimaryID:     primary,
			EffectiveDate: today,
			Source:        posting.SourceManual,
			Reason:        "部门合并",
			ChangedBy:     changedBy,
		}); err != nil {
			return fmt.Errorf("failed to move the department's people: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE wecom_department_map SET department_id = $2 WHERE department_id = $1`, id, targetID); err != nil {
		return fmt.Errorf("failed to hand the department's people over: %w", err)
	}
	res, err := tx.Exec(ctx, `UPDATE departments SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete department: %w", err)
	}
	if res.RowsAffected() == 0 {
		return ErrDepartmentNotFound
	}
	return tx.Commit(ctx)
}

// BatchUpdateSortOrder updates sort_order for multiple departments in a single query
func (r *Repository) BatchUpdateSortOrder(ctx context.Context, items []ReorderItem) error {
	if len(items) == 0 {
		return nil
	}

	// Build arrays for unnest
	ids := make([]int, len(items))
	sortOrders := make([]int, len(items))
	for i, item := range items {
		ids[i] = item.ID
		sortOrders[i] = item.SortOrder
	}

	query := `
		UPDATE departments
		SET sort_order = data.new_sort_order, updated_at = NOW()
		FROM (
			SELECT unnest($1::int[]) as id, unnest($2::int[]) as new_sort_order
		) as data
		WHERE departments.id = data.id AND departments.deleted_at IS NULL
	`

	result, err := r.pool.Exec(ctx, query, ids, sortOrders)
	if err != nil {
		return fmt.Errorf("failed to batch update sort order: %w", err)
	}

	if result.RowsAffected() != int64(len(items)) {
		return ErrDepartmentNotFound
	}

	return nil
}

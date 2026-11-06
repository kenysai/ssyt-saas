package assignmentlog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const itemColumns = `l.id, l.occurred_at, l.action, l.employee_id, l.employee_name, l.employee_no, l.project_id, l.project_name,
	l.to_project_id, l.to_project_name, l.assignment_id, l.related_assignment_ids, l.batch_id::text,
	to_char(l.effective_date, 'YYYY-MM-DD'), l.before, l.after, l.remark, l.operator_id, l.operator_name, l.source`

func scanItem(row pgx.Row) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.OccurredAt, &it.Action, &it.EmployeeID, &it.EmployeeName, &it.EmployeeNo, &it.ProjectID,
		&it.ProjectName, &it.ToProjectID, &it.ToProjectName, &it.AssignmentID, &it.RelatedAssignmentIDs, &it.BatchID,
		&it.EffectiveDate, &it.Before, &it.After, &it.Remark, &it.OperatorID, &it.OperatorName, &it.Source)
	if it.RelatedAssignmentIDs == nil {
		it.RelatedAssignmentIDs = []int{}
	}
	return it, err
}

// List returns one page and the total. A limited request sees the history of the people in its reach and the
// history of the projects in it (as they are now), the same two dimensions as the assignments themselves.
func (r *Repository) List(ctx context.Context, f *Filter) ([]Item, int, error) {
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	like := func(s string) string { return "%" + escapeLike(s) + "%" }

	if cond, scopeArgs := datascope.AssignmentCondition(ctx, "l.employee_id", "l.project_id", len(args)+1); cond != "" {
		args = append(args, scopeArgs...)
		conds = append(conds, cond)
	}
	if f.Project != "" {
		add(`(l.project_name ILIKE ? ESCAPE '\' OR l.to_project_name ILIKE ? ESCAPE '\')`, like(f.Project))
	}
	if f.Employee != "" {
		add(`(l.employee_name ILIKE ? ESCAPE '\' OR l.employee_no ILIKE ? ESCAPE '\')`, like(f.Employee))
	}
	if f.ProjectID != nil {
		add(`(l.project_id = ? OR l.to_project_id = ?)`, *f.ProjectID)
	}
	if f.EmployeeID != nil {
		add(`l.employee_id = ?`, *f.EmployeeID)
	}
	if len(f.Actions) > 0 {
		names := make([]string, len(f.Actions))
		for i, a := range f.Actions {
			names[i] = string(a)
		}
		add(`l.action = ANY(?)`, names)
	}
	if f.From != nil {
		add(`l.occurred_at >= ?`, *f.From)
	}
	if f.To != nil {
		add(`l.occurred_at < ?`, *f.To)
	}
	if f.Operator != "" {
		add(`l.operator_name ILIKE ? ESCAPE '\'`, like(f.Operator))
	}
	if f.Remark != "" {
		add(`l.remark ILIKE ? ESCAPE '\'`, like(f.Remark))
	}
	if f.HasRemark {
		conds = append(conds, `l.remark IS NOT NULL`)
	}
	if f.Source != "" {
		add(`l.source = ?`, f.Source)
	}
	where := "TRUE"
	if len(conds) > 0 {
		where = strings.Join(conds, " AND ")
	}

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM assignment_change_logs l WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count assignment changes: %w", err)
	}

	dir := "ASC"
	if f.Desc {
		dir = "DESC"
	}
	order := "l.occurred_at " + dir + ", l.id " + dir
	if f.Sort == "effective_date" {
		order = "l.effective_date " + dir + " NULLS LAST, l.id " + dir
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT %s FROM assignment_change_logs l WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
		itemColumns, where, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list assignment changes: %w", err)
	}
	defer rows.Close()
	items := make([]Item, 0, f.PageSize)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan assignment change: %w", err)
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

// Get returns one row by id.
func (r *Repository) Get(ctx context.Context, id int64) (*Item, error) {
	it, err := scanItem(r.pool.QueryRow(ctx, `SELECT `+itemColumns+` FROM assignment_change_logs l WHERE l.id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("failed to read assignment change: %w", err)
	}
	return &it, nil
}

// EmployeeVisible reports whether the employee exists and the request may see them.
func (r *Repository) EmployeeVisible(ctx context.Context, employeeID int) (bool, error) {
	q := `SELECT 1 FROM employees e WHERE e.id = $1 AND e.deleted_at IS NULL`
	args := []any{employeeID}
	if ids, scoped := datascope.From(ctx); scoped {
		q += " AND " + datascope.ConditionFor(ctx, "e.id", 2)
		args = append(args, ids)
	}
	var one int
	err := r.pool.QueryRow(ctx, q, args...).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ProjectExists reports whether the project exists. A deleted project still counts: the history of its people stays
// on record, and a remark can still be added to it (the same as for a withdrawn assignment).
func (r *Repository) ProjectExists(ctx context.Context, projectID int) (bool, error) {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $1`, projectID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// AssignmentOwner returns whose assignment it is and on which project. A withdrawn assignment still counts: its
// history stays on record, and a remark can still be added to it.
func (r *Repository) AssignmentOwner(ctx context.Context, assignmentID int) (employeeID, projectID int, found bool, err error) {
	err = r.pool.QueryRow(ctx, `SELECT employee_id, project_id FROM project_assignments WHERE id = $1`, assignmentID).Scan(&employeeID, &projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, false, nil
	}
	return employeeID, projectID, err == nil, err
}

package allocation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/assignmentlog"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Assignment operations

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CreateAssignment inserts a new assignment together with its join log row.
func (r *Repository) CreateAssignment(ctx context.Context, assignment *ProjectAssignment, operator string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := r.insertAssignment(ctx, tx, assignment); err != nil {
		return err
	}
	if err := logJoin(ctx, tx, assignment, logContext{operator: operator}, ""); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) insertAssignment(ctx context.Context, q rowQuerier, assignment *ProjectAssignment) error {
	query := `
		INSERT INTO project_assignments (employee_id, project_id, role, status, join_date,
			planned_leave, allocation_pct, project_level, external_employee_no, business_domain,
			client_contact, mentor_name, notes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := q.QueryRow(ctx, query,
		assignment.EmployeeID, assignment.ProjectID, assignment.Role, assignment.Status,
		assignment.JoinDate, assignment.PlannedLeave, assignment.AllocationPct,
		assignment.ProjectLevel, assignment.ExternalEmployeeNo, assignment.BusinessDomain,
		assignment.ClientContact, assignment.MentorName, assignment.Notes, now,
	).Scan(&assignment.ID, &assignment.CreatedAt, &assignment.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create assignment: %w", err)
	}
	return nil
}

func (r *Repository) GetAssignmentByID(ctx context.Context, id int) (*ProjectAssignment, error) {
	query := `
		SELECT a.id, a.employee_id, a.project_id, a.role, a.status, a.join_date, a.leave_date, a.planned_leave,
			a.allocation_pct, a.project_level, a.external_employee_no, a.business_domain,
			a.client_contact, a.mentor_name, a.notes, a.created_at, a.updated_at, a.deleted_at,
			COALESCE(tn.cnt, 0), tn.latest_content, COALESCE(tn.has_pinned, FALSE)
		FROM project_assignments a
		LEFT JOIN LATERAL (
			SELECT COUNT(*)::int AS cnt,
				(ARRAY_AGG(t.content ORDER BY t.is_pinned DESC, t.event_date DESC, t.id DESC))[1] AS latest_content,
				BOOL_OR(t.is_pinned) AS has_pinned
			FROM assignment_tracking_notes t
			WHERE t.deleted_at IS NULL
			  AND t.employee_id = a.employee_id
			  AND (t.assignment_id = a.id OR (t.assignment_id IS NULL AND t.project_id = a.project_id))
		) tn ON TRUE
		WHERE a.id = $1 AND a.deleted_at IS NULL
	`

	assignment := &ProjectAssignment{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&assignment.ID, &assignment.EmployeeID, &assignment.ProjectID, &assignment.Role,
		&assignment.Status, &assignment.JoinDate, &assignment.LeaveDate, &assignment.PlannedLeave,
		&assignment.AllocationPct, &assignment.ProjectLevel, &assignment.ExternalEmployeeNo,
		&assignment.BusinessDomain, &assignment.ClientContact, &assignment.MentorName,
		&assignment.Notes, &assignment.CreatedAt, &assignment.UpdatedAt, &assignment.DeletedAt,
		&assignment.TrackingNoteCount, &assignment.LatestTrackingNote, &assignment.PinnedTrackingNote,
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
			allocation_pct, project_level, external_employee_no, business_domain,
			client_contact, mentor_name, notes, created_at, updated_at, deleted_at
		FROM project_assignments
		WHERE employee_id = $1 AND project_id = $2 AND deleted_at IS NULL
		ORDER BY (status = 'left'), join_date DESC, id DESC
		LIMIT 1
	`

	assignment := &ProjectAssignment{}
	err := r.pool.QueryRow(ctx, query, employeeID, projectID).Scan(
		&assignment.ID, &assignment.EmployeeID, &assignment.ProjectID, &assignment.Role,
		&assignment.Status, &assignment.JoinDate, &assignment.LeaveDate, &assignment.PlannedLeave,
		&assignment.AllocationPct, &assignment.ProjectLevel, &assignment.ExternalEmployeeNo,
		&assignment.BusinessDomain, &assignment.ClientContact, &assignment.MentorName,
		&assignment.Notes, &assignment.CreatedAt, &assignment.UpdatedAt, &assignment.DeletedAt,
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
	// A department- or own-scoped request sees only the assignments of the people in its scope,
	// plus any assignments belonging to projects where the caller is owner or project manager.
	if ids, scoped := datascope.From(ctx); scoped {
		conditions = append(conditions, datascope.ConditionWithManagedProjects(ctx, "a.employee_id", "a.project_id", argIndex))
		args = append(args, ids)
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
			a.planned_leave, a.allocation_pct, a.project_level, a.external_employee_no, a.business_domain,
			a.client_contact, a.mentor_name, a.notes, a.created_at, a.updated_at, a.deleted_at,
			COALESCE(tn.cnt, 0), tn.latest_content, COALESCE(tn.has_pinned, FALSE)
		FROM project_assignments a
		LEFT JOIN LATERAL (
			SELECT COUNT(*)::int AS cnt,
				(ARRAY_AGG(t.content ORDER BY t.is_pinned DESC, t.event_date DESC, t.id DESC))[1] AS latest_content,
				BOOL_OR(t.is_pinned) AS has_pinned
			FROM assignment_tracking_notes t
			WHERE t.deleted_at IS NULL
			  AND t.employee_id = a.employee_id
			  AND (t.assignment_id = a.id OR (t.assignment_id IS NULL AND t.project_id = a.project_id))
		) tn ON TRUE
		WHERE %s ORDER BY a.join_date DESC LIMIT $%d OFFSET $%d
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
			&a.JoinDate, &a.LeaveDate, &a.PlannedLeave, &a.AllocationPct, &a.ProjectLevel,
			&a.ExternalEmployeeNo, &a.BusinessDomain, &a.ClientContact, &a.MentorName,
			&a.Notes, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
			&a.TrackingNoteCount, &a.LatestTrackingNote, &a.PinnedTrackingNote,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan assignment: %w", err)
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return assignments, total, nil
}

func (r *Repository) ListAssignmentsByEmployee(ctx context.Context, employeeID int, includeLeft bool) ([]*ProjectAssignment, error) {
	query := `
		SELECT id, employee_id, project_id, role, status, join_date, leave_date, planned_leave,
			allocation_pct, project_level, external_employee_no, business_domain,
			client_contact, mentor_name, notes, created_at, updated_at, deleted_at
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
			&a.JoinDate, &a.LeaveDate, &a.PlannedLeave, &a.AllocationPct, &a.ProjectLevel,
			&a.ExternalEmployeeNo, &a.BusinessDomain, &a.ClientContact, &a.MentorName,
			&a.Notes, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan assignment: %w", err)
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return assignments, nil
}

// lockShares reads the current share of the given assignments of an employee and locks the rows, so the "before" in
// the log is the value the update really replaces. It fails when one of them is gone.
func lockShares(ctx context.Context, tx pgx.Tx, employeeID int, ids []int) (map[int]sharePoint, error) {
	out := make(map[int]sharePoint, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id, project_id, allocation_pct FROM project_assignments
		WHERE id = ANY($1) AND employee_id = $2 AND deleted_at IS NULL
		ORDER BY id FOR UPDATE`, ids, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to read allocation_pct: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var p sharePoint
		if err := rows.Scan(&id, &p.projectID, &p.pct); err != nil {
			return nil, fmt.Errorf("failed to read allocation_pct: %w", err)
		}
		out[id] = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			return nil, apperrors.AssignmentNotFound
		}
	}
	return out, nil
}

// sharePoint is the project and share an assignment had before a change.
type sharePoint struct{ projectID, pct int }

// updateSharesTx sets the new shares and logs a rebalance row for each assignment whose share really changed.
func updateSharesTx(ctx context.Context, tx pgx.Tx, employeeID int, shares []AssignmentShare, lc logContext) error {
	ids := make([]int, len(shares))
	for i, s := range shares {
		ids[i] = s.AssignmentID
	}
	before, err := lockShares(ctx, tx, employeeID, ids)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, s := range shares {
		if _, err := tx.Exec(ctx, `
			UPDATE project_assignments SET allocation_pct = $3, updated_at = $4
			WHERE id = $1 AND employee_id = $2 AND deleted_at IS NULL
		`, s.AssignmentID, employeeID, s.AllocationPct, now); err != nil {
			return fmt.Errorf("failed to update allocation_pct: %w", err)
		}
		old := before[s.AssignmentID]
		if old.pct == s.AllocationPct {
			continue
		}
		if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
			Action: assignmentlog.ActionRebalance, EmployeeID: employeeID, ProjectID: old.projectID, AssignmentID: s.AssignmentID,
			BatchID: lc.batch, EffectiveDate: lc.effective, OperatorID: lc.operator,
			Before: map[string]any{"allocation_pct": old.pct}, After: map[string]any{"allocation_pct": s.AllocationPct},
		}); err != nil {
			return err
		}
	}
	return nil
}

// RebalanceAssignments updates allocation_pct of several assignments in one transaction.
func (r *Repository) RebalanceAssignments(ctx context.Context, employeeID int, shares []AssignmentShare, operator string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	batch, err := newBatchID(ctx, tx)
	if err != nil {
		return err
	}
	if err := updateSharesTx(ctx, tx, employeeID, shares, logContext{operator: operator, batch: batch}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// splitShareTx gives an assignment a new share from a date on without touching the months before it: the assignment
// ends on that date and a new period on the same project, with the same role, level and notes, carries the new share.
func (r *Repository) splitShareTx(ctx context.Context, tx pgx.Tx, employeeID int, s AssignmentShare, from time.Time, lc logContext) error {
	old := &ProjectAssignment{}
	err := tx.QueryRow(ctx, `
		SELECT project_id, role, planned_leave, project_level, external_employee_no, business_domain,
			client_contact, mentor_name, notes, allocation_pct
		FROM project_assignments
		WHERE id = $1 AND employee_id = $2 AND status <> $3 AND deleted_at IS NULL
		FOR UPDATE
	`, s.AssignmentID, employeeID, AssignmentStatusLeft).Scan(
		&old.ProjectID, &old.Role, &old.PlannedLeave, &old.ProjectLevel, &old.ExternalEmployeeNo,
		&old.BusinessDomain, &old.ClientContact, &old.MentorName, &old.Notes, &old.AllocationPct,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.AssignmentNotFound
		}
		return fmt.Errorf("failed to read assignment: %w", err)
	}
	oldPct := old.AllocationPct
	if _, err := tx.Exec(ctx, `UPDATE project_assignments SET status = $2, leave_date = $3, updated_at = $4 WHERE id = $1`,
		s.AssignmentID, AssignmentStatusLeft, from, time.Now()); err != nil {
		return fmt.Errorf("failed to end the earlier period: %w", err)
	}
	old.EmployeeID, old.Status, old.JoinDate, old.AllocationPct = employeeID, AssignmentStatusActive, from, s.AllocationPct
	if err := r.insertAssignment(ctx, tx, old); err != nil {
		return err
	}
	return assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
		Action: assignmentlog.ActionRebalance, EmployeeID: employeeID, ProjectID: old.ProjectID, AssignmentID: s.AssignmentID,
		RelatedAssignmentIDs: []int{old.ID}, BatchID: lc.batch, EffectiveDate: lc.effective, OperatorID: lc.operator,
		Before: map[string]any{"allocation_pct": oldPct},
		After:  map[string]any{"allocation_pct": s.AllocationPct, "split": true, "new_assignment_id": old.ID},
	})
}

// JoinWithRebalance rebalances existing assignments and inserts the new one atomically. The shares change from the
// new assignment's join date on: those in split (see sharesToSplit) are cut in two at that date, the others take
// their new share as they are. The join and every changed share are logged in the same transaction under one batch.
func (r *Repository) JoinWithRebalance(ctx context.Context, assignment *ProjectAssignment, shares []AssignmentShare, split map[int]bool, operator string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	batch, err := newBatchID(ctx, tx)
	if err != nil {
		return err
	}
	lc := logContext{operator: operator, batch: batch, effective: &assignment.JoinDate}
	var inPlace []AssignmentShare
	for _, s := range shares {
		if !split[s.AssignmentID] {
			inPlace = append(inPlace, s)
		}
	}
	if err := updateSharesTx(ctx, tx, assignment.EmployeeID, inPlace, lc); err != nil {
		return err
	}
	for _, s := range shares {
		if split[s.AssignmentID] {
			if err := r.splitShareTx(ctx, tx, assignment.EmployeeID, s, assignment.JoinDate, lc); err != nil {
				return err
			}
		}
	}
	if err := r.insertAssignment(ctx, tx, assignment); err != nil {
		return err
	}
	if err := logJoin(ctx, tx, assignment, lc, ""); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// TransferAssignment ends the source assignment on leave and starts the new one(s) in one transaction: either all of it
// happens or none. remaining is the part of the share that stays on the old project (nil when all of it moves). The
// whole move is one log row.
func (r *Repository) TransferAssignment(ctx context.Context, sourceID int, leave time.Time, remaining, target *ProjectAssignment, operator string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Only a running assignment can be moved; a second request for the same one finds it already ended.
	var fromProject, fromPct int
	err = tx.QueryRow(ctx, `
		UPDATE project_assignments SET status = $2, leave_date = $3, updated_at = $4
		WHERE id = $1 AND status <> $2 AND deleted_at IS NULL
		RETURNING project_id, allocation_pct
	`, sourceID, AssignmentStatusLeft, leave, time.Now()).Scan(&fromProject, &fromPct)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAssignmentAlreadyLeft
	}
	if err != nil {
		return fmt.Errorf("failed to end the old assignment: %w", err)
	}
	related := []int{}
	after := map[string]any{"move_pct": target.AllocationPct, "keep_pct": fromPct - target.AllocationPct}
	if remaining != nil {
		if err := r.insertAssignment(ctx, tx, remaining); err != nil {
			return err
		}
		related = append(related, remaining.ID)
		after["remaining_assignment_id"] = remaining.ID
	}
	if err := r.insertAssignment(ctx, tx, target); err != nil {
		return err
	}
	related = append(related, target.ID)
	after["to_assignment_id"] = target.ID
	if target.Role != nil && *target.Role != "" {
		after["role"] = *target.Role
	}
	if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
		Action: assignmentlog.ActionTransfer, EmployeeID: target.EmployeeID, ProjectID: fromProject, ToProjectID: target.ProjectID,
		AssignmentID: sourceID, RelatedAssignmentIDs: related, EffectiveDate: &leave,
		Before: map[string]any{"allocation_pct": fromPct}, After: after,
		Remark: derefOr(target.Notes), OperatorID: operator,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UpdateAssignment saves the editable fields. The values it replaces are read under a row lock, and a row is logged
// only when something really changed.
func (r *Repository) UpdateAssignment(ctx context.Context, assignment *ProjectAssignment, operator string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	old := &ProjectAssignment{}
	err = tx.QueryRow(ctx, `
		SELECT role, allocation_pct, planned_leave, project_level, external_employee_no, business_domain,
			client_contact, mentor_name, notes
		FROM project_assignments WHERE id = $1 AND deleted_at IS NULL FOR UPDATE
	`, assignment.ID).Scan(
		&old.Role, &old.AllocationPct, &old.PlannedLeave, &old.ProjectLevel,
		&old.ExternalEmployeeNo, &old.BusinessDomain, &old.ClientContact, &old.MentorName,
		&old.Notes,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.AssignmentNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to read assignment: %w", err)
	}

	now := time.Now()
	if _, err := tx.Exec(ctx, `
		UPDATE project_assignments SET role = $2, allocation_pct = $3, planned_leave = $4,
			project_level = $5, external_employee_no = $6, business_domain = $7,
			client_contact = $8, mentor_name = $9, notes = $10, updated_at = $11
		WHERE id = $1 AND deleted_at IS NULL
	`, assignment.ID, assignment.Role, assignment.AllocationPct,
		assignment.PlannedLeave, assignment.ProjectLevel, assignment.ExternalEmployeeNo,
		assignment.BusinessDomain, assignment.ClientContact, assignment.MentorName,
		assignment.Notes, now); err != nil {
		return fmt.Errorf("failed to update assignment: %w", err)
	}

	if before, after := diffAssignment(old, assignment); len(after) > 0 {
		if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
			Action: assignmentlog.ActionUpdate, EmployeeID: assignment.EmployeeID, ProjectID: assignment.ProjectID,
			AssignmentID: assignment.ID, Before: before, After: after, OperatorID: operator,
		}); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	assignment.UpdatedAt = now
	return nil
}

// LeaveAssignment ends a running assignment on leaveDate and logs it with the reason. An assignment that already
// left is refused (ErrAssignmentAlreadyLeft) by the statement itself, so two requests that raced past the check in
// the service cannot both leave it, or both be logged.
func (r *Repository) LeaveAssignment(ctx context.Context, id int, leaveDate time.Time, reason, operator string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var employeeID, projectID int
	err = tx.QueryRow(ctx, `
		UPDATE project_assignments SET status = $2, leave_date = $3, updated_at = $4
		WHERE id = $1 AND status <> $2 AND deleted_at IS NULL
		RETURNING employee_id, project_id
	`, id, AssignmentStatusLeft, leaveDate, time.Now()).Scan(&employeeID, &projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		var one int
		if e := tx.QueryRow(ctx, `SELECT 1 FROM project_assignments WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&one); errors.Is(e, pgx.ErrNoRows) {
			return apperrors.AssignmentNotFound
		}
		return ErrAssignmentAlreadyLeft
	}
	if err != nil {
		return fmt.Errorf("failed to update assignment status: %w", err)
	}
	if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
		Action: assignmentlog.ActionLeave, EmployeeID: employeeID, ProjectID: projectID, AssignmentID: id,
		EffectiveDate: &leaveDate, Remark: reason, OperatorID: operator,
		Before: map[string]any{"status": "active", "leave_date": nil},
		After:  map[string]any{"status": "left", "leave_date": dateOnly(leaveDate)},
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// EmployeeInScope reports whether the request may see or manage the employee: always, unless it is limited to the
// people of some departments or self (see package datascope). Under self/own scope, a user who owns or manages any
// project may also inspect and assign employees to their projects, or manage members already on their projects.
func (r *Repository) EmployeeInScope(ctx context.Context, employeeID int) (bool, error) {
	if selfID, self := datascope.IsSelf(ctx); self {
		if selfID <= 0 {
			return false, nil
		}
		if selfID == employeeID {
			return true, nil
		}
		var one int
		err := r.pool.QueryRow(ctx, `
			SELECT 1 FROM projects p
			WHERE p.deleted_at IS NULL
			  AND (p.owner_id = $1 OR p.project_manager_id = $1)
			LIMIT 1
		`, selfID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	}
	ids, scoped := datascope.From(ctx)
	if !scoped {
		return true, nil
	}
	var one int
	err := r.pool.QueryRow(ctx,
		"SELECT 1 FROM employee_departments ed WHERE ed.employee_id = $1 AND ed.department_id = ANY($2) LIMIT 1", employeeID, ids).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// WithdrawAssignment removes a mistaken assignment from every calculation (soft delete) and keeps who
// withdrew it and why. It reports false when there is no live assignment with that id.
func (r *Repository) WithdrawAssignment(ctx context.Context, id int, reason, by string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var employeeID, projectID, pct int
	var status string
	var join time.Time
	var leave *time.Time
	err = tx.QueryRow(ctx, `
		UPDATE project_assignments SET deleted_at = $2, withdrawn_by = $3, withdrawn_reason = $4, updated_at = $2
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING employee_id, project_id, allocation_pct, status, join_date, leave_date`, id, time.Now(), by, reason,
	).Scan(&employeeID, &projectID, &pct, &status, &join, &leave)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to withdraw assignment: %w", err)
	}
	before := map[string]any{"allocation_pct": pct, "join_date": dateOnly(join), "status": status}
	if leave != nil {
		before["leave_date"] = dateOnly(*leave)
	}
	if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
		Action: assignmentlog.ActionWithdraw, EmployeeID: employeeID, ProjectID: projectID, AssignmentID: id,
		Before: before, Remark: reason, OperatorID: by,
	}); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// Adjustment operations

func (r *Repository) CreateAdjustment(ctx context.Context, adjustment *AllocationAdjustment) error {
	query := `
		INSERT INTO allocation_adjustments (assignment_id, employee_id, project_id, month,
			original_pct, adjusted_pct, reason, approved_by, approved_at, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, created_at
	`
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, query,
		adjustment.AssignmentID, adjustment.EmployeeID, adjustment.ProjectID, adjustment.Month,
		adjustment.OriginalPct, adjustment.AdjustedPct, adjustment.Reason,
		adjustment.ApprovedBy, adjustment.ApprovedAt, adjustment.CreatedBy, adjustment.CreatedAt,
	).Scan(&adjustment.ID, &adjustment.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to create adjustment: %w", err)
	}
	if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
		Action: assignmentlog.ActionAdjustmentCreate, EmployeeID: adjustment.EmployeeID, ProjectID: adjustment.ProjectID,
		AssignmentID: adjustment.AssignmentID, EffectiveDate: &adjustment.Month,
		Before: map[string]any{"pct": adjustment.OriginalPct},
		After:  map[string]any{"pct": adjustment.AdjustedPct, "adjustment_id": adjustment.ID, "month": adjustment.Month.Format("2006-01")},
		Remark: adjustment.Reason, OperatorID: adjustment.CreatedBy,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
	if ids, scoped := datascope.From(ctx); scoped {
		conditions = append(conditions, datascope.ConditionWithManagedProjects(ctx, "employee_id", "project_id", argIndex))
		args = append(args, ids)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return adjustments, nil
}

// ApproveAdjustment records the approval once: a second approval is refused so the first approver and time stay.
func (r *Repository) ApproveAdjustment(ctx context.Context, id int, approvedBy *int, operator string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var assignmentID, employeeID, projectID int
	var month time.Time
	err = tx.QueryRow(ctx, `
		UPDATE allocation_adjustments SET approved_by = $2, approved_at = $3
		WHERE id = $1 AND approved_at IS NULL
		RETURNING assignment_id, employee_id, project_id, month`, id, approvedBy, time.Now(),
	).Scan(&assignmentID, &employeeID, &projectID, &month)
	if errors.Is(err, pgx.ErrNoRows) {
		var one int
		if e := tx.QueryRow(ctx, `SELECT 1 FROM allocation_adjustments WHERE id = $1`, id).Scan(&one); errors.Is(e, pgx.ErrNoRows) {
			return ErrAdjustmentNotFound
		}
		return ErrAdjustmentApproved
	}
	if err != nil {
		return fmt.Errorf("failed to approve adjustment: %w", err)
	}
	if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
		Action: assignmentlog.ActionAdjustmentApprove, EmployeeID: employeeID, ProjectID: projectID, AssignmentID: assignmentID,
		EffectiveDate: &month, Before: map[string]any{"approved": false},
		After:      map[string]any{"approved": true, "adjustment_id": id, "month": month.Format("2006-01")},
		OperatorID: operator,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
	query := `
		SELECT p.id, p.name, COALESCE(p.code, ''), COALESCE(p.client_id, 0), COALESCE(c.name, '')
		FROM projects p
		LEFT JOIN clients c ON c.id = p.client_id AND c.deleted_at IS NULL
		WHERE p.id = $1 AND p.deleted_at IS NULL
	`

	info := &ProjectInfo{}
	err := r.pool.QueryRow(ctx, query, projectID).Scan(&info.ID, &info.Name, &info.Code, &info.ClientID, &info.ClientName)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get project info: %w", err)
	}
	return info, nil
}

func (r *Repository) GetDepartmentName(ctx context.Context, departmentID int) (string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `SELECT name FROM departments WHERE id = $1`, departmentID).Scan(&name)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", fmt.Errorf("failed to get department name: %w", err)
	}
	return name, nil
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

// ListEmployeesForMonths returns the project resources who worked during at least one of the given months, with the
// window each month is counted by. Someone who has left is still here for the months they worked: those months'
// allocations do not stop existing because the person moved on. A resigned person without a resign date cannot be put
// in any month, so they are left out rather than counted in all of them.
func (r *Repository) ListEmployeesForMonths(ctx context.Context, months []time.Time) ([]*EmployeeInfo, error) {
	if len(months) == 0 {
		return []*EmployeeInfo{}, nil
	}
	query := `SELECT id, name, employee_no, hire_date, resign_date FROM employees
		WHERE deleted_at IS NULL AND is_project_resource = TRUE
		  AND (status = 'active' OR (status = 'resigned' AND resign_date IS NOT NULL))
		  AND (hire_date IS NULL OR hire_date <= $1)
		  AND (resign_date IS NULL OR resign_date > $2)`
	args := []any{monthEndOf(months[len(months)-1]), monthStartOf(months[0])}
	// Every figure built from this list (the monthly view, the anomalies, who is unallocated) covers only the
	// people a department- or own-scoped request may see (including members of projects managed by the caller).
	if selfID, self := datascope.IsSelf(ctx); self {
		query += ` AND (id = $3 OR EXISTS (
			SELECT 1 FROM project_assignments pa
			JOIN projects p ON p.id = pa.project_id AND p.deleted_at IS NULL
			WHERE pa.employee_id = employees.id AND pa.deleted_at IS NULL
			  AND (p.owner_id = $3 OR p.project_manager_id = $3)
		))`
		args = append(args, selfID)
	} else if ids, scoped := datascope.From(ctx); scoped {
		query += " AND " + datascope.ConditionFor(ctx, "id", 3)
		args = append(args, ids)
	}
	query += " ORDER BY name"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list the employees of the months: %w", err)
	}
	defer rows.Close()

	employees := make([]*EmployeeInfo, 0)
	for rows.Next() {
		e := &EmployeeInfo{}
		err := rows.Scan(&e.ID, &e.Name, &e.EmployeeNo, &e.HireDate, &e.ResignDate)
		if err != nil {
			return nil, fmt.Errorf("failed to scan employee: %w", err)
		}
		employees = append(employees, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return employees, nil
}

// ListEmployedInMonth reads everyone the month counts, of every kind: a month's settlement charges each person who
// was here, so is_project_resource does not filter anyone out, and the figure is the company's own, so the data
// scope does not either. The bounds are the ones employedIn applies - [hire date, resign date) against the month.
func (r *Repository) ListEmployedInMonth(ctx context.Context, month time.Time) ([]*EmployeeInfo, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, employee_no, hire_date, resign_date, COALESCE(base_level, '')
		FROM employees
		WHERE deleted_at IS NULL
		  AND (hire_date IS NULL OR hire_date <= $1)
		  AND (resign_date IS NULL OR resign_date > $2)
		ORDER BY name, id`, monthEndOf(month), monthStartOf(month))
	if err != nil {
		return nil, fmt.Errorf("failed to list the employees of the month: %w", err)
	}
	defer rows.Close()

	employees := make([]*EmployeeInfo, 0)
	for rows.Next() {
		e := &EmployeeInfo{}
		if err := rows.Scan(&e.ID, &e.Name, &e.EmployeeNo, &e.HireDate, &e.ResignDate, &e.BaseLevel); err != nil {
			return nil, fmt.Errorf("failed to scan employee: %w", err)
		}
		employees = append(employees, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return employees, nil
}

// ListAssignmentsOfEmployees reads every assignment of the people in one round trip, soft-deleted ones excluded: a
// month's settlement asks for the whole company, and again for every month already closed when it recomputes them.
func (r *Repository) ListAssignmentsOfEmployees(ctx context.Context, employeeIDs []int) (map[int][]*ProjectAssignment, error) {
	out := make(map[int][]*ProjectAssignment, len(employeeIDs))
	if len(employeeIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, employee_id, project_id, role, status, join_date, leave_date, planned_leave,
			allocation_pct, project_level, external_employee_no, business_domain,
			client_contact, mentor_name, notes, created_at, updated_at, deleted_at
		FROM project_assignments
		WHERE employee_id = ANY($1::int[]) AND deleted_at IS NULL
		ORDER BY employee_id, join_date DESC`, employeeIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to list the assignments of the employees: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		a := &ProjectAssignment{}
		err := rows.Scan(
			&a.ID, &a.EmployeeID, &a.ProjectID, &a.Role, &a.Status,
			&a.JoinDate, &a.LeaveDate, &a.PlannedLeave, &a.AllocationPct, &a.ProjectLevel,
			&a.ExternalEmployeeNo, &a.BusinessDomain, &a.ClientContact, &a.MentorName,
			&a.Notes, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan assignment: %w", err)
		}
		out[a.EmployeeID] = append(out[a.EmployeeID], a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ListStatusOn returns every employee the day counts, within the request's data scope, with the raw total of the
// assignments they hold on it. The two halves of the definition are HeldOn and EmployedOn, so a figure built from this
// list and one built by a report's SQL (which reads the same two conditions) cannot count differently.
func (r *Repository) ListStatusOn(ctx context.Context, day time.Time) ([]EmployeeStatus, error) {
	args := []any{day.Format("2006-01-02")}
	scope := ""
	if ids, scoped := datascope.From(ctx); scoped {
		args = append(args, ids)
		scope = " AND " + datascope.ConditionFor(ctx, "e.id", 2)
	}

	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT e.id, e.is_project_resource, COALESCE(SUM(a.allocation_pct), 0)::int
		FROM employees e
		LEFT JOIN project_assignments a ON a.employee_id = e.id AND %s
		WHERE %s%s
		GROUP BY e.id, e.is_project_resource
		ORDER BY e.id`, HeldOn("a", "$1::date"), EmployedOn("e", "$1::date"), scope), args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list the status of the day: %w", err)
	}
	defer rows.Close()

	statuses := make([]EmployeeStatus, 0)
	for rows.Next() {
		var st EmployeeStatus
		if err := rows.Scan(&st.EmployeeID, &st.IsProjectResource, &st.TotalPct); err != nil {
			return nil, fmt.Errorf("failed to scan the status of the day: %w", err)
		}
		statuses = append(statuses, st)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return statuses, nil
}

func (r *Repository) ListAssignmentsByProject(ctx context.Context, projectID int, includeLeft bool) ([]*ProjectAssignment, error) {
	query := `
		SELECT id, employee_id, project_id, role, status, join_date, leave_date, planned_leave,
			allocation_pct, project_level, external_employee_no, business_domain,
			client_contact, mentor_name, notes, created_at, updated_at, deleted_at
		FROM project_assignments
		WHERE project_id = $1 AND deleted_at IS NULL
	`
	args := []any{projectID}
	if ids, scoped := datascope.From(ctx); scoped {
		query += " AND " + datascope.ConditionWithManagedProjects(ctx, "employee_id", "project_id", 2)
		args = append(args, ids)
	}

	if !includeLeft {
		query += " AND status != 'left'"
	}

	query += " ORDER BY join_date DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list project assignments: %w", err)
	}
	defer rows.Close()

	assignments := make([]*ProjectAssignment, 0)
	for rows.Next() {
		a := &ProjectAssignment{}
		err := rows.Scan(
			&a.ID, &a.EmployeeID, &a.ProjectID, &a.Role, &a.Status,
			&a.JoinDate, &a.LeaveDate, &a.PlannedLeave, &a.AllocationPct, &a.ProjectLevel,
			&a.ExternalEmployeeNo, &a.BusinessDomain, &a.ClientContact, &a.MentorName,
			&a.Notes, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan assignment: %w", err)
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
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

	if isUniqueViolation(err) {
		return ErrCertTaken
	}
	if err != nil {
		return fmt.Errorf("failed to create certification: %w", err)
	}
	return nil
}

func (r *Repository) GetCertificationsByEmployee(ctx context.Context, employeeID int) ([]*EmployeeProjectCertification, error) {
	return r.GetCertificationsByEmployees(ctx, []int{employeeID})
}

// GetCertificationsByEmployees is the project certifications of several employees at once.
func (r *Repository) GetCertificationsByEmployees(ctx context.Context, employeeIDs []int) ([]*EmployeeProjectCertification, error) {
	query := `
		SELECT c.id, c.employee_id, c.project_id, c.level, c.certified_at, c.notes, c.created_at, c.updated_at,
			COALESCE(p.id, 0), COALESCE(p.name, ''), COALESCE(p.code, '')
		FROM employee_project_certifications c
		LEFT JOIN projects p ON p.id = c.project_id
		WHERE c.employee_id = ANY($1) AND c.deleted_at IS NULL
		ORDER BY c.employee_id, c.project_id, c.certified_at DESC
	`

	rows, err := r.pool.Query(ctx, query, employeeIDs)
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
	if err := rows.Err(); err != nil {
		return nil, err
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
	if err := rows.Err(); err != nil {
		return nil, err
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
		return ErrCertNotFound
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

	if isUniqueViolation(err) {
		return ErrClientCertTaken
	}
	if err != nil {
		return fmt.Errorf("failed to create client certification: %w", err)
	}
	return nil
}

func (r *Repository) GetClientCertificationsByEmployee(ctx context.Context, employeeID int) ([]*EmployeeClientCertification, error) {
	return r.GetClientCertificationsByEmployees(ctx, []int{employeeID})
}

// GetClientCertificationsByEmployees is the client certifications of several employees at once.
func (r *Repository) GetClientCertificationsByEmployees(ctx context.Context, employeeIDs []int) ([]*EmployeeClientCertification, error) {
	query := `
		SELECT c.id, c.employee_id, c.client_id, c.level, c.certified_at, c.notes, c.created_at, c.updated_at,
			cl.id, cl.name
		FROM employee_client_certifications c
		LEFT JOIN clients cl ON cl.id = c.client_id
		WHERE c.employee_id = ANY($1) AND c.deleted_at IS NULL
		ORDER BY c.employee_id, c.client_id, c.certified_at DESC
	`

	rows, err := r.pool.Query(ctx, query, employeeIDs)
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
	if err := rows.Err(); err != nil {
		return nil, err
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
	if err := rows.Err(); err != nil {
		return nil, err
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
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrClientCertNotFound
	}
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
		return ErrClientCertNotFound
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
		return ErrClientCertNotFound
	}
	return nil
}

// isUniqueViolation: the row breaks a unique constraint (an employee's certification of a level exists already).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Tracking Note operations

func (r *Repository) ListTrackingNotes(ctx context.Context, filter *TrackingNoteFilter) ([]*AssignmentTrackingNote, error) {
	var conditions []string
	var args []any
	argIdx := 1

	conditions = append(conditions, "t.deleted_at IS NULL")

	if filter.AssignmentID != nil {
		// When filtering by an assignment, also include notes attached to the same (employee, project) pair without an assignment_id.
		conditions = append(conditions, fmt.Sprintf(`(
			t.assignment_id = $%d OR (
				t.assignment_id IS NULL AND EXISTS (
					SELECT 1 FROM project_assignments pa
					WHERE pa.id = $%d AND pa.deleted_at IS NULL
					  AND pa.employee_id = t.employee_id AND pa.project_id = t.project_id
				)
			)
		)`, argIdx, argIdx))
		args = append(args, *filter.AssignmentID)
		argIdx++
	} else {
		if filter.EmployeeID != nil {
			conditions = append(conditions, fmt.Sprintf("t.employee_id = $%d", argIdx))
			args = append(args, *filter.EmployeeID)
			argIdx++
		}
		if filter.ProjectID != nil {
			conditions = append(conditions, fmt.Sprintf("t.project_id = $%d", argIdx))
			args = append(args, *filter.ProjectID)
			argIdx++
		}
	}
	if filter.Category != "" {
		conditions = append(conditions, fmt.Sprintf("t.category = $%d", argIdx))
		args = append(args, filter.Category)
		argIdx++
	}
	if ids, scoped := datascope.From(ctx); scoped {
		conditions = append(conditions, datascope.ConditionWithManagedProjects(ctx, "t.employee_id", "t.project_id", argIdx))
		args = append(args, ids)
		argIdx++
	}

	query := fmt.Sprintf(`
		SELECT t.id, t.employee_id, t.project_id, t.assignment_id, t.category,
			TO_CHAR(t.event_date, 'YYYY-MM-DD'), t.content, t.is_pinned,
			t.created_by, t.updated_by, t.created_at, t.updated_at,
			COALESCE(e.name, ''), COALESCE(e.employee_no, ''), p.name
		FROM assignment_tracking_notes t
		LEFT JOIN employees e ON e.id = t.employee_id
		LEFT JOIN projects p ON p.id = t.project_id
		WHERE %s
		ORDER BY t.is_pinned DESC, t.event_date DESC, t.id DESC
	`, strings.Join(conditions, " AND "))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list tracking notes: %w", err)
	}
	defer rows.Close()

	notes := make([]*AssignmentTrackingNote, 0)
	for rows.Next() {
		n := &AssignmentTrackingNote{}
		if err := rows.Scan(
			&n.ID, &n.EmployeeID, &n.ProjectID, &n.AssignmentID, &n.Category,
			&n.EventDate, &n.Content, &n.IsPinned,
			&n.CreatedBy, &n.UpdatedBy, &n.CreatedAt, &n.UpdatedAt,
			&n.EmployeeName, &n.EmployeeNo, &n.ProjectName,
		); err != nil {
			return nil, fmt.Errorf("failed to scan tracking note: %w", err)
		}
		notes = append(notes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return notes, nil
}

func (r *Repository) GetTrackingNoteByID(ctx context.Context, id int) (*AssignmentTrackingNote, error) {
	query := `
		SELECT t.id, t.employee_id, t.project_id, t.assignment_id, t.category,
			TO_CHAR(t.event_date, 'YYYY-MM-DD'), t.content, t.is_pinned,
			t.created_by, t.updated_by, t.created_at, t.updated_at,
			COALESCE(e.name, ''), COALESCE(e.employee_no, ''), p.name
		FROM assignment_tracking_notes t
		LEFT JOIN employees e ON e.id = t.employee_id
		LEFT JOIN projects p ON p.id = t.project_id
		WHERE t.id = $1 AND t.deleted_at IS NULL
	`
	n := &AssignmentTrackingNote{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&n.ID, &n.EmployeeID, &n.ProjectID, &n.AssignmentID, &n.Category,
		&n.EventDate, &n.Content, &n.IsPinned,
		&n.CreatedBy, &n.UpdatedBy, &n.CreatedAt, &n.UpdatedAt,
		&n.EmployeeName, &n.EmployeeNo, &n.ProjectName,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get tracking note: %w", err)
	}
	return n, nil
}

func (r *Repository) CreateTrackingNote(ctx context.Context, note *AssignmentTrackingNote, eventDate time.Time) error {
	now := time.Now()
	err := r.pool.QueryRow(ctx, `
		INSERT INTO assignment_tracking_notes (
			employee_id, project_id, assignment_id, category, event_date, content, is_pinned,
			created_by, updated_by, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING id, TO_CHAR(event_date, 'YYYY-MM-DD'), created_at, updated_at
	`,
		note.EmployeeID, note.ProjectID, note.AssignmentID, note.Category, eventDate,
		note.Content, note.IsPinned, note.CreatedBy, note.UpdatedBy, now,
	).Scan(&note.ID, &note.EventDate, &note.CreatedAt, &note.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create tracking note: %w", err)
	}
	return nil
}

func (r *Repository) UpdateTrackingNote(ctx context.Context, note *AssignmentTrackingNote, eventDate time.Time) error {
	now := time.Now()
	err := r.pool.QueryRow(ctx, `
		UPDATE assignment_tracking_notes
		SET category = $2, event_date = $3, content = $4, is_pinned = $5, updated_by = $6, updated_at = $7
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING TO_CHAR(event_date, 'YYYY-MM-DD'), updated_at
	`,
		note.ID, note.Category, eventDate, note.Content, note.IsPinned, note.UpdatedBy, now,
	).Scan(&note.EventDate, &note.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTrackingNoteNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to update tracking note: %w", err)
	}
	return nil
}

func (r *Repository) DeleteTrackingNote(ctx context.Context, id int, operator string) error {
	res, err := r.pool.Exec(ctx, `
		UPDATE assignment_tracking_notes
		SET deleted_at = NOW(), updated_by = $2, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, operator)
	if err != nil {
		return fmt.Errorf("failed to delete tracking note: %w", err)
	}
	if res.RowsAffected() == 0 {
		return ErrTrackingNoteNotFound
	}
	return nil
}

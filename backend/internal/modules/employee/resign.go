package employee

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dgt-saas/backend/internal/modules/assignmentlog"
	"github.com/jackc/pgx/v5"
)

// resignResult is what one resignation changed besides the employee.
type resignResult struct {
	EndedAssignments int
	ReturnedAssets   int
}

type endedAssignment struct {
	id, projectID      int
	oldStatus          string
	oldLeave, newLeave *time.Time
}

// resign marks the employee resigned on date, ends every assignment they still have on that date (logged as one
// batch) and, if returnAssets, returns the assets they hold to stock, all in one transaction: either all of it
// happens or none. An assignment that starts after the date cannot be ended on it, so it refuses the whole change
// (ErrResignFutureAssignment) instead of dropping a plan without anyone deciding to. The status change is guarded
// by the statement, so two resignations that raced past the check in the service cannot both apply.
func (r *Repository) resign(ctx context.Context, id int, date time.Time, reason string, returnAssets bool, operator string) (*resignResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var one int
	err = tx.QueryRow(ctx, `
		UPDATE employees SET status = $2, resign_date = $3, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND status <> $2
		RETURNING 1`, id, StatusResigned, date).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEmployeeAlreadyResigned
	}
	if err != nil {
		return nil, fmt.Errorf("resign the employee: %w", err)
	}

	var future int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM project_assignments
		WHERE employee_id = $1 AND status <> 'left' AND deleted_at IS NULL AND join_date > $2`, id, date).Scan(&future); err != nil {
		return nil, err
	}
	if future > 0 {
		return nil, ErrResignFutureAssignment.With("count", future)
	}

	ended, err := endAssignments(ctx, tx, id, date)
	if err != nil {
		return nil, err
	}
	var batch string
	if len(ended) > 1 {
		if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&batch); err != nil {
			return nil, err
		}
	}
	for _, a := range ended {
		if err := assignmentlog.Insert(ctx, tx, assignmentlog.Entry{
			Action: assignmentlog.ActionLeave, EmployeeID: id, ProjectID: a.projectID, AssignmentID: a.id,
			BatchID: batch, EffectiveDate: a.newLeave, Remark: reason, OperatorID: operator,
			Before: map[string]any{"status": a.oldStatus, "leave_date": dateOrNil(a.oldLeave)},
			After:  map[string]any{"status": "left", "leave_date": dateOrNil(a.newLeave), "via": "employee_resign"},
		}); err != nil {
			return nil, fmt.Errorf("log the end of assignment %d: %w", a.id, err)
		}
	}

	returned := 0
	if returnAssets {
		if returned, err = returnHeldAssets(ctx, tx, id, reason, operator); err != nil {
			return nil, err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO employee_audit_logs (employee_id, action, changed_by, changed_at, remark)
		VALUES ($1, 'resign', $2, NOW(), $3)`, id, operator,
		fmt.Sprintf("Employee resigned. Reason: %s. Ended %d assignments, returned %d assets", reason, len(ended), returned)); err != nil {
		return nil, fmt.Errorf("audit the resignation: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &resignResult{EndedAssignments: len(ended), ReturnedAssets: returned}, nil
}

// endAssignments ends every assignment of the employee that has not left, on date (or on its own end, if that is
// earlier), and returns what each was before.
func endAssignments(ctx context.Context, tx pgx.Tx, employeeID int, date time.Time) ([]endedAssignment, error) {
	rows, err := tx.Query(ctx, `
		WITH old AS (
			SELECT id, status, leave_date FROM project_assignments
			WHERE employee_id = $1 AND status <> 'left' AND deleted_at IS NULL
			ORDER BY id FOR UPDATE
		)
		UPDATE project_assignments pa SET status = 'left', leave_date = LEAST(old.leave_date, $2::date), updated_at = NOW()
		FROM old WHERE pa.id = old.id
		RETURNING pa.id, pa.project_id, old.status, old.leave_date, pa.leave_date`, employeeID, date)
	if err != nil {
		return nil, fmt.Errorf("end the assignments: %w", err)
	}
	defer rows.Close()
	var out []endedAssignment
	for rows.Next() {
		var a endedAssignment
		if err := rows.Scan(&a.id, &a.projectID, &a.oldStatus, &a.oldLeave, &a.newLeave); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// returnHeldAssets puts the assets assigned to the employee back in stock, each with its unassign event, as the
// asset module's own unassign does.
func returnHeldAssets(ctx context.Context, tx pgx.Tx, employeeID int, note, operator string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `
		WITH returned AS (
			UPDATE assets SET status = 'in_stock', assigned_to = NULL, updated_at = NOW()
			WHERE assigned_to = $1 AND status = 'assigned' AND deleted_at IS NULL
			RETURNING id
		), events AS (
			INSERT INTO asset_lifecycle_events (asset_id, event_type, occurred_at, note, created_by)
			SELECT id, 'unassign', NOW(), NULLIF($2, ''), $3 FROM returned
		)
		SELECT count(*) FROM returned`, employeeID, note, operator).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("return the assets: %w", err)
	}
	return n, nil
}

func dateOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

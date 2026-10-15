// Package assignmentlog is the change history of people on projects: one row per change to one assignment (or a
// remark), written inside the transaction of the change itself so a change never exists without its record.
package assignmentlog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Action is what happened.
type Action string

const (
	ActionJoin              Action = "join"
	ActionLeave             Action = "leave"
	ActionTransfer          Action = "transfer"
	ActionWithdraw          Action = "withdraw"
	ActionRebalance         Action = "rebalance"
	ActionUpdate            Action = "update"
	ActionAdjustmentCreate  Action = "adjustment_create"
	ActionAdjustmentApprove Action = "adjustment_approve"
	ActionRemark            Action = "remark"
)

// Actions lists every valid action (the query filter validates against it).
var Actions = []Action{ActionJoin, ActionLeave, ActionTransfer, ActionWithdraw, ActionRebalance, ActionUpdate,
	ActionAdjustmentCreate, ActionAdjustmentApprove, ActionRemark}

// ErrEmployeeMissing: the log needs the employee to copy the name from; a change of a person that does not exist
// cannot be recorded, so it must not be made either.
var ErrEmployeeMissing = errors.New("assignment change log: employee does not exist")

// MaxRemarkLength is the longest remark in characters (the same limit the table enforces).
const MaxRemarkLength = 500

// Execer is what Insert needs from a pgx transaction (or pool).
type Execer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Entry is one log row. Names (employee, projects, operator) are not passed in: Insert copies them from the tables
// inside the statement, so callers cannot get them wrong and the row keeps the names of that moment.
// Zero values mean "none": IDs start at 1, BatchID "" is no batch, a nil EffectiveDate is no date.
type Entry struct {
	Action     Action
	EmployeeID int
	// ProjectID is the project the change is about (the source project of a transfer); 0 for a remark on a person.
	ProjectID            int
	ToProjectID          int
	AssignmentID         int
	RelatedAssignmentIDs []int
	BatchID              string // uuid shared by the rows of one change
	EffectiveDate        *time.Time
	Before, After        map[string]any
	Remark               string
	OperatorID           string
}

const insertSQL = `
INSERT INTO assignment_change_logs (action, employee_id, employee_name, employee_no, project_id, project_name,
	to_project_id, to_project_name, assignment_id, related_assignment_ids, batch_id, effective_date,
	before, after, remark, operator_id, operator_name)
SELECT $1, emp.id, emp.name, emp.employee_no, $3::int, p.name,
	$4::int, tp.name, $5::int, $6::int[], $7::uuid, $8::date,
	$9::jsonb, $10::jsonb, $11::text, NULLIF($12::text, ''),
	COALESCE((SELECT u.name FROM users u WHERE u.id = $12::text), NULLIF($12::text, ''))
FROM employees emp
LEFT JOIN projects p ON p.id = $3::int
LEFT JOIN projects tp ON tp.id = $4::int
WHERE emp.id = $2
RETURNING id`

// Insert writes one row. Call it with the transaction of the change; an error means the change must not commit.
func Insert(ctx context.Context, q Execer, e Entry) error {
	_, err := InsertID(ctx, q, e)
	return err
}

// InsertID is Insert that also returns the id of the new row.
func InsertID(ctx context.Context, q Execer, e Entry) (int64, error) {
	before, err := jsonOrNull(e.Before)
	if err != nil {
		return 0, err
	}
	after, err := jsonOrNull(e.After)
	if err != nil {
		return 0, err
	}
	related := e.RelatedAssignmentIDs
	if related == nil {
		related = []int{}
	}
	// A remark is at most 500 characters. Only free text that also lives in full elsewhere (the notes of a join, the
	// reason of an adjustment) can be longer here; it is cut rather than letting the log refuse the change.
	if r := []rune(e.Remark); len(r) > MaxRemarkLength {
		e.Remark = string(r[:MaxRemarkLength])
	}
	var effective any
	if e.EffectiveDate != nil {
		effective = e.EffectiveDate.Format("2006-01-02")
	}
	var id int64
	err = q.QueryRow(ctx, insertSQL,
		string(e.Action), e.EmployeeID, nullInt(e.ProjectID), nullInt(e.ToProjectID), nullInt(e.AssignmentID),
		related, nullStr(e.BatchID), effective, before, after, nullStr(e.Remark), e.OperatorID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrEmployeeMissing
	}
	if err != nil {
		return 0, fmt.Errorf("write assignment change log: %w", err)
	}
	return id, nil
}

// Date formats a date the way before/after values carry them.
func Date(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

func jsonOrNull(m map[string]any) (any, error) {
	if m == nil {
		return nil, nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("encode assignment change log values: %w", err)
	}
	return string(b), nil
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

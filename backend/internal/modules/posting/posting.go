// Package posting is where a person worked, and when. employee_departments only ever holds today's answer, so a
// transfer overwrites it and the month before can no longer be told; that is why the record exists.
//
// employee_departments stays the current view and every read keeps using it. Every write of a person's departments
// goes through Apply, inside the transaction of the change, so the record and the view are written together and
// cannot disagree.
package posting

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Source is who decided the change: the migration's baseline, a person, the WeCom sync, or an import.
type Source string

const (
	SourceBaseline Source = "baseline"
	SourceManual   Source = "manual"
	SourceWeCom    Source = "wecom"
	SourceImport   Source = "import"
)

// Dept is one department the person is in after the change. IsLeader is written to the current view only: who leads
// a department is departments.leader_id, and the record of a posting does not carry it.
type Dept struct {
	DepartmentID int
	IsLeader     bool
}

// Change is what a person's departments become on EffectiveDate.
type Change struct {
	EmployeeID int
	// Departments is the whole set after the change, not the difference. Duplicates are ignored.
	Departments []Dept
	// PrimaryID is the main department after the change, 0 for none. It must be one of Departments to count.
	PrimaryID int
	// EffectiveDate is a date (bizdate.Today), the day the new set applies from. A transfer on the 15th closes the
	// old posting on the 15th and opens the new one the same day, so no day is counted twice or skipped.
	EffectiveDate time.Time
	Source        Source
	Reason        string
	ChangedBy     string
}

// Apply makes ch the person's departments from ch.EffectiveDate on: it closes and opens the records of the change
// and rewrites the current view, all on tx. It is a no-op when the set, the main department and the leader marks are
// already what ch asks for, so a sync that runs every few minutes writes nothing.
func Apply(ctx context.Context, tx pgx.Tx, ch Change) error {
	date, err := effectiveDate(ctx, tx, ch.EmployeeID, ch.EffectiveDate)
	if err != nil {
		return err
	}
	ch.EffectiveDate = date

	currentDepts, currentPrimary, err := Current(ctx, tx, ch.EmployeeID)
	if err != nil {
		return err
	}
	current := make(map[int]currentDept, len(currentDepts))
	for _, d := range currentDepts {
		current[d.DepartmentID] = currentDept{IsPrimary: d.DepartmentID == currentPrimary, IsLeader: d.IsLeader}
	}

	// The target, without duplicates and in the order it was given (the order is not stored, but it decides nothing;
	// the main department is named explicitly).
	order := make([]int, 0, len(ch.Departments))
	target := make(map[int]Dept, len(ch.Departments))
	for _, d := range ch.Departments {
		if _, seen := target[d.DepartmentID]; seen {
			continue
		}
		order = append(order, d.DepartmentID)
		target[d.DepartmentID] = d
	}
	primary := ch.PrimaryID
	if _, ok := target[primary]; !ok {
		primary = 0
	}

	if equal(current, target, primary) {
		return nil
	}

	// Close first, open second: the exclusion constraints must never see two open records for the same department,
	// nor two main departments on one day.
	var toClose, toOpen []int
	for id, was := range current {
		_, stays := target[id]
		wantsPrimary := stays && id == primary
		if !stays {
			toClose = append(toClose, id)
			continue
		}
		if was.IsPrimary != wantsPrimary {
			// the department stays but its main-department mark changes: the record splits on this day
			toClose = append(toClose, id)
			toOpen = append(toOpen, id)
		}
	}
	for _, id := range order {
		if _, was := current[id]; !was {
			toOpen = append(toOpen, id)
		}
	}

	for _, id := range toClose {
		if err := closePosting(ctx, tx, ch.EmployeeID, id, ch.EffectiveDate); err != nil {
			return err
		}
	}
	for _, id := range toOpen {
		if err := openPosting(ctx, tx, ch, id, id == primary); err != nil {
			return err
		}
	}

	return writeView(ctx, tx, ch.EmployeeID, order, target, primary)
}

// effectiveDate is the day ch takes effect, which is not always the day that was asked for:
//
//   - nothing may be dated in the future once the person has a record: a move next month is a plan, and the current
//     view would say it already happened. The first record is the exception, and it is the hiring date — a person who
//     starts next Monday is in their department from then;
//   - nothing may be dated before the record starts. A change asked for earlier is the arrangement from the first day
//     of the record, which is what "they are in this department" means for someone who has not started yet, and what
//     an old date on a person with a hiring date means too;
//   - nothing may be dated between the first and the last recorded change: that would make the record say two things
//     about the same day, so it is refused rather than guessed at.
func effectiveDate(ctx context.Context, tx pgx.Tx, employeeID int, date time.Time) (time.Time, error) {
	var first, latest *time.Time
	var n int
	if err := tx.QueryRow(ctx, `
		SELECT min(valid_from), max(valid_from), count(*)
		  FROM employee_postings WHERE employee_id = $1`, employeeID).Scan(&first, &latest, &n); err != nil {
		return time.Time{}, fmt.Errorf("read the latest posting: %w", err)
	}
	if n == 0 {
		return date, nil
	}
	if date.After(bizdate.Today(time.Now())) {
		return time.Time{}, apperrors.Invalid("effective_date")
	}
	if date.Before(*first) {
		return *first, nil
	}
	if date.Before(*latest) {
		return time.Time{}, apperrors.Invalid("effective_date")
	}
	return date, nil
}

// currentDept is one entry of the current view, as Apply compares it.
type currentDept struct {
	IsPrimary bool
	IsLeader  bool
}

// Querier is what Current needs from a transaction (or pool).
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Current returns the departments a person is in, as the current view has them, and which one is the main one (0 for
// none). Callers that change one department rather than the whole set build the set they want from this.
func Current(ctx context.Context, q Querier, employeeID int) ([]Dept, int, error) {
	rows, err := q.Query(ctx, `
		SELECT department_id, is_leader, is_primary
		FROM employee_departments WHERE employee_id = $1
		ORDER BY department_id`, employeeID)
	if err != nil {
		return nil, 0, fmt.Errorf("read the current departments: %w", err)
	}
	defer rows.Close()

	var depts []Dept
	primary := 0
	for rows.Next() {
		var d Dept
		var isPrimary bool
		if err := rows.Scan(&d.DepartmentID, &d.IsLeader, &isPrimary); err != nil {
			return nil, 0, fmt.Errorf("read the current departments: %w", err)
		}
		if isPrimary {
			primary = d.DepartmentID
		}
		depts = append(depts, d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read the current departments: %w", err)
	}
	return depts, primary, nil
}

// Span is one stretch of days a person was in one department: From is the first day, To the first day they were
// not (nil while they still are). Read a month's spans and the month can be told apart from the one before it.
type Span struct {
	EmployeeID   int
	DepartmentID int
	IsPrimary    bool
	From         time.Time
	To           *time.Time
}

// SpansIn returns the postings of the given people that overlap [from, to), grouped by person and oldest first. It is
// one query for the whole page: a month of allocations is reported for every employee at once, not one at a time.
func SpansIn(ctx context.Context, q Querier, employeeIDs []int, from, to time.Time) (map[int][]Span, error) {
	out := make(map[int][]Span, len(employeeIDs))
	if len(employeeIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT employee_id, department_id, is_primary, valid_from, valid_to
		  FROM employee_postings
		 WHERE employee_id = ANY($1::int[]) AND valid_from < $3 AND (valid_to IS NULL OR valid_to > $2)
		 ORDER BY employee_id, valid_from, department_id`, employeeIDs, from, to)
	if err != nil {
		return nil, fmt.Errorf("read the postings: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var sp Span
		if err := rows.Scan(&sp.EmployeeID, &sp.DepartmentID, &sp.IsPrimary, &sp.From, &sp.To); err != nil {
			return nil, fmt.Errorf("read the postings: %w", err)
		}
		out[sp.EmployeeID] = append(out[sp.EmployeeID], sp)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the postings: %w", err)
	}
	return out, nil
}

// closePosting ends the open record of a department on date. A record that starts on date never existed — it is what
// this change makes, or it was made earlier the same day — so it is removed instead of being left empty.
func closePosting(ctx context.Context, tx pgx.Tx, employeeID, departmentID int, date time.Time) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM employee_postings
		 WHERE employee_id = $1 AND department_id = $2 AND valid_to IS NULL AND valid_from >= $3`,
		employeeID, departmentID, date); err != nil {
		return fmt.Errorf("close the posting: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE employee_postings SET valid_to = $3
		 WHERE employee_id = $1 AND department_id = $2 AND valid_to IS NULL`,
		employeeID, departmentID, date); err != nil {
		return fmt.Errorf("close the posting: %w", err)
	}
	return nil
}

func openPosting(ctx context.Context, tx pgx.Tx, ch Change, departmentID int, isPrimary bool) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO employee_postings (employee_id, department_id, is_primary, valid_from, source, reason, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		ch.EmployeeID, departmentID, isPrimary, ch.EffectiveDate, string(ch.Source), ch.Reason, ch.ChangedBy); err != nil {
		return fmt.Errorf("open the posting: %w", err)
	}
	return nil
}

// writeView rewrites employee_departments to what ch asks for, leaving the employees table alone.
func writeView(ctx context.Context, tx pgx.Tx, employeeID int, order []int, target map[int]Dept, primary int) error {
	ids := make([]int32, 0, len(order))
	for _, id := range order {
		ids = append(ids, int32(id))
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM employee_departments
		 WHERE employee_id = $1 AND NOT (department_id = ANY($2::int[]))`, employeeID, ids); err != nil {
		return fmt.Errorf("remove the departments that left: %w", err)
	}
	for _, id := range order {
		if _, err := tx.Exec(ctx, `
			INSERT INTO employee_departments (employee_id, department_id, is_leader, is_primary, created_at)
			VALUES ($1, $2, $3, $4, NOW())
			ON CONFLICT (employee_id, department_id)
			DO UPDATE SET is_leader = EXCLUDED.is_leader, is_primary = EXCLUDED.is_primary`,
			employeeID, id, target[id].IsLeader, id == primary); err != nil {
			return fmt.Errorf("write the current departments: %w", err)
		}
	}
	return nil
}

// equal says whether the current view already is what ch asks for, marks included.
func equal(current map[int]currentDept, target map[int]Dept, primary int) bool {
	if len(current) != len(target) {
		return false
	}
	for id, was := range current {
		there, ok := target[id]
		if !ok || was.IsLeader != there.IsLeader || was.IsPrimary != (id == primary) {
			return false
		}
	}
	return true
}

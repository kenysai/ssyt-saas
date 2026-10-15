package auditlog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const rowColumns = `id, occurred_at, category, action, outcome, user_id, user_name, host(ip), COALESCE(method,''), COALESCE(route,''),
	COALESCE(path,''), COALESCE(query,''), COALESCE(resource,''), resource_id, COALESCE(status,0), COALESCE(duration_ms,0),
	repeat_count, summary, request_id`

func scanRow(row pgx.Row, r *Row) error {
	return row.Scan(&r.ID, &r.OccurredAt, &r.Category, &r.Action, &r.Outcome, &r.UserID, &r.UserName, &r.IP, &r.Method, &r.Route,
		&r.Path, &r.Query, &r.Resource, &r.ResourceID, &r.Status, &r.DurationMS, &r.RepeatCount, &r.Summary, &r.RequestID)
}

// likeEscape escapes LIKE wildcards in user input.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// where builds the WHERE clause. User input only ever travels as $n parameters.
func where(f *Filter) (string, []any) {
	args := []any{f.From, f.To}
	conds := []string{"occurred_at >= $1", "occurred_at <= $2"}
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "$?", fmt.Sprintf("$%d", len(args))))
	}
	if f.Category != "" {
		add("category = $?", f.Category)
	}
	if f.Action != "" {
		add("action = $?", f.Action)
	}
	if f.Outcome != "" {
		add("outcome = $?", f.Outcome)
	}
	if f.IP != "" {
		add("ip = $?::inet", f.IP)
	}
	if f.Resource != "" {
		// "candidates" also finds "candidates/trash"
		args = append(args, f.Resource, likeEscape(f.Resource)+"/%")
		conds = append(conds, fmt.Sprintf("(resource = $%d OR resource LIKE $%d)", len(args)-1, len(args)))
	}
	if f.User != "" {
		args = append(args, f.User, "%"+likeEscape(f.User)+"%")
		conds = append(conds, fmt.Sprintf("(user_id = $%d OR user_name ILIKE $%d)", len(args)-1, len(args)))
	}
	if f.Q != "" {
		args = append(args, "%"+likeEscape(f.Q)+"%")
		n := len(args)
		conds = append(conds, fmt.Sprintf("(summary ILIKE $%d OR path ILIKE $%d OR query ILIKE $%d)", n, n, n))
	}
	if f.After != nil {
		args = append(args, f.After.at, f.After.id)
		conds = append(conds, fmt.Sprintf("(occurred_at, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	return strings.Join(conds, " AND "), args
}

// List returns up to limit rows, newest first, after the filter's cursor. rows is closed before it returns.
func (r *Repository) List(ctx context.Context, f *Filter, limit int) ([]Row, error) {
	cond, args := where(f)
	args = append(args, limit)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT %s FROM audit_events WHERE %s
		ORDER BY occurred_at DESC, id DESC LIMIT $%d`, rowColumns, cond, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var row Row
		if err := scanRow(rows, &row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// CountUpTo counts matching rows but stops at limit, so the cost is bounded.
func (r *Repository) CountUpTo(ctx context.Context, f *Filter, limit int) (int, error) {
	cond, args := where(f)
	args = append(args, limit)
	var n int
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM audit_events WHERE %s LIMIT $%d) t`,
		cond, len(args)), args...).Scan(&n)
	return n, err
}

// Get returns one full event; at (optional) is its occurred_at, which lets PostgreSQL read a single partition.
func (r *Repository) Get(ctx context.Context, id int64, at *time.Time) (*Event, error) {
	q := `SELECT ` + rowColumns + `, employee_id, roles, data_scope, user_agent, details FROM audit_events WHERE id = $1`
	args := []any{id}
	if at != nil {
		q += ` AND occurred_at = $2`
		args = append(args, *at)
	}
	var e Event
	err := r.pool.QueryRow(ctx, q+` LIMIT 1`, args...).Scan(&e.ID, &e.OccurredAt, &e.Category, &e.Action, &e.Outcome, &e.UserID,
		&e.UserName, &e.IP, &e.Method, &e.Route, &e.Path, &e.Query, &e.Resource, &e.ResourceID, &e.Status, &e.DurationMS,
		&e.RepeatCount, &e.Summary, &e.RequestID, &e.EmployeeID, &e.Roles, &e.DataScope, &e.UserAgent, &e.Details)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if e.Roles == nil {
		e.Roles = []string{}
	}
	return &e, nil
}

// Oldest is the time of the oldest stored event, nil when there is none.
func (r *Repository) Oldest(ctx context.Context) (*time.Time, error) {
	var t *time.Time
	if err := r.pool.QueryRow(ctx, `SELECT min(occurred_at) FROM audit_events`).Scan(&t); err != nil {
		return nil, err
	}
	return t, nil
}

package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// PoolStats are the three figures on top of the talent pool page.
type PoolStats struct {
	Total            int `json:"total"`             // stock: people in the pool now
	MonthlyNew       int `json:"monthly_new"`       // stock: of them, put there this month
	MonthlyActivated int `json:"monthly_activated"` // event: activations this month
}

// PoolStats counts the pool within the request's owner scope. Both ends of the month are instants (the caller
// takes them in the business time zone).
func (r *Repository) PoolStats(ctx context.Context, from, to time.Time) (PoolStats, error) {
	var st PoolStats
	{
		// stock: only the people who are in the pool now (and not in the recycle bin)
		var a sqlArgs
		since := a.Add(from)
		w := where("c.candidate_scope = "+a.Add(string(ScopePool)), NotDeleted("c"), ownerCond(ctx, "c", &a))
		err := r.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE c.reserved_at >= `+since+`) FROM candidates c`+w, a.vals...).
			Scan(&st.Total, &st.MonthlyNew)
		if err != nil {
			return st, fmt.Errorf("pool stock: %w", err)
		}
	}
	{
		// event: an activation that happened this month counts whatever the person is now (the activation took
		// them out of the pool), within the owner scope
		var a sqlArgs
		w := where("e.event_type = "+a.Add(string(EventPoolActivated)), "e.created_at >= "+a.Add(from), "e.created_at < "+a.Add(to), ownerCond(ctx, "c", &a))
		err := r.pool.QueryRow(ctx, `SELECT count(*) FROM candidate_timeline_events e JOIN candidates c ON c.id = e.candidate_id`+w, a.vals...).
			Scan(&st.MonthlyActivated)
		if err != nil {
			return st, fmt.Errorf("pool activations: %w", err)
		}
	}
	return st, nil
}

// PoolFields reads the reserve fields of a candidate (the caller holds its lock).
func (r *Repository) PoolFields(ctx context.Context, q Querier, id int) (PoolFields, error) {
	var f PoolFields
	var tags []byte
	err := q.QueryRow(ctx, `SELECT reserve_reason, reserve_direction, reserve_tags, reserve_note FROM candidates WHERE id = $1 AND deleted_at IS NULL`, id).
		Scan(&f.Reason, &f.Direction, &tags, &f.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, ErrCandidateNotFound
	}
	if err != nil {
		return f, fmt.Errorf("pool fields: %w", err)
	}
	if err := json.Unmarshal(tags, &f.Tags); err != nil {
		return f, fmt.Errorf("pool tags: %w", err)
	}
	return f, nil
}

// UpdatePoolFields writes the four reserve fields of a candidate that is in the pool. It never touches
// reserved_at or reserved_by_user_id.
func (r *Repository) UpdatePoolFields(ctx context.Context, q Querier, id int, p PoolPatch) error {
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	tag, err := q.Exec(ctx, `
		UPDATE candidates SET reserve_reason = $2, reserve_direction = $3, reserve_tags = to_jsonb($4::text[]), reserve_note = $5,
			updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL AND candidate_scope = $6`, id, p.Reason, p.Direction, tags, p.Note, string(ScopePool))
	if err != nil {
		return fmt.Errorf("update pool fields: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotInPool
	}
	return nil
}

// JobIsOpen reports whether a vacancy exists and is still hiring. It takes the row FOR SHARE: called inside the
// transaction that puts a candidate on the vacancy, it holds off a closing or a deletion of the vacancy until that
// transaction ends (and waits for one that is under way), so the answer stays true until the candidate is in.
func (r *Repository) JobIsOpen(ctx context.Context, q Querier, jobID int) (bool, error) {
	var open bool
	err := q.QueryRow(ctx, `SELECT status = $2 FROM job_vacancies WHERE id = $1 FOR SHARE`, jobID, string(JobOpen)).Scan(&open)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return open, err
}

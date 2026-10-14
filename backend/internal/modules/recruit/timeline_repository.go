package recruit

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// AddTimelineEvent writes one event; call it in the transaction of the change it records.
func (r *Repository) AddTimelineEvent(ctx context.Context, q Querier, e TimelineEvent) error {
	var content, from, to *string
	if e.Content != "" {
		content = &e.Content
	}
	if e.From != "" {
		v := timelineValue(e.From)
		from = &v
	}
	if e.To != "" {
		v := timelineValue(e.To)
		to = &v
	}
	_, err := q.Exec(ctx, `
		INSERT INTO candidate_timeline_events (candidate_id, event_type, content, from_value, to_value, operator_user_id)
		VALUES ($1,$2,$3,$4,$5,$6)`, e.CandidateID, string(e.Type), content, from, to, e.Operator)
	if err != nil {
		return fmt.Errorf("add timeline event: %w", err)
	}
	return nil
}

// ListTimeline returns a candidate's events, newest first. The caller has checked the candidate is visible.
func (r *Repository) ListTimeline(ctx context.Context, candidateID int) ([]TimelineItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.candidate_id, e.event_type, e.content, e.from_value, e.to_value, e.operator_user_id, u.name, e.created_at
		FROM candidate_timeline_events e LEFT JOIN users u ON u.id = e.operator_user_id
		WHERE e.candidate_id = $1 ORDER BY e.created_at DESC, e.id DESC`, candidateID)
	if err != nil {
		return nil, fmt.Errorf("list timeline: %w", err)
	}
	defer rows.Close()
	out := []TimelineItem{}
	for rows.Next() {
		var it TimelineItem
		if err := rows.Scan(&it.ID, &it.CandidateID, &it.EventType, &it.Content, &it.FromValue, &it.ToValue,
			&it.OperatorUserID, &it.OperatorName, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetTimelineItem reads one event of a candidate.
func (r *Repository) GetTimelineItem(ctx context.Context, q Querier, candidateID, eventID int) (*TimelineItem, error) {
	var it TimelineItem
	err := q.QueryRow(ctx, `
		SELECT e.id, e.candidate_id, e.event_type, e.content, e.from_value, e.to_value, e.operator_user_id, u.name, e.created_at
		FROM candidate_timeline_events e LEFT JOIN users u ON u.id = e.operator_user_id
		WHERE e.id = $1 AND e.candidate_id = $2`, eventID, candidateID).
		Scan(&it.ID, &it.CandidateID, &it.EventType, &it.Content, &it.FromValue, &it.ToValue,
			&it.OperatorUserID, &it.OperatorName, &it.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	return &it, err
}

// AddNote writes a 沟通备注 and returns it.
func (r *Repository) AddNote(ctx context.Context, q Querier, candidateID int, content string, operator string) (*TimelineItem, error) {
	var id int
	err := q.QueryRow(ctx, `
		INSERT INTO candidate_timeline_events (candidate_id, event_type, content, operator_user_id)
		VALUES ($1,$2,$3,$4) RETURNING id`, candidateID, string(EventNote), content, operator).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("add note: %w", err)
	}
	return r.GetTimelineItem(ctx, q, candidateID, id)
}

// DeleteTimelineEvent removes an event (the service only allows notes).
func (r *Repository) DeleteTimelineEvent(ctx context.Context, q Querier, candidateID, eventID int) error {
	_, err := q.Exec(ctx, `DELETE FROM candidate_timeline_events WHERE id = $1 AND candidate_id = $2`, eventID, candidateID)
	return err
}

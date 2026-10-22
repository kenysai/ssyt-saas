package recruit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The interview SQL. An interview is visible exactly when its candidate is (the owner scope of the request and
// not in the recycle bin), so every method here is reached only after the service locked or checked the
// candidate, except the ones that say otherwise (the calendar and the public feedback link).

const interviewColumns = `
	i.id, i.candidate_id, i.round_number, i.appointment_time, i.interviewer_name, i.interviewer_user_id, iu.name,
	i.result, i.technical_feedback, i.meeting_link, i.meeting_platform, i.job_id, j.title, t.name,
	i.recorded_by_user_id, ru.name, i.created_at, i.updated_at,
	(i.feedback_token IS NOT NULL), i.feedback_token_expiry, i.feedback_submitted_at`

const interviewFrom = `
	FROM interviews i
	LEFT JOIN users iu ON iu.id = i.interviewer_user_id
	LEFT JOIN users ru ON ru.id = i.recorded_by_user_id
	LEFT JOIN job_vacancies j ON j.id = i.job_id
	LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id`

func scanInterview(row pgx.Row) (*Interview, error) {
	var it Interview
	err := row.Scan(&it.ID, &it.CandidateID, &it.RoundNumber, &it.AppointmentTime, &it.InterviewerName,
		&it.InterviewerUserID, &it.InterviewerUserName, &it.Result, &it.TechnicalFeedback, &it.MeetingLink,
		&it.MeetingPlatform, &it.JobID, &it.JobTitle, &it.ProjectTeamName, &it.RecordedByUserID, &it.RecordedByName,
		&it.CreatedAt, &it.UpdatedAt, &it.HasFeedbackToken, &it.FeedbackTokenExpiry, &it.FeedbackSubmittedAt)
	return &it, err
}

// requireLive checks that a candidate exists, is not in the recycle bin and is inside the request's owner
// scope. Not found, trashed and out of scope all answer ErrCandidateNotFound.
func (r *Repository) requireLive(ctx context.Context, id int) error {
	var a sqlArgs
	conds := []string{"c.id = " + a.Add(id), NotDeleted("c"), ownerCond(ctx, "c", &a)}
	var one int
	err := r.pool.QueryRow(ctx, "SELECT 1 FROM candidates c"+where(conds...), a.vals...).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCandidateNotFound
	}
	return err
}

// ListInterviews returns a candidate's interviews, the latest first. The caller has checked the candidate.
func (r *Repository) ListInterviews(ctx context.Context, candidateID int) ([]Interview, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+interviewColumns+interviewFrom+
		" WHERE i.candidate_id = $1 ORDER BY i.appointment_time DESC, i.id DESC", candidateID)
	if err != nil {
		return nil, fmt.Errorf("list interviews: %w", err)
	}
	defer rows.Close()
	out := []Interview{}
	for rows.Next() {
		it, err := scanInterview(rows)
		if err != nil {
			return nil, fmt.Errorf("scan interview: %w", err)
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// GetInterview reads one interview of a candidate; ErrInterviewNotFound when it is another candidate's.
func (r *Repository) GetInterview(ctx context.Context, q Querier, candidateID, id int) (*Interview, error) {
	it, err := scanInterview(q.QueryRow(ctx, "SELECT "+interviewColumns+interviewFrom+
		" WHERE i.id = $1 AND i.candidate_id = $2", id, candidateID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get interview: %w", err)
	}
	return it, nil
}

// interviewRow is what a change of an interview needs to know about it.
type interviewRow struct {
	ID                  int
	Round               int
	Result              InterviewResult
	InterviewerName     string
	InterviewerUserID   *string
	AppointmentTime     time.Time
	FeedbackToken       *string
	FeedbackTokenExpiry *time.Time
	FeedbackSubmittedAt *time.Time
}

// LockInterview takes an interview of the candidate FOR UPDATE inside tx.
func (r *Repository) LockInterview(ctx context.Context, tx pgx.Tx, candidateID, id int) (*interviewRow, error) {
	row := &interviewRow{}
	err := tx.QueryRow(ctx, `
		SELECT id, round_number, result, interviewer_name, interviewer_user_id, appointment_time, feedback_token, feedback_token_expiry,
		       feedback_submitted_at
		FROM interviews WHERE id = $1 AND candidate_id = $2 FOR UPDATE`, id, candidateID).
		Scan(&row.ID, &row.Round, &row.Result, &row.InterviewerName, &row.InterviewerUserID, &row.AppointmentTime, &row.FeedbackToken,
			&row.FeedbackTokenExpiry, &row.FeedbackSubmittedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock interview: %w", err)
	}
	return row, nil
}

// NextRound is the round number after the candidate's highest. The candidate row is locked by the caller, so
// two requests cannot take the same number.
func (r *Repository) NextRound(ctx context.Context, q Querier, candidateID int) (int, error) {
	var n int64 // int4 + 1 would overflow at the column's largest value; the caller checks the cap
	err := q.QueryRow(ctx, `SELECT COALESCE(MAX(round_number), 0)::bigint + 1 FROM interviews WHERE candidate_id = $1`, candidateID).Scan(&n)
	return int(n), err
}

// newInterview is a row to insert (already validated).
type newInterview struct {
	CandidateID       int
	Round             int
	At                time.Time
	InterviewerName   string
	InterviewerUserID *string
	Result            InterviewResult
	TechnicalFeedback string
	MeetingLink       *string
	MeetingPlatform   *string
	JobID             *int
	RecordedBy        string
}

// InsertInterview adds an interview and returns its id.
func (r *Repository) InsertInterview(ctx context.Context, q Querier, n newInterview) (int, error) {
	var id int
	err := q.QueryRow(ctx, `
		INSERT INTO interviews (candidate_id, round_number, appointment_time, interviewer_name, interviewer_user_id,
			result, technical_feedback, meeting_link, meeting_platform, job_id, recorded_by_user_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
		n.CandidateID, n.Round, n.At, n.InterviewerName, n.InterviewerUserID, string(n.Result), n.TechnicalFeedback,
		n.MeetingLink, n.MeetingPlatform, n.JobID, n.RecordedBy).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert interview: %w", err)
	}
	return id, nil
}

// UpdateInterviewColumns updates the given columns of an interview, who recorded it and updated_at. Column names
// come from code, never from the request.
func (r *Repository) UpdateInterviewColumns(ctx context.Context, q Querier, id int, sets []colVal, recordedBy string) error {
	var a sqlArgs
	parts := make([]string, 0, len(sets)+2)
	for _, s := range sets {
		parts = append(parts, s.Col+" = "+a.Add(s.Val))
	}
	parts = append(parts, "recorded_by_user_id = "+a.Add(recordedBy), "updated_at = now()")
	_, err := q.Exec(ctx, "UPDATE interviews SET "+strings.Join(parts, ", ")+" WHERE id = "+a.Add(id), a.vals...)
	if err != nil {
		return fmt.Errorf("update interview: %w", err)
	}
	return nil
}

// DeleteInterview removes an interview for good (the table has no deleted_at; the audit log keeps the request).
func (r *Repository) DeleteInterview(ctx context.Context, q Querier, id int) error {
	_, err := q.Exec(ctx, `DELETE FROM interviews WHERE id = $1`, id)
	return err
}

// SetFeedbackToken stores a new feedback token and clears the "submitted" mark.
func (r *Repository) SetFeedbackToken(ctx context.Context, q Querier, id int, token string, expiry time.Time) error {
	_, err := q.Exec(ctx, `
		UPDATE interviews SET feedback_token = $2, feedback_token_expiry = $3, feedback_submitted_at = NULL, updated_at = now()
		WHERE id = $1`, id, token, expiry)
	return err
}

// ActiveUserExists reports whether a user is active and not deleted: the people who can be an interviewer's account.
func (r *Repository) ActiveUserExists(ctx context.Context, q Querier, id string) (bool, error) {
	var one int
	err := q.QueryRow(ctx, `SELECT 1 FROM users WHERE id = $1 AND deleted_at IS NULL AND status = 'active'`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// InterviewerOptions lists the users who can be named as an interviewer's own account.
func (r *Repository) InterviewerOptions(ctx context.Context) ([]InterviewerOption, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM users WHERE deleted_at IS NULL AND status = 'active' ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("list interviewer options: %w", err)
	}
	defer rows.Close()
	out := []InterviewerOption{}
	for rows.Next() {
		var o InterviewerOption
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// InterviewsInRange lists the interviews with an appointment between start and end (both included), earliest
// first, of the candidates the request may see. This is an "event" figure (interviews held in a period): a
// candidate in the talent pool keeps its interviews on the calendar, so there is no PipelineOnly. Candidates in
// the recycle bin are left out. The vacancy is the interview's own, else the candidate's.
func (r *Repository) InterviewsInRange(ctx context.Context, start, end time.Time, creatorIDs []string) ([]CalendarItem, error) {
	var a sqlArgs
	conds := []string{NotDeleted("c"), ownerCond(ctx, "c", &a),
		"i.appointment_time >= " + a.Add(start), "i.appointment_time <= " + a.Add(end)}
	if len(creatorIDs) > 0 {
		conds = append(conds, "c.created_by_user_id = ANY("+a.Add(creatorIDs)+")")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT i.id, i.candidate_id, c.name, c.phone, c.current_status, c.ai_match_score, j.title, t.name, i.round_number,
		       i.appointment_time, i.interviewer_name, i.result, i.technical_feedback, i.meeting_link, i.meeting_platform
		FROM interviews i
		JOIN candidates c ON c.id = i.candidate_id
		LEFT JOIN job_vacancies j ON j.id = COALESCE(i.job_id, c.job_id)
		LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id`+where(conds...)+`
		ORDER BY i.appointment_time ASC, i.id ASC`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list interviews in range: %w", err)
	}
	defer rows.Close()
	out := []CalendarItem{}
	for rows.Next() {
		var it CalendarItem
		if err := rows.Scan(&it.ID, &it.CandidateID, &it.CandidateName, &it.CandidatePhone, &it.CandidateCurrentStatus,
			&it.CandidateAIScore, &it.JobTitle, &it.ProjectTeamName, &it.RoundNumber, &it.AppointmentTime,
			&it.InterviewerName, &it.Result, &it.TechnicalFeedback, &it.MeetingLink, &it.MeetingPlatform); err != nil {
			return nil, fmt.Errorf("scan calendar item: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

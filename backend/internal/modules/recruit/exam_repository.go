package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The SQL of the written exam. HR's queries see an exam through its candidate: the candidate must be in the
// requester's owner scope and not in the recycle bin (the same two conditions as every other candidate query), so a
// candidate that is out of scope or in the bin has no exams for that requester. The public link's queries apply the
// same two conditions with an unrestricted scope (datascope.AllAccess): the token is the authorisation.

// examRow is a written_exams row as the code reads it.
type examRow struct {
	ID, CandidateID int
	JobID           *int
	JobTitle        *string
	Status          ExamStatus
	Difficulty      string
	Questions       []byte
	Answers         []byte
	Integrity       []byte
	Signals         []byte
	GradeResult     []byte
	Review          []byte
	HasLink         bool
	TokenExpiry     *time.Time
	TimeLimitSecs   int
	StartedAt       *time.Time
	DeadlineAt      *time.Time
	TimeUsedSecs    *int
	AutoSubmitted   bool
	SwitchCount     int
	PasteCount      int
	FullscreenExits int
	TotalScore      *int
	Recommendation  *string
	SentAt          *time.Time
	SubmittedAt     *time.Time
	GradedAt        *time.Time
	SubmitKind      *string
	LateSeconds     int
	ObjectiveScore  *int
	ObjectiveFull   *int
	Grader          *string
	SaveSeq         int
	CreatedAt       time.Time
	CreatedBy       string
	CreatedByName   *string
}

const examColumns = `e.id, e.candidate_id, e.job_id, e.job_title, e.status, e.difficulty, e.questions, e.answers, e.integrity,
	e.signals, e.grade_result, e.review, e.access_token_hash IS NOT NULL, e.token_expiry, e.time_limit_seconds, e.started_at,
	e.deadline_at, e.time_used_seconds, e.auto_submitted, e.switch_count, e.paste_count, e.fullscreen_exits, e.total_score,
	e.ai_recommendation, e.sent_at, e.submitted_at, e.graded_at, e.submit_kind, e.late_seconds, e.objective_score,
	e.objective_full, e.grader, e.save_seq, e.created_at, e.created_by_user_id, u.name`

const examFrom = ` FROM written_exams e JOIN candidates c ON c.id = e.candidate_id
	LEFT JOIN users u ON u.id = e.created_by_user_id`

func scanExam(row pgx.Row) (*examRow, error) {
	e := &examRow{}
	err := row.Scan(&e.ID, &e.CandidateID, &e.JobID, &e.JobTitle, &e.Status, &e.Difficulty, &e.Questions, &e.Answers, &e.Integrity,
		&e.Signals, &e.GradeResult, &e.Review, &e.HasLink, &e.TokenExpiry, &e.TimeLimitSecs, &e.StartedAt,
		&e.DeadlineAt, &e.TimeUsedSecs, &e.AutoSubmitted, &e.SwitchCount, &e.PasteCount, &e.FullscreenExits, &e.TotalScore,
		&e.Recommendation, &e.SentAt, &e.SubmittedAt, &e.GradedAt, &e.SubmitKind, &e.LateSeconds, &e.ObjectiveScore,
		&e.ObjectiveFull, &e.Grader, &e.SaveSeq, &e.CreatedAt, &e.CreatedBy, &e.CreatedByName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrExamNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read exam: %w", err)
	}
	return e, nil
}

// paper reads the questions column.
func (e *examRow) paper() (ExamPaper, error) {
	var p ExamPaper
	if err := json.Unmarshal(e.Questions, &p); err != nil {
		return ExamPaper{}, fmt.Errorf("read the questions of exam %d: %w", e.ID, err)
	}
	return p, nil
}

// savedAnswers reads the answers column.
func (e *examRow) savedAnswers() (map[string]any, error) {
	m := map[string]any{}
	if err := json.Unmarshal(e.Answers, &m); err != nil {
		return nil, fmt.Errorf("read the answers of exam %d: %w", e.ID, err)
	}
	return m, nil
}

// hrExamWhere is the visibility of an exam to the requester: through its candidate.
func hrExamWhere(ctx context.Context, a *sqlArgs, conds ...string) string {
	return where(append(conds, NotDeleted("c"), ownerCond(ctx, "c", a))...)
}

// ListExams returns a candidate's exams, newest first. The caller has checked the candidate.
func (r *Repository) ListExams(ctx context.Context, candidateID int) ([]*examRow, error) {
	var a sqlArgs
	rows, err := r.pool.Query(ctx, "SELECT "+examColumns+examFrom+hrExamWhere(ctx, &a, "e.candidate_id = "+a.Add(candidateID))+
		" ORDER BY e.created_at DESC, e.id DESC", a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list exams: %w", err)
	}
	defer rows.Close()
	var out []*examRow
	for rows.Next() {
		e, err := scanExam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetExam reads one exam of a candidate, ErrExamNotFound when it is not that candidate's or not visible.
func (r *Repository) GetExam(ctx context.Context, q Querier, candidateID, examID int) (*examRow, error) {
	return r.examQuery(ctx, q, candidateID, examID, "")
}

// LockExam is GetExam taking the exam row FOR UPDATE (the candidate's row has been locked first by the caller).
func (r *Repository) LockExam(ctx context.Context, tx pgx.Tx, candidateID, examID int) (*examRow, error) {
	return r.examQuery(ctx, tx, candidateID, examID, " FOR UPDATE OF e")
}

func (r *Repository) examQuery(ctx context.Context, q Querier, candidateID, examID int, lock string) (*examRow, error) {
	var a sqlArgs
	w := hrExamWhere(ctx, &a, "e.id = "+a.Add(examID), "e.candidate_id = "+a.Add(candidateID))
	return scanExam(q.QueryRow(ctx, "SELECT "+examColumns+examFrom+w+lock, a.vals...))
}

// ExamCount is how many exams a candidate has.
func (r *Repository) ExamCount(ctx context.Context, q Querier, candidateID int) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM written_exams WHERE candidate_id = $1`, candidateID).Scan(&n)
	return n, err
}

// examCandidate is what the exam is made from: the candidate's resume and the vacancy, as they are now.
type examCandidate struct {
	ID       int
	Name     string
	Resume   string
	JobID    *int
	JobTitle string
	JD       string
}

// LoadExamCandidate reads the candidate an exam is made for: not in the recycle bin, within the owner scope.
func (r *Repository) LoadExamCandidate(ctx context.Context, id int) (*examCandidate, error) {
	var a sqlArgs
	w := where("c.id = "+a.Add(id), NotDeleted("c"), ownerCond(ctx, "c", &a))
	c := &examCandidate{}
	var title, jd *string
	err := r.pool.QueryRow(ctx, `SELECT c.id, c.name, c.resume_text, c.job_id, j.title, j.job_description
		FROM candidates c LEFT JOIN job_vacancies j ON j.id = c.job_id`+w, a.vals...).Scan(&c.ID, &c.Name, &c.Resume, &c.JobID, &title, &jd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load candidate for an exam: %w", err)
	}
	if title != nil {
		c.JobTitle = *title
	}
	if jd != nil {
		c.JD = *jd
	}
	return c, nil
}

// newExam is a generated exam to store as a draft.
type newExam struct {
	CandidateID   int
	JobID         *int
	JobTitle      string
	Difficulty    string
	Paper         ExamPaper
	TimeLimitSecs int
	CreatedBy     string
}

// InsertExam stores a draft.
func (r *Repository) InsertExam(ctx context.Context, tx pgx.Tx, n newExam) (int, error) {
	paper, err := json.Marshal(n.Paper)
	if err != nil {
		return 0, err
	}
	var title *string
	if n.JobTitle != "" {
		t := truncateRunes(n.JobTitle, 128)
		title = &t
	}
	var id int
	err = tx.QueryRow(ctx, `INSERT INTO written_exams (candidate_id, job_id, job_title, difficulty, questions, time_limit_seconds, created_by_user_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, n.CandidateID, n.JobID, title, n.Difficulty, paper, n.TimeLimitSecs, n.CreatedBy).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert exam: %w", err)
	}
	return id, nil
}

// SetExamLink gives an exam a new link: the hash replaces any earlier one (that link stops working), the exam is sent,
// and an exam being answered without a limit has its deadline moved to the new expiry.
func (r *Repository) SetExamLink(ctx context.Context, tx pgx.Tx, id int, hash []byte, expiry time.Time) error {
	tag, err := tx.Exec(ctx, `UPDATE written_exams SET status = 'sent', access_token_hash = $2, token_expiry = $3,
		sent_at = COALESCE(sent_at, now()),
		deadline_at = CASE WHEN started_at IS NOT NULL AND time_limit_seconds = 0 THEN $3 ELSE deadline_at END,
		updated_at = now()
		WHERE id = $1 AND status IN ('draft', 'sent')`, id, hash, expiry)
	if err != nil {
		return fmt.Errorf("set exam link: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrExamSendSubmitted
	}
	return nil
}

// DeleteExam removes an exam of a candidate (the table has no deleted_at: an exam that is withdrawn is gone).
func (r *Repository) DeleteExam(ctx context.Context, tx pgx.Tx, candidateID, examID int) error {
	tag, err := tx.Exec(ctx, `DELETE FROM written_exams WHERE id = $1 AND candidate_id = $2`, examID, candidateID)
	if err != nil {
		return fmt.Errorf("delete exam: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrExamNotFound
	}
	return nil
}

// ---------------------------------------------------------------- grading

// gradeLease is how long one grading may hold an exam; a grading that dies leaves the exam free again after it.
const gradeLease = 5 * time.Minute

// AcquireGradeLease takes the exam for a grading: false when another grading holds it.
func (r *Repository) AcquireGradeLease(ctx context.Context, examID int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE written_exams SET grade_lease_until = now() + make_interval(secs => $2)
		WHERE id = $1 AND (grade_lease_until IS NULL OR grade_lease_until < now())`, examID, gradeLease.Seconds())
	if err != nil {
		return false, fmt.Errorf("take grade lease: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ReleaseGradeLease lets go of the exam; ctx must outlive the grading (a cancelled grading releases too).
func (r *Repository) ReleaseGradeLease(ctx context.Context, examID int) error {
	_, err := r.pool.Exec(ctx, `UPDATE written_exams SET grade_lease_until = NULL WHERE id = $1`, examID)
	return err
}

// examGrade is a finished grading to store.
type examGrade struct {
	Total          int
	Recommendation string
	Grader         string
	Result         []byte
	GradedBy       *string
}

// SaveGrade stores a grading: the exam becomes graded. It is refused (ErrExamNotFound) for an exam that is gone or
// that was never submitted.
func (r *Repository) SaveGrade(ctx context.Context, tx pgx.Tx, examID int, g examGrade) error {
	tag, err := tx.Exec(ctx, `UPDATE written_exams SET status = 'graded', grade_result = $2, total_score = $3, ai_recommendation = $4,
		grader = $5, graded_at = now(), graded_by_user_id = $6, updated_at = now()
		WHERE id = $1 AND status IN ('submitted', 'graded')`, examID, g.Result, g.Total, g.Recommendation, g.Grader, g.GradedBy)
	if err != nil {
		return fmt.Errorf("save grade: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrExamNotFound
	}
	return nil
}

// SaveReview stores HR's overrides.
func (r *Repository) SaveReview(ctx context.Context, tx pgx.Tx, examID int, review []byte) error {
	_, err := tx.Exec(ctx, `UPDATE written_exams SET review = $2, updated_at = now() WHERE id = $1`, examID, review)
	if err != nil {
		return fmt.Errorf("save review: %w", err)
	}
	return nil
}

// UpdateGradeResult rewrites the result of a graded exam after a review changed its scores.
func (r *Repository) UpdateGradeResult(ctx context.Context, tx pgx.Tx, examID int, total int, recommendation string, result []byte) error {
	_, err := tx.Exec(ctx, `UPDATE written_exams SET grade_result = $2, total_score = $3, ai_recommendation = $4, updated_at = now()
		WHERE id = $1 AND status = 'graded'`, examID, result, total, recommendation)
	if err != nil {
		return fmt.Errorf("update grade result: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------- the interview questions of a candidate

// InterviewQuestionList reads the candidate's list (the candidate's row is locked by the caller).
func (r *Repository) InterviewQuestionList(ctx context.Context, tx pgx.Tx, candidateID int) ([]json.RawMessage, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT interview_question_bank FROM candidates WHERE id = $1`, candidateID).Scan(&raw); err != nil {
		return nil, fmt.Errorf("read interview questions: %w", err)
	}
	var list []json.RawMessage
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("read interview questions: %w", err)
		}
	}
	return list, nil
}

// SetInterviewQuestionList stores the candidate's list.
func (r *Repository) SetInterviewQuestionList(ctx context.Context, tx pgx.Tx, candidateID int, list []json.RawMessage) error {
	if list == nil {
		list = []json.RawMessage{}
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE candidates SET interview_question_bank = $2, updated_at = now() WHERE id = $1`, candidateID, raw)
	if err != nil {
		return fmt.Errorf("store interview questions: %w", err)
	}
	return nil
}

package exam

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const examColumns = `
	id, candidate_id, job_id, status, difficulty, questions, answers,
	access_token, token_expiry, time_limit_seconds, started_at, time_used_seconds, auto_submitted,
	switch_count, paste_count, fullscreen_exits, integrity, total_score, ai_recommendation, grade_result,
	sent_at, submitted_at, graded_at, created_by, created_at, updated_at, deleted_at
`

func scanExam(row pgx.Row) (*WrittenExam, error) {
	e := &WrittenExam{}
	err := row.Scan(
		&e.ID, &e.CandidateID, &e.JobID, &e.Status, &e.Difficulty, &e.Questions, &e.Answers,
		&e.AccessToken, &e.TokenExpiry, &e.TimeLimitSeconds, &e.StartedAt, &e.TimeUsedSeconds, &e.AutoSubmitted,
		&e.SwitchCount, &e.PasteCount, &e.FullscreenExits, &e.Integrity, &e.TotalScore, &e.AIRecommendation, &e.GradeResult,
		&e.SentAt, &e.SubmittedAt, &e.GradedAt, &e.CreatedBy, &e.CreatedAt, &e.UpdatedAt, &e.DeletedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to scan exam: %w", err)
	}
	return e, nil
}

func (r *Repository) CreateExam(ctx context.Context, e *WrittenExam) error {
	query := `
		INSERT INTO written_exams (candidate_id, job_id, status, difficulty, questions,
			time_limit_seconds, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		RETURNING id, created_at, updated_at
	`
	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		e.CandidateID, e.JobID, e.Status, e.Difficulty, e.Questions,
		e.TimeLimitSeconds, e.CreatedBy, now,
	).Scan(&e.ID, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create exam: %w", err)
	}
	return nil
}

func (r *Repository) GetExamByID(ctx context.Context, id int) (*WrittenExam, error) {
	query := fmt.Sprintf(`SELECT %s FROM written_exams WHERE id = $1 AND deleted_at IS NULL`, examColumns)
	return scanExam(r.pool.QueryRow(ctx, query, id))
}

func (r *Repository) GetExamByToken(ctx context.Context, token string) (*WrittenExam, error) {
	query := fmt.Sprintf(`SELECT %s FROM written_exams WHERE access_token = $1 AND deleted_at IS NULL`, examColumns)
	return scanExam(r.pool.QueryRow(ctx, query, token))
}

func (r *Repository) ListExamsByCandidate(ctx context.Context, candidateID int) ([]*WrittenExam, error) {
	query := fmt.Sprintf(`SELECT %s FROM written_exams WHERE candidate_id = $1 AND deleted_at IS NULL ORDER BY created_at DESC`, examColumns)
	rows, err := r.pool.Query(ctx, query, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to list exams: %w", err)
	}
	defer rows.Close()

	exams := make([]*WrittenExam, 0)
	for rows.Next() {
		e, err := scanExam(rows)
		if err != nil {
			return nil, err
		}
		exams = append(exams, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}
	return exams, nil
}

func (r *Repository) SetExamToken(ctx context.Context, id int, token string, expiry time.Time, status string, sentAt *time.Time) error {
	query := `
		UPDATE written_exams SET access_token = $2, token_expiry = $3, status = $4, sent_at = COALESCE(sent_at, $5), updated_at = $6
		WHERE id = $1 AND deleted_at IS NULL
	`
	result, err := r.pool.Exec(ctx, query, id, token, expiry, status, sentAt, time.Now())
	if err != nil {
		return fmt.Errorf("failed to set exam token: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("exam not found")
	}
	return nil
}

func (r *Repository) MarkExamStarted(ctx context.Context, id int, startedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE written_exams SET started_at = $2 WHERE id = $1 AND started_at IS NULL AND deleted_at IS NULL`, id, startedAt)
	return err
}

func (r *Repository) SubmitExam(ctx context.Context, id int, answers string, timeUsedSeconds *int, autoSubmitted bool, switchCount, pasteCount, fullscreenExits int, integrity *string) error {
	query := `
		UPDATE written_exams SET status = $2, answers = $3, time_used_seconds = $4, auto_submitted = $5,
			switch_count = $6, paste_count = $7, fullscreen_exits = $8, integrity = $9,
			submitted_at = $10, updated_at = $10
		WHERE id = $1 AND deleted_at IS NULL
	`
	now := time.Now()
	result, err := r.pool.Exec(ctx, query, id, StatusSubmitted, answers, timeUsedSeconds, autoSubmitted,
		switchCount, pasteCount, fullscreenExits, integrity, now)
	if err != nil {
		return fmt.Errorf("failed to submit exam: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("exam not found")
	}
	return nil
}

func (r *Repository) SaveGradeResult(ctx context.Context, id int, gradeResult string, totalScore int, recommendation string) error {
	query := `
		UPDATE written_exams SET status = $2, grade_result = $3, total_score = $4, ai_recommendation = $5,
			graded_at = $6, updated_at = $6
		WHERE id = $1 AND deleted_at IS NULL
	`
	now := time.Now()
	result, err := r.pool.Exec(ctx, query, id, StatusGraded, gradeResult, totalScore, recommendation, now)
	if err != nil {
		return fmt.Errorf("failed to save grade result: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("exam not found")
	}
	return nil
}

func (r *Repository) DeleteExam(ctx context.Context, id int) error {
	query := `UPDATE written_exams SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.pool.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete exam: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("exam not found")
	}
	return nil
}

// Cross-module read helpers (candidates/jobs are owned by the recruitment
// module; this mirrors recruitment.Repository.GetDepartmentInfo's pattern of
// querying another module's table directly rather than importing its package).
//
// Unlike rims-bodao (which persists raw resume_text on Candidate), DGT's
// candidates table only stores structured AI-extracted fields from the
// Phase 1 resume-scoring pipeline (ai_parsed_info/skill_assessment/etc, see
// recruitment/ai_analysis.go). Exam generation here builds its context from
// those structured fields plus current_title/experience rather than raw
// resume text - there is no raw resume text to re-read without going through
// the recruitment module's file storage, which this module intentionally
// does not depend on.

type candidateInfo struct {
	Name            string
	CurrentTitle    *string
	CurrentCompany  *string
	Experience      *int
	Education       *string
	AIParsedInfo    *string
	SkillAssessment *string
}

func (r *Repository) getCandidateInfo(ctx context.Context, candidateID int) (*candidateInfo, error) {
	query := `
		SELECT name, current_title, current_company, experience, education, ai_parsed_info, skill_assessment
		FROM candidates WHERE id = $1 AND deleted_at IS NULL
	`
	info := &candidateInfo{}
	err := r.pool.QueryRow(ctx, query, candidateID).Scan(
		&info.Name, &info.CurrentTitle, &info.CurrentCompany, &info.Experience,
		&info.Education, &info.AIParsedInfo, &info.SkillAssessment,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get candidate info: %w", err)
	}
	return info, nil
}

type jobInfo struct {
	Title            string
	Responsibilities *string
	Requirements     *string
}

func (r *Repository) getJobInfo(ctx context.Context, jobID int) (*jobInfo, error) {
	query := `SELECT title, responsibilities, requirements FROM jobs WHERE id = $1 AND deleted_at IS NULL`
	info := &jobInfo{}
	err := r.pool.QueryRow(ctx, query, jobID).Scan(&info.Title, &info.Responsibilities, &info.Requirements)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get job info: %w", err)
	}
	return info, nil
}

// getMostRecentApplicationJobID returns the job ID of the candidate's most
// recent (non-deleted) application, or 0 if none exists.
func (r *Repository) getMostRecentApplicationJobID(ctx context.Context, candidateID int) (int, error) {
	query := `SELECT job_id FROM applications WHERE candidate_id = $1 AND deleted_at IS NULL ORDER BY applied_at DESC LIMIT 1`
	var jobID int
	err := r.pool.QueryRow(ctx, query, candidateID).Scan(&jobID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to get candidate's most recent job: %w", err)
	}
	return jobID, nil
}

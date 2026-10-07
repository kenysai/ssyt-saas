package recruitment

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// querier is the subset of pgx shared by *pgxpool.Pool and pgx.Tx, so the
// same repository methods can run standalone or inside a transaction.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repository struct {
	pool *pgxpool.Pool
	db   querier
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, db: pool}
}

// withTx runs fn in a single transaction. fn receives a Repository whose
// methods all execute on that transaction; any error rolls everything back.
func (r *Repository) withTx(ctx context.Context, fn func(tx *Repository) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := fn(&Repository{pool: r.pool, db: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Job operations

func (r *Repository) CreateJob(ctx context.Context, job *Job) error {
	query := `
		INSERT INTO jobs (title, code, department_id, location, employment_type, status, headcount,
			min_salary, max_salary, currency, min_experience, max_experience, min_education,
			responsibilities, requirements, benefits, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $18)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.db.QueryRow(ctx, query,
		job.Title, job.Code, job.DepartmentID, job.Location, job.EmploymentType,
		job.Status, job.Headcount, job.MinSalary, job.MaxSalary, job.Currency,
		job.MinExperience, job.MaxExperience, job.MinEducation,
		job.Responsibilities, job.Requirements, job.Benefits, job.CreatedBy, now,
	).Scan(&job.ID, &job.CreatedAt, &job.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create job: %w", err)
	}
	return nil
}

const jobColumns = `
	id, title, code, department_id, location, employment_type, status, headcount, filled_count,
	min_salary, max_salary, currency, min_experience, max_experience, min_education,
	responsibilities, requirements, benefits, posted_at, closed_at, created_by,
	created_at, updated_at, deleted_at, stability_template
`

func scanJob(row pgx.Row) (*Job, error) {
	job := &Job{}
	err := row.Scan(
		&job.ID, &job.Title, &job.Code, &job.DepartmentID, &job.Location, &job.EmploymentType,
		&job.Status, &job.Headcount, &job.FilledCount, &job.MinSalary, &job.MaxSalary, &job.Currency,
		&job.MinExperience, &job.MaxExperience, &job.MinEducation,
		&job.Responsibilities, &job.Requirements, &job.Benefits,
		&job.PostedAt, &job.ClosedAt, &job.CreatedBy,
		&job.CreatedAt, &job.UpdatedAt, &job.DeletedAt, &job.StabilityTemplate,
	)
	return job, err
}

func (r *Repository) GetJobByID(ctx context.Context, id int) (*Job, error) {
	query := fmt.Sprintf(`SELECT %s FROM jobs WHERE id = $1 AND deleted_at IS NULL`, jobColumns)

	job, err := scanJob(r.db.QueryRow(ctx, query, id))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get job: %w", err)
	}
	return job, nil
}

// GetJobsByIDs batch-loads non-deleted jobs keyed by ID; missing IDs are
// simply absent from the map.
func (r *Repository) GetJobsByIDs(ctx context.Context, ids []int) (map[int]*Job, error) {
	jobs := make(map[int]*Job, len(ids))
	if len(ids) == 0 {
		return jobs, nil
	}
	query := fmt.Sprintf(`SELECT %s FROM jobs WHERE id = ANY($1) AND deleted_at IS NULL`, jobColumns)
	rows, err := r.db.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to get jobs: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan job: %w", err)
		}
		jobs[job.ID] = job
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate jobs: %w", err)
	}
	return jobs, nil
}

func (r *Repository) ListJobs(ctx context.Context, filter *JobFilter) ([]*Job, int, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "j.deleted_at IS NULL")

	if filter.Title != "" {
		conditions = append(conditions, fmt.Sprintf("j.title ILIKE $%d", argIndex))
		args = append(args, "%"+filter.Title+"%")
		argIndex++
	}
	if filter.DepartmentID != nil {
		conditions = append(conditions, fmt.Sprintf("j.department_id = $%d", argIndex))
		args = append(args, *filter.DepartmentID)
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("j.status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}

	whereClause := strings.Join(conditions, " AND ")

	// Count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM jobs j WHERE %s", whereClause)
	var total int
	err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count jobs: %w", err)
	}

	// List
	page, pageSize := pagination.Normalize(filter.Page, filter.PageSize)
	offset := (page - 1) * pageSize
	args = append(args, pageSize, offset)

	listQuery := fmt.Sprintf(`
		SELECT j.id, j.title, j.code, j.department_id, j.location, j.employment_type, j.status,
			j.headcount, j.filled_count, j.min_salary, j.max_salary, j.currency,
			j.min_experience, j.max_experience, j.min_education,
			j.responsibilities, j.requirements, j.benefits, j.posted_at, j.closed_at, j.created_by,
			j.created_at, j.updated_at, j.deleted_at, d.id, d.name
		FROM jobs j
		LEFT JOIN departments d ON d.id = j.department_id AND d.deleted_at IS NULL
		WHERE %s ORDER BY j.created_at DESC LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	rows, err := r.db.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list jobs: %w", err)
	}
	defer rows.Close()

	jobs := make([]*Job, 0)
	for rows.Next() {
		job := &Job{}
		var deptID *int
		var deptName *string
		err := rows.Scan(
			&job.ID, &job.Title, &job.Code, &job.DepartmentID, &job.Location, &job.EmploymentType,
			&job.Status, &job.Headcount, &job.FilledCount, &job.MinSalary, &job.MaxSalary, &job.Currency,
			&job.MinExperience, &job.MaxExperience, &job.MinEducation,
			&job.Responsibilities, &job.Requirements, &job.Benefits,
			&job.PostedAt, &job.ClosedAt, &job.CreatedBy,
			&job.CreatedAt, &job.UpdatedAt, &job.DeletedAt, &deptID, &deptName,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan job: %w", err)
		}
		if deptID != nil && deptName != nil {
			job.Department = &DepartmentInfo{ID: *deptID, Name: *deptName}
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("failed to iterate jobs: %w", err)
	}

	return jobs, total, nil
}

func (r *Repository) UpdateJob(ctx context.Context, job *Job) error {
	query := `
		UPDATE jobs SET title = $2, code = $3, department_id = $4, location = $5, headcount = $6,
			min_salary = $7, max_salary = $8, currency = $9, min_experience = $10, max_experience = $11,
			min_education = $12, responsibilities = $13, requirements = $14, benefits = $15, updated_at = $16
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.db.Exec(ctx, query,
		job.ID, job.Title, job.Code, job.DepartmentID, job.Location, job.Headcount,
		job.MinSalary, job.MaxSalary, job.Currency, job.MinExperience, job.MaxExperience,
		job.MinEducation, job.Responsibilities, job.Requirements, job.Benefits, now,
	)

	if err != nil {
		return fmt.Errorf("failed to update job: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrJobNotFound
	}

	job.UpdatedAt = now
	return nil
}

func (r *Repository) UpdateJobStatus(ctx context.Context, id int, status JobStatus) error {
	// posted_at is stamped the first time a job is opened; closed_at is stamped
	// when it is closed/filled and cleared again when it is reopened.
	query := `
		UPDATE jobs SET
			status = $2::varchar,
			posted_at = CASE WHEN $2::varchar = 'open' THEN COALESCE(posted_at, $3) ELSE posted_at END,
			closed_at = CASE
				WHEN $2::varchar IN ('closed', 'filled') THEN COALESCE(closed_at, $3)
				WHEN $2::varchar = 'open' THEN NULL
				ELSE closed_at END,
			updated_at = $3
		WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, string(status), time.Now())
	if err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrJobNotFound
	}
	return nil
}

// IncrementJobFilledCount atomically bumps filled_count and flips the job to
// "filled" once filled_count reaches headcount, in one statement so
// concurrent hires can't lose an increment. A missing/soft-deleted job is not
// an error (the hire itself still stands).
func (r *Repository) IncrementJobFilledCount(ctx context.Context, id int) error {
	query := `
		UPDATE jobs SET
			filled_count = filled_count + 1,
			status = CASE WHEN filled_count + 1 >= headcount THEN $2 ELSE status END,
			closed_at = CASE WHEN filled_count + 1 >= headcount THEN COALESCE(closed_at, $3) ELSE closed_at END,
			updated_at = $3
		WHERE id = $1 AND deleted_at IS NULL
	`
	if _, err := r.db.Exec(ctx, query, id, JobStatusFilled, time.Now()); err != nil {
		return fmt.Errorf("failed to increment job filled count: %w", err)
	}
	return nil
}

// UpdateJobStabilityTemplate sets the phone-assessment question template for
// a job. stabilityTemplate is a raw JSON array string, e.g. `["Q1","Q2"]`.
func (r *Repository) UpdateJobStabilityTemplate(ctx context.Context, id int, stabilityTemplate string) error {
	query := `UPDATE jobs SET stability_template = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, stabilityTemplate, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update job stability template: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrJobNotFound
	}
	return nil
}

func (r *Repository) DeleteJob(ctx context.Context, id int) error {
	query := `UPDATE jobs SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete job: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrJobNotFound
	}
	return nil
}

// Candidate operations

func (r *Repository) CreateCandidate(ctx context.Context, candidate *Candidate) error {
	query := `
		INSERT INTO candidates (name, email, phone, source, source_detail, status, current_company,
			current_title, experience, education, location, expected_salary, currency, available_date,
			resume_url, linkedin_url, notes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $18)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.db.QueryRow(ctx, query,
		candidate.Name, candidate.Email, candidate.Phone, candidate.Source, candidate.SourceDetail,
		candidate.Status, candidate.CurrentCompany, candidate.CurrentTitle, candidate.Experience,
		candidate.Education, candidate.Location, candidate.ExpectedSalary, candidate.Currency,
		candidate.AvailableDate, candidate.ResumeURL, candidate.LinkedInURL, candidate.Notes, now,
	).Scan(&candidate.ID, &candidate.CreatedAt, &candidate.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create candidate: %w", err)
	}
	return nil
}

const candidateColumns = `
	id, name, email, phone, source, source_detail, status, current_company, current_title,
	experience, education, location, expected_salary, currency, available_date,
	resume_url, linkedin_url, notes, created_at, updated_at, deleted_at,
	ai_parsed_info, ai_match_score, work_experience, project_experience,
	ai_education, skill_assessment, ai_mandatory_check, analysis_status, stability_qa,
	stability_risk_score, stability_risk_confidence, stability_risk_label, stability_risk_assessed_at
`

func (r *Repository) GetCandidateByID(ctx context.Context, id int) (*Candidate, error) {
	query := fmt.Sprintf(`SELECT %s FROM candidates WHERE id = $1 AND deleted_at IS NULL`, candidateColumns)

	candidate, err := scanCandidate(r.db.QueryRow(ctx, query, id))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	return candidate, nil
}

// GetCandidatesByIDs batch-loads non-deleted candidates keyed by ID; missing
// IDs are simply absent from the map.
func (r *Repository) GetCandidatesByIDs(ctx context.Context, ids []int) (map[int]*Candidate, error) {
	candidates := make(map[int]*Candidate, len(ids))
	if len(ids) == 0 {
		return candidates, nil
	}
	query := fmt.Sprintf(`SELECT %s FROM candidates WHERE id = ANY($1) AND deleted_at IS NULL`, candidateColumns)
	rows, err := r.db.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidates: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		candidate, err := scanCandidate(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan candidate: %w", err)
		}
		candidates[candidate.ID] = candidate
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate candidates: %w", err)
	}
	return candidates, nil
}

func scanCandidate(row pgx.Row) (*Candidate, error) {
	candidate := &Candidate{}
	err := row.Scan(
		&candidate.ID, &candidate.Name, &candidate.Email, &candidate.Phone,
		&candidate.Source, &candidate.SourceDetail, &candidate.Status,
		&candidate.CurrentCompany, &candidate.CurrentTitle, &candidate.Experience,
		&candidate.Education, &candidate.Location, &candidate.ExpectedSalary, &candidate.Currency,
		&candidate.AvailableDate, &candidate.ResumeURL, &candidate.LinkedInURL, &candidate.Notes,
		&candidate.CreatedAt, &candidate.UpdatedAt, &candidate.DeletedAt,
		&candidate.AIParsedInfo, &candidate.AIMatchScore, &candidate.WorkExperience, &candidate.ProjectExperience,
		&candidate.AIEducation, &candidate.SkillAssessment, &candidate.AIMandatoryCheck, &candidate.AnalysisStatus,
		&candidate.StabilityQA,
		&candidate.StabilityRiskScore, &candidate.StabilityRiskConfidence, &candidate.StabilityRiskLabel, &candidate.StabilityRiskAssessedAt,
	)
	return candidate, err
}

func (r *Repository) GetCandidateByPhone(ctx context.Context, phone string) (*Candidate, error) {
	query := `
		SELECT id, name, email, phone, source, source_detail, status, current_company, current_title,
			experience, education, location, expected_salary, currency, available_date,
			resume_url, linkedin_url, notes, created_at, updated_at, deleted_at
		FROM candidates WHERE phone = $1 AND deleted_at IS NULL
	`

	candidate := &Candidate{}
	err := r.db.QueryRow(ctx, query, phone).Scan(
		&candidate.ID, &candidate.Name, &candidate.Email, &candidate.Phone,
		&candidate.Source, &candidate.SourceDetail, &candidate.Status,
		&candidate.CurrentCompany, &candidate.CurrentTitle, &candidate.Experience,
		&candidate.Education, &candidate.Location, &candidate.ExpectedSalary, &candidate.Currency,
		&candidate.AvailableDate, &candidate.ResumeURL, &candidate.LinkedInURL, &candidate.Notes,
		&candidate.CreatedAt, &candidate.UpdatedAt, &candidate.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get candidate by phone: %w", err)
	}
	return candidate, nil
}

func (r *Repository) ListCandidates(ctx context.Context, filter *CandidateFilter) ([]*Candidate, int, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "c.deleted_at IS NULL")

	if filter.Name != "" {
		conditions = append(conditions, fmt.Sprintf("c.name ILIKE $%d", argIndex))
		args = append(args, "%"+filter.Name+"%")
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("c.status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}
	if filter.Source != "" {
		conditions = append(conditions, fmt.Sprintf("c.source = $%d", argIndex))
		args = append(args, filter.Source)
		argIndex++
	}
	if filter.JobID != nil {
		conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM applications a WHERE a.candidate_id = c.id AND a.job_id = $%d AND a.deleted_at IS NULL)", argIndex))
		args = append(args, *filter.JobID)
		argIndex++
	}

	whereClause := strings.Join(conditions, " AND ")

	// Count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM candidates c WHERE %s", whereClause)
	var total int
	err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count candidates: %w", err)
	}

	// List
	page, pageSize := pagination.Normalize(filter.Page, filter.PageSize)
	offset := (page - 1) * pageSize
	args = append(args, pageSize, offset)

	listQuery := fmt.Sprintf(`
		SELECT c.id, c.name, c.email, c.phone, c.source, c.source_detail, c.status, c.current_company,
			c.current_title, c.experience, c.education, c.location, c.expected_salary, c.currency,
			c.available_date, c.resume_url, c.linkedin_url, c.notes, c.created_at, c.updated_at, c.deleted_at,
			c.ai_match_score, c.analysis_status, c.stability_risk_score, c.stability_risk_label
		FROM candidates c WHERE %s ORDER BY c.created_at DESC LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	rows, err := r.db.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list candidates: %w", err)
	}
	defer rows.Close()

	candidates := make([]*Candidate, 0)
	for rows.Next() {
		candidate := &Candidate{}
		err := rows.Scan(
			&candidate.ID, &candidate.Name, &candidate.Email, &candidate.Phone,
			&candidate.Source, &candidate.SourceDetail, &candidate.Status,
			&candidate.CurrentCompany, &candidate.CurrentTitle, &candidate.Experience,
			&candidate.Education, &candidate.Location, &candidate.ExpectedSalary, &candidate.Currency,
			&candidate.AvailableDate, &candidate.ResumeURL, &candidate.LinkedInURL, &candidate.Notes,
			&candidate.CreatedAt, &candidate.UpdatedAt, &candidate.DeletedAt,
			&candidate.AIMatchScore, &candidate.AnalysisStatus, &candidate.StabilityRiskScore, &candidate.StabilityRiskLabel,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan candidate: %w", err)
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return candidates, total, nil
}

func (r *Repository) UpdateCandidate(ctx context.Context, candidate *Candidate) error {
	query := `
		UPDATE candidates SET name = $2, email = $3, phone = $4, source_detail = $5,
			current_company = $6, current_title = $7, experience = $8, education = $9, location = $10,
			expected_salary = $11, currency = $12, available_date = $13, resume_url = $14,
			linkedin_url = $15, notes = $16, updated_at = $17
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.db.Exec(ctx, query,
		candidate.ID, candidate.Name, candidate.Email, candidate.Phone, candidate.SourceDetail,
		candidate.CurrentCompany, candidate.CurrentTitle, candidate.Experience,
		candidate.Education, candidate.Location, candidate.ExpectedSalary, candidate.Currency,
		candidate.AvailableDate, candidate.ResumeURL, candidate.LinkedInURL, candidate.Notes, now,
	)

	if err != nil {
		return fmt.Errorf("failed to update candidate: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrCandidateNotFound
	}

	candidate.UpdatedAt = now
	return nil
}

func (r *Repository) UpdateCandidateStatus(ctx context.Context, id int, status CandidateStatus) error {
	query := `UPDATE candidates SET status = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, status, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update candidate status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrCandidateNotFound
	}
	return nil
}

// UpdateCandidateStabilityQA sets the phone-assessment answer record.
// stabilityQA is a raw JSON array string, e.g. `[{"question":"Q1","answer":"A1"}]`.
func (r *Repository) UpdateCandidateStabilityQA(ctx context.Context, id int, stabilityQA string) error {
	query := `UPDATE candidates SET stability_qa = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, stabilityQA, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update candidate stability qa: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrCandidateNotFound
	}
	return nil
}

// UpdateCandidateStabilityRiskAssessment persists the TypeSafe job-hopping
// risk judgment computed from the candidate's stability_qa.
func (r *Repository) UpdateCandidateStabilityRiskAssessment(ctx context.Context, id int, score, confidence float64, label string, assessedAt time.Time) error {
	query := `
		UPDATE candidates SET
			stability_risk_score = $2, stability_risk_confidence = $3, stability_risk_label = $4,
			stability_risk_assessed_at = $5, updated_at = $5
		WHERE id = $1 AND deleted_at IS NULL
	`
	result, err := r.db.Exec(ctx, query, id, score, confidence, label, assessedAt)
	if err != nil {
		return fmt.Errorf("failed to update candidate stability risk assessment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrCandidateNotFound
	}
	return nil
}

// UpdateCandidateAIAnalysis persists the result of an AI resume analysis run.
// analysisStatus is one of "analyzing", "done", "failed".
func (r *Repository) UpdateCandidateAIAnalysis(ctx context.Context, id int, candidate *Candidate) error {
	query := `
		UPDATE candidates SET
			name = $2, phone = $3, email = $4,
			ai_parsed_info = $5, ai_match_score = $6, work_experience = $7, project_experience = $8,
			ai_education = $9, skill_assessment = $10, ai_mandatory_check = $11, analysis_status = $12,
			current_company = $13, current_title = $14, expected_salary = $15,
			updated_at = $16
		WHERE id = $1 AND deleted_at IS NULL
	`
	result, err := r.db.Exec(ctx, query,
		id, candidate.Name, candidate.Phone, candidate.Email,
		candidate.AIParsedInfo, candidate.AIMatchScore, candidate.WorkExperience, candidate.ProjectExperience,
		candidate.AIEducation, candidate.SkillAssessment, candidate.AIMandatoryCheck, candidate.AnalysisStatus,
		candidate.CurrentCompany, candidate.CurrentTitle, candidate.ExpectedSalary,
		time.Now(),
	)
	if err != nil {
		return fmt.Errorf("failed to update candidate ai analysis: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrCandidateNotFound
	}
	return nil
}

// UpdateCandidateAnalysisStatus updates only the analysis_status column, used
// to mark a candidate as "analyzing" before the AI call starts.
func (r *Repository) UpdateCandidateAnalysisStatus(ctx context.Context, id int, status string) error {
	query := `UPDATE candidates SET analysis_status = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, status, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update candidate analysis status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrCandidateNotFound
	}
	return nil
}

func (r *Repository) DeleteCandidate(ctx context.Context, id int) error {
	query := `UPDATE candidates SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete candidate: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrCandidateNotFound
	}
	return nil
}

// Application operations

func (r *Repository) CreateApplication(ctx context.Context, app *Application) error {
	query := `
		INSERT INTO applications (candidate_id, job_id, status, applied_at, updated_at)
		VALUES ($1, $2, $3, $4, $4)
		RETURNING id, applied_at, updated_at
	`

	now := time.Now()
	err := r.db.QueryRow(ctx, query,
		app.CandidateID, app.JobID, app.Status, now,
	).Scan(&app.ID, &app.AppliedAt, &app.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create application: %w", err)
	}
	return nil
}

func (r *Repository) GetApplicationByID(ctx context.Context, id int) (*Application, error) {
	query := `
		SELECT id, candidate_id, job_id, status, applied_at, updated_at, deleted_at
		FROM applications WHERE id = $1 AND deleted_at IS NULL
	`

	app := &Application{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&app.ID, &app.CandidateID, &app.JobID, &app.Status,
		&app.AppliedAt, &app.UpdatedAt, &app.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get application: %w", err)
	}
	return app, nil
}

func (r *Repository) ListApplications(ctx context.Context, jobID *int, candidateID *int) ([]*Application, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "a.deleted_at IS NULL")

	if jobID != nil {
		conditions = append(conditions, fmt.Sprintf("a.job_id = $%d", argIndex))
		args = append(args, *jobID)
		argIndex++
	}
	if candidateID != nil {
		conditions = append(conditions, fmt.Sprintf("a.candidate_id = $%d", argIndex))
		args = append(args, *candidateID)
		argIndex++
	}

	return r.listApplicationsWhere(ctx, strings.Join(conditions, " AND "), args...)
}

// ListApplicationsByCandidateIDs batch-loads applications (with their job
// summary) for many candidates, grouped by candidate ID and ordered by
// applied_at DESC like ListApplications.
func (r *Repository) ListApplicationsByCandidateIDs(ctx context.Context, candidateIDs []int) (map[int][]*Application, error) {
	grouped := make(map[int][]*Application, len(candidateIDs))
	if len(candidateIDs) == 0 {
		return grouped, nil
	}
	apps, err := r.listApplicationsWhere(ctx, "a.deleted_at IS NULL AND a.candidate_id = ANY($1)", candidateIDs)
	if err != nil {
		return nil, err
	}
	for _, app := range apps {
		grouped[app.CandidateID] = append(grouped[app.CandidateID], app)
	}
	return grouped, nil
}

// GetApplicationsByIDs batch-loads non-deleted applications keyed by ID.
func (r *Repository) GetApplicationsByIDs(ctx context.Context, ids []int) (map[int]*Application, error) {
	apps := make(map[int]*Application, len(ids))
	if len(ids) == 0 {
		return apps, nil
	}
	query := `
		SELECT id, candidate_id, job_id, status, applied_at, updated_at, deleted_at
		FROM applications WHERE id = ANY($1) AND deleted_at IS NULL
	`
	rows, err := r.db.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to get applications: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		app := &Application{}
		if err := rows.Scan(
			&app.ID, &app.CandidateID, &app.JobID, &app.Status,
			&app.AppliedAt, &app.UpdatedAt, &app.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan application: %w", err)
		}
		apps[app.ID] = app
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate applications: %w", err)
	}
	return apps, nil
}

func (r *Repository) listApplicationsWhere(ctx context.Context, whereClause string, args ...any) ([]*Application, error) {
	query := fmt.Sprintf(`
		SELECT a.id, a.candidate_id, a.job_id, a.status, a.applied_at, a.updated_at, a.deleted_at,
		       j.id, j.title, j.code, j.department_id, j.location, j.employment_type, j.status, j.headcount, j.filled_count
		FROM applications a
		LEFT JOIN jobs j ON a.job_id = j.id AND j.deleted_at IS NULL
		WHERE %s ORDER BY a.applied_at DESC
	`, whereClause)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list applications: %w", err)
	}
	defer rows.Close()

	apps := make([]*Application, 0)
	for rows.Next() {
		app := &Application{}
		var jobID sql.NullInt64
		var jobTitle, jobCode, jobLocation, jobEmpType, jobStatus sql.NullString
		var deptID sql.NullInt64
		var jobHeadcount, jobFilledCount sql.NullInt64

		err := rows.Scan(
			&app.ID, &app.CandidateID, &app.JobID, &app.Status,
			&app.AppliedAt, &app.UpdatedAt, &app.DeletedAt,
			&jobID, &jobTitle, &jobCode, &deptID, &jobLocation, &jobEmpType, &jobStatus, &jobHeadcount, &jobFilledCount,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan application: %w", err)
		}

		if jobID.Valid {
			code := (*string)(nil)
			if jobCode.Valid {
				code = &jobCode.String
			}
			var deptIDPtr *int
			if deptID.Valid {
				id := int(deptID.Int64)
				deptIDPtr = &id
			}
			var location *string
			if jobLocation.Valid {
				location = &jobLocation.String
			}

			app.Job = &Job{
				ID:             int(jobID.Int64),
				Title:          jobTitle.String,
				Code:           code,
				DepartmentID:   deptIDPtr,
				Location:       location,
				EmploymentType: jobEmpType.String,
				Status:         JobStatus(jobStatus.String),
				Headcount:      int(jobHeadcount.Int64),
				FilledCount:    int(jobFilledCount.Int64),
			}
		}

		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return apps, nil
}

func (r *Repository) UpdateApplicationStatus(ctx context.Context, id int, status CandidateStatus) error {
	query := `UPDATE applications SET status = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, status, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update application status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

// lockApplicationStatus returns the application's current status and, when
// run inside a transaction, row-locks it until commit so concurrent status
// changes serialize.
func (r *Repository) lockApplicationStatus(ctx context.Context, id int) (CandidateStatus, error) {
	var status CandidateStatus
	err := r.db.QueryRow(ctx,
		`SELECT status FROM applications WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id,
	).Scan(&status)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", ErrApplicationNotFound
		}
		return "", fmt.Errorf("failed to lock application: %w", err)
	}
	return status, nil
}

func (r *Repository) DeleteApplication(ctx context.Context, id int) error {
	query := `UPDATE applications SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete application: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

// Interview operations

func (r *Repository) CreateInterview(ctx context.Context, interview *Interview) error {
	query := `
		INSERT INTO interviews (application_id, type, round, status, scheduled_at, duration, location,
			notes, feedback, rating, recommendation, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.db.QueryRow(ctx, query,
		interview.ApplicationID, interview.Type, interview.Round, interview.Status,
		interview.ScheduledAt, interview.Duration, interview.Location,
		interview.Notes, interview.Feedback, interview.Rating, interview.Recommendation, now,
	).Scan(&interview.ID, &interview.CreatedAt, &interview.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create interview: %w", err)
	}
	return nil
}

func (r *Repository) GetInterviewByID(ctx context.Context, id int) (*Interview, error) {
	query := `
		SELECT id, application_id, type, round, status, scheduled_at, duration, location,
			notes, feedback, rating, recommendation, created_at, updated_at, deleted_at
		FROM interviews WHERE id = $1 AND deleted_at IS NULL
	`

	interview := &Interview{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&interview.ID, &interview.ApplicationID, &interview.Type, &interview.Round, &interview.Status,
		&interview.ScheduledAt, &interview.Duration, &interview.Location,
		&interview.Notes, &interview.Feedback, &interview.Rating, &interview.Recommendation,
		&interview.CreatedAt, &interview.UpdatedAt, &interview.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get interview: %w", err)
	}
	return interview, nil
}

func (r *Repository) ListInterviews(ctx context.Context, applicationID int) ([]*Interview, error) {
	query := `
		SELECT id, application_id, type, round, status, scheduled_at, duration, location,
			notes, feedback, rating, recommendation, created_at, updated_at, deleted_at
		FROM interviews WHERE application_id = $1 AND deleted_at IS NULL ORDER BY round
	`

	rows, err := r.db.Query(ctx, query, applicationID)
	if err != nil {
		return nil, fmt.Errorf("failed to list interviews: %w", err)
	}
	defer rows.Close()

	interviews := make([]*Interview, 0)
	for rows.Next() {
		i := &Interview{}
		err := rows.Scan(
			&i.ID, &i.ApplicationID, &i.Type, &i.Round, &i.Status,
			&i.ScheduledAt, &i.Duration, &i.Location,
			&i.Notes, &i.Feedback, &i.Rating, &i.Recommendation,
			&i.CreatedAt, &i.UpdatedAt, &i.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan interview: %w", err)
		}
		interviews = append(interviews, i)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return interviews, nil
}

func (r *Repository) UpdateInterview(ctx context.Context, interview *Interview) error {
	query := `
		UPDATE interviews SET scheduled_at = $2, duration = $3, location = $4, notes = $5,
			feedback = $6, rating = $7, recommendation = $8, updated_at = $9
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.db.Exec(ctx, query,
		interview.ID, interview.ScheduledAt, interview.Duration, interview.Location,
		interview.Notes, interview.Feedback, interview.Rating, interview.Recommendation, now,
	)

	if err != nil {
		return fmt.Errorf("failed to update interview: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrInterviewNotFound
	}

	interview.UpdatedAt = now
	return nil
}

func (r *Repository) UpdateInterviewStatus(ctx context.Context, id int, status InterviewStatus) error {
	query := `UPDATE interviews SET status = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, status, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update interview status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrInterviewNotFound
	}
	return nil
}

func (r *Repository) DeleteInterview(ctx context.Context, id int) error {
	query := `UPDATE interviews SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete interview: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrInterviewNotFound
	}
	return nil
}

// Interviewer operations

func (r *Repository) CreateInterviewer(ctx context.Context, interviewer *Interviewer) error {
	query := `
		INSERT INTO interviewers (interview_id, employee_id, is_primary, feedback, rating, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at
	`

	err := r.db.QueryRow(ctx, query,
		interviewer.InterviewID, interviewer.EmployeeID, interviewer.IsPrimary,
		interviewer.Feedback, interviewer.Rating, interviewer.CreatedAt,
	).Scan(&interviewer.ID, &interviewer.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to create interviewer: %w", err)
	}
	return nil
}

func (r *Repository) GetInterviewers(ctx context.Context, interviewID int) ([]*Interviewer, error) {
	query := `
		SELECT id, interview_id, employee_id, is_primary, feedback, rating, created_at
		FROM interviewers WHERE interview_id = $1
	`

	rows, err := r.db.Query(ctx, query, interviewID)
	if err != nil {
		return nil, fmt.Errorf("failed to get interviewers: %w", err)
	}
	defer rows.Close()

	interviewers := make([]*Interviewer, 0)
	for rows.Next() {
		i := &Interviewer{}
		err := rows.Scan(
			&i.ID, &i.InterviewID, &i.EmployeeID, &i.IsPrimary,
			&i.Feedback, &i.Rating, &i.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan interviewer: %w", err)
		}
		interviewers = append(interviewers, i)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return interviewers, nil
}

// GetInterviewersByInterviewIDs batch-loads interviewers grouped by
// interview ID.
func (r *Repository) GetInterviewersByInterviewIDs(ctx context.Context, interviewIDs []int) (map[int][]*Interviewer, error) {
	grouped := make(map[int][]*Interviewer, len(interviewIDs))
	if len(interviewIDs) == 0 {
		return grouped, nil
	}
	query := `
		SELECT id, interview_id, employee_id, is_primary, feedback, rating, created_at
		FROM interviewers WHERE interview_id = ANY($1)
	`
	rows, err := r.db.Query(ctx, query, interviewIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get interviewers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		i := &Interviewer{}
		if err := rows.Scan(
			&i.ID, &i.InterviewID, &i.EmployeeID, &i.IsPrimary,
			&i.Feedback, &i.Rating, &i.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan interviewer: %w", err)
		}
		grouped[i.InterviewID] = append(grouped[i.InterviewID], i)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate interviewers: %w", err)
	}
	return grouped, nil
}

func (r *Repository) UpdateInterviewerFeedback(ctx context.Context, id int, feedback string, rating int) error {
	query := `UPDATE interviewers SET feedback = $2, rating = $3 WHERE id = $1`
	result, err := r.db.Exec(ctx, query, id, feedback, rating)
	if err != nil {
		return fmt.Errorf("failed to update interviewer feedback: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrInterviewerNotFound
	}
	return nil
}

// Offer operations

func (r *Repository) CreateOffer(ctx context.Context, offer *Offer) error {
	query := `
		INSERT INTO offers (application_id, status, position_title, department_id, salary, currency,
			salary_frequency, bonus, start_date, probation_months, work_location, benefits, notes,
			sent_at, expires_at, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $17)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.db.QueryRow(ctx, query,
		offer.ApplicationID, offer.Status, offer.PositionTitle, offer.DepartmentID,
		offer.Salary, offer.Currency, offer.SalaryFrequency, offer.Bonus,
		offer.StartDate, offer.ProbationMonths, offer.WorkLocation, offer.Benefits, offer.Notes,
		offer.SentAt, offer.ExpiresAt, offer.CreatedBy, now,
	).Scan(&offer.ID, &offer.CreatedAt, &offer.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create offer: %w", err)
	}
	return nil
}

func (r *Repository) GetOfferByID(ctx context.Context, id int) (*Offer, error) {
	query := `
		SELECT id, application_id, status, position_title, department_id, salary, currency,
			salary_frequency, bonus, start_date, probation_months, work_location, benefits, notes,
			sent_at, expires_at, responded_at, created_by, created_at, updated_at, deleted_at
		FROM offers WHERE id = $1 AND deleted_at IS NULL
	`

	offer := &Offer{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&offer.ID, &offer.ApplicationID, &offer.Status, &offer.PositionTitle, &offer.DepartmentID,
		&offer.Salary, &offer.Currency, &offer.SalaryFrequency, &offer.Bonus,
		&offer.StartDate, &offer.ProbationMonths, &offer.WorkLocation, &offer.Benefits, &offer.Notes,
		&offer.SentAt, &offer.ExpiresAt, &offer.RespondedAt, &offer.CreatedBy,
		&offer.CreatedAt, &offer.UpdatedAt, &offer.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get offer: %w", err)
	}
	return offer, nil
}

func (r *Repository) ListOffers(ctx context.Context, applicationID *int) ([]*Offer, error) {
	var conditions []string
	var args []any

	conditions = append(conditions, "deleted_at IS NULL")

	if applicationID != nil {
		conditions = append(conditions, "application_id = $1")
		args = append(args, *applicationID)
	}

	whereClause := strings.Join(conditions, " AND ")

	query := fmt.Sprintf(`
		SELECT id, application_id, status, position_title, department_id, salary, currency,
			salary_frequency, bonus, start_date, probation_months, work_location, benefits, notes,
			sent_at, expires_at, responded_at, created_by, created_at, updated_at, deleted_at
		FROM offers WHERE %s ORDER BY created_at DESC
	`, whereClause)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list offers: %w", err)
	}
	defer rows.Close()

	offers := make([]*Offer, 0)
	for rows.Next() {
		offer := &Offer{}
		err := rows.Scan(
			&offer.ID, &offer.ApplicationID, &offer.Status, &offer.PositionTitle, &offer.DepartmentID,
			&offer.Salary, &offer.Currency, &offer.SalaryFrequency, &offer.Bonus,
			&offer.StartDate, &offer.ProbationMonths, &offer.WorkLocation, &offer.Benefits, &offer.Notes,
			&offer.SentAt, &offer.ExpiresAt, &offer.RespondedAt, &offer.CreatedBy,
			&offer.CreatedAt, &offer.UpdatedAt, &offer.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan offer: %w", err)
		}
		offers = append(offers, offer)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return offers, nil
}

func (r *Repository) UpdateOffer(ctx context.Context, offer *Offer) error {
	query := `
		UPDATE offers SET position_title = $2, salary = $3, currency = $4, salary_frequency = $5,
			bonus = $6, start_date = $7, probation_months = $8, work_location = $9, benefits = $10,
			notes = $11, expires_at = $12, updated_at = $13
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.db.Exec(ctx, query,
		offer.ID, offer.PositionTitle, offer.Salary, offer.Currency, offer.SalaryFrequency,
		offer.Bonus, offer.StartDate, offer.ProbationMonths, offer.WorkLocation,
		offer.Benefits, offer.Notes, offer.ExpiresAt, now,
	)

	if err != nil {
		return fmt.Errorf("failed to update offer: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrOfferNotFound
	}

	offer.UpdatedAt = now
	return nil
}

// TransitionOfferStatus moves an offer to `to` only if its current status is
// one of `from` (compare-and-set), so concurrent accept/reject/withdraw
// requests can't both win. Returns ErrOfferNotFound if the offer doesn't
// exist and ErrOfferNotPending if it exists but is in another state.
func (r *Repository) TransitionOfferStatus(ctx context.Context, id int, from []OfferStatus, to OfferStatus) error {
	fromStrs := make([]string, len(from))
	for i, f := range from {
		fromStrs[i] = string(f)
	}
	now := time.Now()
	query := `
		UPDATE offers SET status = $2, responded_at = $3, updated_at = $3
		WHERE id = $1 AND status = ANY($4) AND deleted_at IS NULL
	`
	result, err := r.db.Exec(ctx, query, id, to, now, fromStrs)
	if err != nil {
		return fmt.Errorf("failed to update offer status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return r.offerMissingOrNotPending(ctx, id)
	}
	return nil
}

// offerMissingOrNotPending distinguishes the two reasons a guarded offer
// UPDATE can affect zero rows.
func (r *Repository) offerMissingOrNotPending(ctx context.Context, id int) error {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM offers WHERE id = $1 AND deleted_at IS NULL)`, id).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check offer: %w", err)
	}
	if !exists {
		return ErrOfferNotFound
	}
	return ErrOfferNotPending
}

func (r *Repository) DeleteOffer(ctx context.Context, id int) error {
	query := `UPDATE offers SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete offer: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrOfferNotFound
	}
	return nil
}

// Department helper

func (r *Repository) GetDepartmentInfo(ctx context.Context, departmentID int) (*DepartmentInfo, error) {
	query := `SELECT id, name FROM departments WHERE id = $1 AND deleted_at IS NULL`

	info := &DepartmentInfo{}
	err := r.db.QueryRow(ctx, query, departmentID).Scan(&info.ID, &info.Name)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get department: %w", err)
	}
	return info, nil
}
// Candidate Track Log operations (append-only)

func (r *Repository) CreateTrackLog(ctx context.Context, trackLog *CandidateTrackLog) error {
	query := `
		INSERT INTO candidate_track_logs (candidate_id, action, from_stage, to_stage, note, operator_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at
	`

	err := r.db.QueryRow(ctx, query,
		trackLog.CandidateID, trackLog.Action, trackLog.FromStage, trackLog.ToStage,
		trackLog.Note, trackLog.OperatorID, trackLog.CreatedAt,
	).Scan(&trackLog.ID, &trackLog.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to create track log: %w", err)
	}
	return nil
}

func (r *Repository) GetTrackLogs(ctx context.Context, candidateID int, limit int) ([]*CandidateTrackLog, error) {
	query := `
		SELECT id, candidate_id, action, from_stage, to_stage, note, operator_id, created_at
		FROM candidate_track_logs
		WHERE candidate_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`

	rows, err := r.db.Query(ctx, query, candidateID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get track logs: %w", err)
	}
	defer rows.Close()

	logs := make([]*CandidateTrackLog, 0)
	for rows.Next() {
		log := &CandidateTrackLog{}
		err := rows.Scan(
			&log.ID, &log.CandidateID, &log.Action, &log.FromStage, &log.ToStage,
			&log.Note, &log.OperatorID, &log.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan track log: %w", err)
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return logs, nil
}

// Candidate Attachment operations

func (r *Repository) CreateCandidateAttachment(ctx context.Context, att *CandidateAttachment) error {
	query := `
		INSERT INTO candidate_attachments (candidate_id, name, file_type, file_url, file_size, storage_key, uploaded_by, uploaded_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, uploaded_at
	`

	err := r.db.QueryRow(ctx, query,
		att.CandidateID, att.Name, att.FileType, att.FileURL, att.FileSize, att.StorageKey, att.UploadedBy, time.Now(),
	).Scan(&att.ID, &att.UploadedAt)

	if err != nil {
		return fmt.Errorf("failed to create candidate attachment: %w", err)
	}
	return nil
}

// attachFileURL sets the download URL on an already-created attachment. It
// exists separately from CreateCandidateAttachment because the URL embeds the
// attachment's own ID, which is only known after insert.
func (r *Repository) attachFileURL(ctx context.Context, id int, fileURL string) error {
	_, err := r.db.Exec(ctx, `UPDATE candidate_attachments SET file_url = $2 WHERE id = $1 AND deleted_at IS NULL`, id, fileURL)
	if err != nil {
		return fmt.Errorf("failed to set attachment file url: %w", err)
	}
	return nil
}

func (r *Repository) GetCandidateAttachmentByID(ctx context.Context, id int) (*CandidateAttachment, error) {
	query := `
		SELECT id, candidate_id, name, file_type, file_url, file_size, storage_key, uploaded_by, uploaded_at
		FROM candidate_attachments
		WHERE id = $1 AND deleted_at IS NULL
	`

	att := &CandidateAttachment{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&att.ID, &att.CandidateID, &att.Name, &att.FileType, &att.FileURL,
		&att.FileSize, &att.StorageKey, &att.UploadedBy, &att.UploadedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get candidate attachment: %w", err)
	}
	return att, nil
}

func (r *Repository) GetCandidateAttachments(ctx context.Context, candidateID int) ([]*CandidateAttachment, error) {
	query := `
		SELECT id, candidate_id, name, file_type, file_url, file_size, storage_key, uploaded_by, uploaded_at
		FROM candidate_attachments
		WHERE candidate_id = $1 AND deleted_at IS NULL
		ORDER BY uploaded_at DESC
	`

	rows, err := r.db.Query(ctx, query, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate attachments: %w", err)
	}
	defer rows.Close()

	attachments := make([]*CandidateAttachment, 0)
	for rows.Next() {
		att := &CandidateAttachment{}
		err := rows.Scan(
			&att.ID, &att.CandidateID, &att.Name, &att.FileType, &att.FileURL,
			&att.FileSize, &att.StorageKey, &att.UploadedBy, &att.UploadedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan candidate attachment: %w", err)
		}
		attachments = append(attachments, att)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return attachments, nil
}

func (r *Repository) DeleteCandidateAttachment(ctx context.Context, id int) error {
	query := `UPDATE candidate_attachments SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete candidate attachment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrAttachmentNotFound
	}
	return nil
}

// Offer Email Log operations

func (r *Repository) CreateOfferEmailLog(ctx context.Context, log *OfferEmailLog) error {
	query := `
		INSERT INTO offer_email_logs (offer_id, sent_to, subject, body_snapshot, sent_by, sent_at, send_status, error_message)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, sent_at
	`

	err := r.db.QueryRow(ctx, query,
		log.OfferID, log.SentTo, log.Subject, log.BodySnapshot, log.SentBy,
		log.SentAt, log.SendStatus, log.ErrorMessage,
	).Scan(&log.ID, &log.SentAt)

	if err != nil {
		return fmt.Errorf("failed to create offer email log: %w", err)
	}
	return nil
}

func (r *Repository) GetOfferEmailLogs(ctx context.Context, offerID int) ([]*OfferEmailLog, error) {
	query := `
		SELECT id, offer_id, sent_to, subject, body_snapshot, sent_by, sent_at, send_status, error_message
		FROM offer_email_logs
		WHERE offer_id = $1
		ORDER BY sent_at DESC
	`

	rows, err := r.db.Query(ctx, query, offerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get offer email logs: %w", err)
	}
	defer rows.Close()

	logs := make([]*OfferEmailLog, 0)
	for rows.Next() {
		log := &OfferEmailLog{}
		err := rows.Scan(
			&log.ID, &log.OfferID, &log.SentTo, &log.Subject, &log.BodySnapshot,
			&log.SentBy, &log.SentAt, &log.SendStatus, &log.ErrorMessage,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan offer email log: %w", err)
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate rows: %w", err)
	}

	return logs, nil
}

// Onboarding Record operations

func (r *Repository) CreateOnboardingRecord(ctx context.Context, record *OnboardingRecord) error {
	query := `
		INSERT INTO onboarding_records (candidate_id, offer_id, status, confirmed_by, confirmed_at, onboard_date, employee_id, notes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.db.QueryRow(ctx, query,
		record.CandidateID, record.OfferID, record.Status, record.ConfirmedBy,
		record.ConfirmedAt, record.OnboardDate, record.EmployeeID, record.Notes, now,
	).Scan(&record.ID, &record.CreatedAt, &record.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create onboarding record: %w", err)
	}
	return nil
}

func (r *Repository) GetOnboardingRecordByCandidate(ctx context.Context, candidateID int) (*OnboardingRecord, error) {
	query := `
		SELECT id, candidate_id, offer_id, status, confirmed_by, confirmed_at, onboard_date, employee_id, notes, created_at, updated_at
		FROM onboarding_records
		WHERE candidate_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`

	record := &OnboardingRecord{}
	err := r.db.QueryRow(ctx, query, candidateID).Scan(
		&record.ID, &record.CandidateID, &record.OfferID, &record.Status, &record.ConfirmedBy,
		&record.ConfirmedAt, &record.OnboardDate, &record.EmployeeID, &record.Notes,
		&record.CreatedAt, &record.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get onboarding record: %w", err)
	}
	return record, nil
}

func (r *Repository) UpdateOnboardingRecord(ctx context.Context, record *OnboardingRecord) error {
	query := `
		UPDATE onboarding_records
		SET status = $2, confirmed_by = $3, confirmed_at = $4, onboard_date = $5, employee_id = $6, notes = $7, updated_at = $8
		WHERE id = $1
	`

	now := time.Now()
	result, err := r.db.Exec(ctx, query,
		record.ID, record.Status, record.ConfirmedBy, record.ConfirmedAt,
		record.OnboardDate, record.EmployeeID, record.Notes, now,
	)

	if err != nil {
		return fmt.Errorf("failed to update onboarding record: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrOnboardingRecordNotFound
	}

	record.UpdatedAt = now
	return nil
}

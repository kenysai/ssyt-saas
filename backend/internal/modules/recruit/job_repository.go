package recruit

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// jobSelect lists vacancies with their counts. Both counts are stock figures: pipeline candidates only
// (PipelineOnly), live, and within the request's owner scope.
func jobSelect(ctx context.Context, a *sqlArgs) string {
	cand := where("c.job_id = j.id", NotDeleted("c"), PipelineOnly("c"), ownerCond(ctx, "c", a))
	return `
	SELECT j.id, j.title, j.department, j.project_team_id, t.name, j.base_location, j.job_description, j.status,
		j.headcount, j.salary_min, j.salary_max,
		(SELECT count(*) FROM candidates c` + cand + `),
		(SELECT count(*) FROM candidates c` + cand + ` AND c.current_status = ` + a.Add(string(StatusOnboarded)) + `),
		j.created_at, j.updated_at
	FROM job_vacancies j JOIN recruit_project_teams t ON t.id = j.project_team_id`
}

func scanJob(row pgx.Row) (*Job, error) {
	j := &Job{}
	err := row.Scan(&j.ID, &j.Title, &j.Department, &j.ProjectTeamID, &j.ProjectTeamName, &j.BaseLocation,
		&j.JobDescription, &j.Status, &j.Headcount, &j.SalaryMin, &j.SalaryMax, &j.CandidateCount,
		&j.OnboardedCount, &j.CreatedAt, &j.UpdatedAt)
	return j, err
}

// ListJobs lists vacancies, newest first.
func (r *Repository) ListJobs(ctx context.Context, f *JobFilter) ([]Job, error) {
	var a sqlArgs
	sql := jobSelect(ctx, &a)
	var conds []string
	if f.Status != "" {
		conds = append(conds, "j.status = "+a.Add(f.Status))
	}
	if f.ProjectTeamID > 0 {
		conds = append(conds, "j.project_team_id = "+a.Add(f.ProjectTeamID))
	}
	if f.BaseLocation != "" {
		conds = append(conds, "j.base_location = "+a.Add(f.BaseLocation))
	}
	rows, err := r.pool.Query(ctx, sql+where(conds...)+" ORDER BY j.created_at DESC, j.id DESC", a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scan job: %w", err)
		}
		out = append(out, *j)
	}
	return out, rows.Err()
}

// GetJob reads one vacancy.
func (r *Repository) GetJob(ctx context.Context, id int) (*Job, error) {
	var a sqlArgs
	sql := jobSelect(ctx, &a) + " WHERE j.id = " + a.Add(id)
	j, err := scanJob(r.pool.QueryRow(ctx, sql, a.vals...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrJobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get job: %w", err)
	}
	return j, nil
}

// TeamExists reports whether a team exists.
func (r *Repository) TeamExists(ctx context.Context, id int) (bool, error) {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM recruit_project_teams WHERE id = $1`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// InsertJob creates a vacancy (already cleaned by the service) and returns its id.
func (r *Repository) InsertJob(ctx context.Context, req *CreateJobRequest, headcount int) (int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO job_vacancies (title, department, project_team_id, base_location, job_description, status,
			headcount, salary_min, salary_max)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		req.Title, req.Department, req.ProjectTeamID, req.BaseLocation, req.JobDescription, string(req.Status),
		headcount, req.SalaryMin, req.SalaryMax).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert job: %w", err)
	}
	return id, nil
}

// JobSalary reads a vacancy's salary range.
func (r *Repository) JobSalary(ctx context.Context, id int) (min, max *int, err error) {
	err = r.pool.QueryRow(ctx, `SELECT salary_min, salary_max FROM job_vacancies WHERE id = $1`, id).Scan(&min, &max)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrJobNotFound
	}
	return min, max, err
}

// UpdateJobColumns updates the given columns of a vacancy (and updated_at). Column names come from code.
func (r *Repository) UpdateJobColumns(ctx context.Context, id int, sets []colVal) error {
	var a sqlArgs
	parts := ""
	for _, s := range sets {
		parts += s.Col + " = " + a.Add(s.Val) + ", "
	}
	tag, err := r.pool.Exec(ctx, "UPDATE job_vacancies SET "+parts+"updated_at = now() WHERE id = "+a.Add(id), a.vals...)
	if err != nil {
		return fmt.Errorf("update job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrJobNotFound
	}
	return nil
}

// JobInUse reports whether anything refers to the vacancy: any candidate (pipeline, talent pool or recycle
// bin), interview or written exam. It is a fact about the vacancy, so it ignores the owner scope.
func (r *Repository) JobInUse(ctx context.Context, id int) (bool, error) {
	var used bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM candidates WHERE job_id = $1)
		    OR EXISTS (SELECT 1 FROM interviews WHERE job_id = $1)
		    OR EXISTS (SELECT 1 FROM written_exams WHERE job_id = $1)`, id).Scan(&used)
	return used, err
}

// DeleteJob removes a vacancy (vacancies have no deleted_at: they are configuration, closed with the status
// 已结束 instead once they were used). The foreign keys are the last guard.
func (r *Repository) DeleteJob(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM job_vacancies WHERE id = $1`, id)
	if isForeignKeyViolation(err) {
		return ErrJobInUse
	}
	if err != nil {
		return fmt.Errorf("delete job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrJobNotFound
	}
	return nil
}

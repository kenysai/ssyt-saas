package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// teamSelect lists the teams with their counts. The project comes from the join on live projects (p.id), so a
// team whose project was soft-deleted shows no project (project_id and project_name both null): the foreign
// key's SET NULL only fires on a real delete. The candidate count is a stock figure: pipeline candidates
// only (PipelineOnly), live, and within the request's owner scope.
func teamSelect(ctx context.Context, a *sqlArgs) string {
	cand := where("c.job_id = j.id", NotDeleted("c"), PipelineOnly("c"), ownerCond(ctx, "c", a))
	return `
	SELECT t.id, t.name, t.description, t.stability_template, p.id, p.name,
		(SELECT count(*) FROM job_vacancies j WHERE j.project_team_id = t.id),
		(SELECT count(*) FROM job_vacancies j WHERE j.project_team_id = t.id AND j.status = ` + a.Add(string(JobOpen)) + `),
		(SELECT count(*) FROM candidates c JOIN job_vacancies j ON j.id = c.job_id` + cand + ` AND j.project_team_id = t.id),
		t.created_at, t.updated_at
	FROM recruit_project_teams t
	LEFT JOIN projects p ON p.id = t.project_id AND p.deleted_at IS NULL`
}

func scanTeam(row pgx.Row) (*ProjectTeam, error) {
	t := &ProjectTeam{}
	var template []byte
	if err := row.Scan(&t.ID, &t.Name, &t.Description, &template, &t.ProjectID, &t.ProjectName,
		&t.JobCount, &t.OpenJobCount, &t.CandidateCount, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	t.StabilityTemplate = decodeStringList(template)
	return t, nil
}

// ListTeams lists all teams, newest first.
func (r *Repository) ListTeams(ctx context.Context) ([]ProjectTeam, error) {
	var a sqlArgs
	sql := teamSelect(ctx, &a) + " ORDER BY t.created_at DESC, t.id DESC"
	rows, err := r.pool.Query(ctx, sql, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	defer rows.Close()
	out := []ProjectTeam{}
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, fmt.Errorf("scan team: %w", err)
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// GetTeam reads one team.
func (r *Repository) GetTeam(ctx context.Context, id int) (*ProjectTeam, error) {
	var a sqlArgs
	sql := teamSelect(ctx, &a) + " WHERE t.id = " + a.Add(id)
	t, err := scanTeam(r.pool.QueryRow(ctx, sql, a.vals...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTeamNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get team: %w", err)
	}
	return t, nil
}

// TeamProjectID is the project_id stored on a team, even when that project was soft-deleted since (the team
// views show null then).
func (r *Repository) TeamProjectID(ctx context.Context, id int) (*int, error) {
	var pid *int
	err := r.pool.QueryRow(ctx, `SELECT project_id FROM recruit_project_teams WHERE id = $1`, id).Scan(&pid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTeamNotFound
	}
	return pid, err
}

// ProjectExists reports whether a live project of this system exists.
func (r *Repository) ProjectExists(ctx context.Context, id int) (bool, error) {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func templateJSON(list []string) string {
	if list == nil {
		list = []string{}
	}
	raw, _ := json.Marshal(list)
	return string(raw)
}

// InsertTeam creates a team and returns its id; ErrTeamNameTaken on a repeated name.
func (r *Repository) InsertTeam(ctx context.Context, req *CreateTeamRequest) (int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO recruit_project_teams (name, description, stability_template, project_id)
		VALUES ($1, $2, $3::jsonb, $4) RETURNING id`,
		req.Name, req.Description, templateJSON(req.StabilityTemplate), req.ProjectID).Scan(&id)
	if isUniqueViolation(err, constraintTeamName) {
		return 0, ErrTeamNameTaken
	}
	if err != nil {
		return 0, fmt.Errorf("insert team: %w", err)
	}
	return id, nil
}

// UpdateTeamColumns updates the given columns of a team (and updated_at). Column names come from code.
func (r *Repository) UpdateTeamColumns(ctx context.Context, id int, sets []colVal) error {
	var a sqlArgs
	parts := ""
	for _, s := range sets {
		parts += s.Col + " = " + a.Add(s.Val) + ", "
	}
	tag, err := r.pool.Exec(ctx, "UPDATE recruit_project_teams SET "+parts+"updated_at = now() WHERE id = "+a.Add(id), a.vals...)
	if isUniqueViolation(err, constraintTeamName) {
		return ErrTeamNameTaken
	}
	if err != nil {
		return fmt.Errorf("update team: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTeamNotFound
	}
	return nil
}

// TeamHasJobs reports whether any vacancy belongs to the team.
func (r *Repository) TeamHasJobs(ctx context.Context, id int) (bool, error) {
	var has bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM job_vacancies WHERE project_team_id = $1)`, id).Scan(&has)
	return has, err
}

// DeleteTeam removes a team (teams have no deleted_at: they are configuration, not records).
func (r *Repository) DeleteTeam(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM recruit_project_teams WHERE id = $1`, id)
	if isForeignKeyViolation(err) {
		return ErrTeamHasJobs
	}
	if err != nil {
		return fmt.Errorf("delete team: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTeamNotFound
	}
	return nil
}

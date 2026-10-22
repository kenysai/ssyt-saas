package recruit

import (
	"context"
	"fmt"
)

// OnboardingRows reads the candidates in 待入职 that the request may see: not in the recycle bin, in the pipeline
// (the overview is a stock figure: a person moved to the talent pool leaves it), each with the latest accepted
// offer (the one with the highest id) and the vacancy, the project team and who entered the candidate.
func (r *Repository) OnboardingRows(ctx context.Context) ([]onboardingRow, error) {
	var a sqlArgs
	w := where("c.current_status = '待入职'", NotDeleted("c"), PipelineOnly("c"), ownerCond(ctx, "c", &a))
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.name, j.id, j.title, t.id, t.name, o.status, o.onboard_date, o.candidate_decided_at, u.name, c.updated_at
		FROM candidates c
		LEFT JOIN LATERAL (SELECT status, onboard_date, candidate_decided_at FROM offers
			WHERE candidate_id = c.id AND status = '已接受' ORDER BY id DESC LIMIT 1) o ON TRUE
		LEFT JOIN job_vacancies j ON j.id = c.job_id
		LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id
		LEFT JOIN users u ON u.id = c.created_by_user_id`+w+` ORDER BY c.id`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list onboarding: %w", err)
	}
	defer rows.Close()
	var out []onboardingRow
	for rows.Next() {
		var x onboardingRow
		if err := rows.Scan(&x.CandidateID, &x.Name, &x.jobID, &x.JobTitle, &x.teamID, &x.ProjectTeamName, &x.OfferStatus,
			&x.onboardDate, &x.decidedAt, &x.OwnerName, &x.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan onboarding: %w", err)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

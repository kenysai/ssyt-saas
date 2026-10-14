package recruit

import "time"

// ProjectTeam is a recruitment project team: the group vacancies belong to. It can point at one of this
// system's projects (ProjectID), which is optional.
type ProjectTeam struct {
	ID                int       `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	StabilityTemplate []string  `json:"stability_template"`
	ProjectID         *int      `json:"project_id"`
	ProjectName       *string   `json:"project_name"`
	JobCount          int       `json:"job_count"`
	OpenJobCount      int       `json:"open_job_count"`
	CandidateCount    int       `json:"candidate_count"` // pipeline candidates within the request's owner scope
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// CreateTeamRequest is the body of POST /api/project-teams.
type CreateTeamRequest struct {
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	StabilityTemplate []string `json:"stability_template"`
	ProjectID         *int     `json:"project_id"`
}

// UpdateTeamRequest is the body of PUT /api/project-teams/:id: only the fields that are sent change.
type UpdateTeamRequest struct {
	Name              Opt[string]   `json:"name"`
	Description       Opt[string]   `json:"description"`
	StabilityTemplate Opt[[]string] `json:"stability_template"`
	ProjectID         Opt[int]      `json:"project_id"`
}

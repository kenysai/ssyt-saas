package recruit

import "time"

// Job is a vacancy.
type Job struct {
	ID              int       `json:"id"`
	Title           string    `json:"title"`
	Department      string    `json:"department"`
	ProjectTeamID   int       `json:"project_team_id"`
	ProjectTeamName string    `json:"project_team_name"`
	BaseLocation    string    `json:"base_location"`
	JobDescription  string    `json:"job_description"`
	Status          JobStatus `json:"status"`
	Headcount       int       `json:"headcount"`
	SalaryMin       *int      `json:"salary_min"` // K per month
	SalaryMax       *int      `json:"salary_max"`
	CandidateCount  int       `json:"candidate_count"` // pipeline candidates within the request's owner scope
	OnboardedCount  int       `json:"onboarded_count"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// JobFilter is the query of GET /api/jobs.
type JobFilter struct {
	Status        string
	ProjectTeamID int
	BaseLocation  string
}

// CreateJobRequest is the body of POST /api/jobs.
type CreateJobRequest struct {
	Title          string    `json:"title"`
	Department     string    `json:"department"`
	ProjectTeamID  int       `json:"project_team_id"`
	BaseLocation   string    `json:"base_location"`
	JobDescription string    `json:"job_description"`
	Status         JobStatus `json:"status"`
	Headcount      *int      `json:"headcount"`
	SalaryMin      *int      `json:"salary_min"`
	SalaryMax      *int      `json:"salary_max"`
}

// UpdateJobRequest is the body of PUT /api/jobs/:id: only the fields that are sent change.
type UpdateJobRequest struct {
	Title          Opt[string]    `json:"title"`
	Department     Opt[string]    `json:"department"`
	ProjectTeamID  Opt[int]       `json:"project_team_id"`
	BaseLocation   Opt[string]    `json:"base_location"`
	JobDescription Opt[string]    `json:"job_description"`
	Status         Opt[JobStatus] `json:"status"`
	Headcount      Opt[int]       `json:"headcount"`
	SalaryMin      Opt[int]       `json:"salary_min"`
	SalaryMax      Opt[int]       `json:"salary_max"`
}

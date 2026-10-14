package recruit

import (
	"context"
	"strings"
	"unicode/utf8"
)

const (
	maxTeamNameLen     = 64
	maxTeamDescLen     = 2000
	maxTemplateItems   = 50
	maxTemplateItemLen = 500
)

// cleanTemplate trims the stability questions and drops the empty ones.
func cleanTemplate(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, q := range in {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		if utf8.RuneCountInString(q) > maxTemplateItemLen {
			return nil, tooLong("stability_template", maxTemplateItemLen, "稳定性问题不能超过 500 个字符")
		}
		out = append(out, q)
	}
	if len(out) > maxTemplateItems {
		return nil, invalid("stability_template", "稳定性问题不能超过 50 条")
	}
	return out, nil
}

func (s *Service) checkTeamProject(ctx context.Context, projectID *int) error {
	if projectID == nil {
		return nil
	}
	ok, err := s.repo.ProjectExists(ctx, *projectID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrProjectNotFound
	}
	return nil
}

// ListTeams lists the project teams with their counts.
func (s *Service) ListTeams(ctx context.Context) ([]ProjectTeam, error) { return s.repo.ListTeams(ctx) }

// CreateTeam creates a project team.
func (s *Service) CreateTeam(ctx context.Context, req *CreateTeamRequest) (*ProjectTeam, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, ErrTeamNameRequired
	}
	if utf8.RuneCountInString(req.Name) > maxTeamNameLen {
		return nil, ErrTeamNameTooLong
	}
	req.Description = strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(req.Description) > maxTeamDescLen {
		return nil, tooLong("description", maxTeamDescLen, "项目组说明不能超过 2000 个字符")
	}
	tpl, err := cleanTemplate(req.StabilityTemplate)
	if err != nil {
		return nil, err
	}
	req.StabilityTemplate = tpl
	if err := s.checkTeamProject(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	id, err := s.repo.InsertTeam(ctx, req)
	if err != nil {
		return nil, err
	}
	return s.repo.GetTeam(ctx, id)
}

// UpdateTeam changes the fields that were sent.
func (s *Service) UpdateTeam(ctx context.Context, id int, req *UpdateTeamRequest) (*ProjectTeam, error) {
	if _, err := s.repo.GetTeam(ctx, id); err != nil {
		return nil, err
	}
	var sets []colVal
	if req.Name.Set {
		name := strings.TrimSpace(req.Name.Or(""))
		if name == "" {
			return nil, ErrTeamNameRequired
		}
		if utf8.RuneCountInString(name) > maxTeamNameLen {
			return nil, ErrTeamNameTooLong
		}
		sets = append(sets, colVal{"name", name})
	}
	if v, ok, err := text(req.Description, "description", maxTeamDescLen); err != nil {
		return nil, err
	} else if ok {
		sets = append(sets, colVal{"description", v})
	}
	if req.StabilityTemplate.Set {
		tpl, err := cleanTemplate(req.StabilityTemplate.Or(nil))
		if err != nil {
			return nil, err
		}
		sets = append(sets, colVal{"stability_template", templateJSON(tpl)})
	}
	if req.ProjectID.Set {
		// The stored link, not the one shown: a soft-deleted project reads as none, but a client that echoes the
		// project_id it holds must not be refused for a project it did not change.
		stored, err := s.repo.TeamProjectID(ctx, id)
		if err != nil {
			return nil, err
		}
		if !sameInt(stored, req.ProjectID.Value) {
			if err := s.checkTeamProject(ctx, req.ProjectID.Value); err != nil {
				return nil, err
			}
			sets = append(sets, colVal{"project_id", req.ProjectID.Value})
		}
	}
	if err := s.repo.UpdateTeamColumns(ctx, id, sets); err != nil {
		return nil, err
	}
	return s.repo.GetTeam(ctx, id)
}

// DeleteTeam deletes a team that has no vacancies.
func (s *Service) DeleteTeam(ctx context.Context, id int) error {
	if _, err := s.repo.GetTeam(ctx, id); err != nil {
		return err
	}
	has, err := s.repo.TeamHasJobs(ctx, id)
	if err != nil {
		return err
	}
	if has {
		return ErrTeamHasJobs
	}
	return s.repo.DeleteTeam(ctx, id)
}

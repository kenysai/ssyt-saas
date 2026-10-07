package tech_stack_config

import (
	"context"
	"errors"
)

var ErrNameExists = errors.New("tech stack name already exists")
var ErrNotFound = errors.New("tech stack config not found")

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, req *CreateRequest) (*TechStackConfig, error) {
	cfg := &TechStackConfig{
		Name:      req.Name,
		SortOrder: req.SortOrder,
		IsActive:  true,
	}
	if err := s.repo.Create(ctx, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (s *Service) List(ctx context.Context, activeOnly bool) (*ListResponse, error) {
	items, total, err := s.repo.List(ctx, activeOnly)
	if err != nil {
		return nil, err
	}
	return &ListResponse{Items: items, Total: total}, nil
}

func (s *Service) Update(ctx context.Context, id int, req *UpdateRequest) (*TechStackConfig, error) {
	cfg, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, ErrNotFound
	}
	if req.Name != "" {
		cfg.Name = req.Name
	}
	cfg.SortOrder = req.SortOrder
	cfg.IsActive = req.IsActive
	if err := s.repo.Update(ctx, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (s *Service) Delete(ctx context.Context, id int) error {
	return s.repo.Delete(ctx, id)
}

func (s *Service) Reorder(ctx context.Context, items []ReorderItem) error {
	return s.repo.BatchUpdateSortOrder(ctx, items)
}

// Import bulk-imports tech stack configs. If overwrite=false and a name
// already exists, that row is skipped. If overwrite=true, existing records are updated.
func (s *Service) Import(ctx context.Context, req *ImportRequest) (*ImportResult, error) {
	result := &ImportResult{Total: len(req.Rows)}

	for _, row := range req.Rows {
		r := ImportResultRow{Name: row.Name}
		if row.Name == "" {
			r.Action = "error"
			r.Error = "name is required"
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		existing, err := s.repo.GetByName(ctx, row.Name)
		if err != nil {
			r.Action = "error"
			r.Error = err.Error()
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if existing != nil && req.Overwrite {
			existing.SortOrder = row.SortOrder
			if err := s.repo.Update(ctx, existing); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else if existing != nil {
			r.Action = "skipped"
			result.Skipped++
		} else {
			cfg := &TechStackConfig{
				Name:      row.Name,
				SortOrder: row.SortOrder,
				IsActive:  true,
			}
			if err := s.repo.Create(ctx, cfg); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "created"
				result.Created++
			}
		}
		result.Rows = append(result.Rows, r)
	}

	return result, nil
}

package position_config

import (
	"context"
	"errors"
)

// ErrPositionNameExists is returned when a position name is already taken (mapped to 409).
var ErrPositionNameExists = errors.New("position name already exists")

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Create creates a new position config
func (s *Service) Create(ctx context.Context, req *CreatePositionConfigRequest) (*PositionConfig, error) {
	// Check if name already exists
	existing, err := s.repo.GetByName(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrPositionNameExists
	}

	// Set default values
	category := req.Category
	if category == "" {
		category = CategoryGeneral
	}

	isActive := true

	config := &PositionConfig{
		Name:      req.Name,
		Category:  category,
		SortOrder: req.SortOrder,
		IsActive:  isActive,
	}

	err = s.repo.Create(ctx, config)
	if err != nil {
		return nil, err
	}

	return config, nil
}

// GetByID gets a position config by ID
func (s *Service) GetByID(ctx context.Context, id int) (*PositionConfig, error) {
	return s.repo.GetByID(ctx, id)
}

// List lists position configs with filter
func (s *Service) List(ctx context.Context, filter PositionConfigFilter) (*PositionConfigListResponse, error) {
	items, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &PositionConfigListResponse{
		Items: items,
		Total: total,
	}, nil
}

// Update updates a position config
func (s *Service) Update(ctx context.Context, id int, req *UpdatePositionConfigRequest) (*PositionConfig, error) {
	// Get existing config
	config, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, errors.New("position config not found")
	}

	// Check if new name already exists (if name is being changed)
	if req.Name != "" && req.Name != config.Name {
		existing, err := s.repo.GetByName(ctx, req.Name)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, ErrPositionNameExists
		}
		config.Name = req.Name
	}

	// Update fields
	if req.Category != "" {
		config.Category = req.Category
	}
	config.SortOrder = req.SortOrder
	config.IsActive = req.IsActive

	err = s.repo.Update(ctx, config)
	if err != nil {
		return nil, err
	}

	return config, nil
}

// Delete deletes a position config
func (s *Service) Delete(ctx context.Context, id int) error {
	// Get existing config
	config, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if config == nil {
		return errors.New("position config not found")
	}

	// Check if any employees are using this position
	count, err := s.repo.CountEmployeesByPosition(ctx, config.Name)
	if err != nil {
		return err
	}
	if count > 0 {
		return errors.New("cannot delete position: employees are using this position")
	}

	return s.repo.Delete(ctx, id)
}

// GetActivePositions gets all active position configs
func (s *Service) GetActivePositions(ctx context.Context) ([]*PositionConfig, error) {
	return s.repo.GetActivePositions(ctx)
}

// Reorder updates sort_order for multiple positions
func (s *Service) Reorder(ctx context.Context, items []ReorderPositionItem) error {
	if len(items) == 0 {
		return nil
	}

	// Validate all positions exist
	for _, item := range items {
		config, err := s.repo.GetByID(ctx, item.ID)
		if err != nil {
			return err
		}
		if config == nil {
			return errors.New("position config not found")
		}
	}

	return s.repo.BatchUpdateSortOrder(ctx, items)
}

// Import bulk-imports position configs. If overwrite=false and a name already
// exists, that row is skipped. If overwrite=true, existing records are updated.
func (s *Service) Import(ctx context.Context, req *ImportPositionRequest) (*ImportPositionResult, error) {
	result := &ImportPositionResult{Total: len(req.Rows)}

	for _, row := range req.Rows {
		r := ImportPositionResultRow{Name: row.Name}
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

		category := row.Category
		if category == "" {
			category = CategoryGeneral
		}

		if existing != nil && req.Overwrite {
			existing.Category = category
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
			config := &PositionConfig{
				Name:      row.Name,
				Category:  category,
				SortOrder: row.SortOrder,
				IsActive:  true,
			}
			if err := s.repo.Create(ctx, config); err != nil {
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
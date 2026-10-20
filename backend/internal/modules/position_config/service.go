package position_config

import (
	"context"
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

var (
	ErrPositionNameExists = apperrors.Def(http.StatusConflict, "POSITION_NAME_TAKEN", "职位名称已存在")
	ErrNotFound           = apperrors.Def(http.StatusNotFound, "POSITION_NOT_FOUND", "职位不存在")
	ErrInUse              = apperrors.Def(http.StatusConflict, "POSITION_IN_USE", "还有员工在使用该职位，不能删除")
	ErrNameRequired       = apperrors.Def(http.StatusBadRequest, "POSITION_NAME_REQUIRED", "职位名称不能为空")
	ErrInvalidCategory    = apperrors.Def(http.StatusBadRequest, "POSITION_CATEGORY_INVALID", "职位分类只能是技术、管理、运营或通用")
)

// normalizeCategory is the stored category: "" is CategoryGeneral, a Chinese label (CategoryLabels, what a CSV may
// hold) is its category, an unknown value is POSITION_CATEGORY_INVALID.
func normalizeCategory(c string) (string, error) {
	if c == "" {
		return CategoryGeneral, nil
	}
	if _, ok := CategoryLabels[c]; ok {
		return c, nil
	}
	for category, label := range CategoryLabels {
		if c == label {
			return category, nil
		}
	}
	return "", ErrInvalidCategory
}

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Create creates a new position config
func (s *Service) Create(ctx context.Context, req *CreatePositionConfigRequest) (*PositionConfig, error) {
	category, err := normalizeCategory(req.Category)
	if err != nil {
		return nil, err
	}
	// Check if name already exists
	existing, err := s.repo.GetByName(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrPositionNameExists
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
	config, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, ErrNotFound
	}
	return config, nil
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
		return nil, ErrNotFound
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
		category, err := normalizeCategory(req.Category)
		if err != nil {
			return nil, err
		}
		config.Category = category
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
		return ErrNotFound
	}

	// Check if any employees are using this position
	count, err := s.repo.CountEmployeesByPosition(ctx, config.Name)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrInUse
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
			return ErrNotFound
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
			r.fail(ErrNameRequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		// the limits of the columns (CreatePositionConfigRequest checks the same through its binding tags)
		if err := apperrors.FirstErr(apperrors.CheckLen("name", row.Name, 100), apperrors.CheckLen("category", row.Category, 50)); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		existing, err := s.repo.GetByName(ctx, row.Name)
		if err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		category, err := normalizeCategory(row.Category)
		if err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if existing != nil && req.Overwrite {
			existing.Category = category
			existing.SortOrder = row.SortOrder
			if err := s.repo.Update(ctx, existing); err != nil {
				r.fail(err)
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
				r.fail(err)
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
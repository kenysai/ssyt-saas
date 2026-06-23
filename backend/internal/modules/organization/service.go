package organization

import (
	"context"
	"errors"
)

var (
	ErrDepartmentNotFound      = errors.New("department not found")
	ErrDepartmentNameRequired  = errors.New("department name is required")
	ErrDepartmentHasChildren   = errors.New("department has children, cannot delete")
	ErrDepartmentCycle         = errors.New("would create a cycle in department hierarchy")
)

// Service handles department business logic
type Service struct {
	repo *Repository
}

// NewService creates a new department service
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Create creates a new department
func (s *Service) Create(ctx context.Context, req *CreateDepartmentRequest) (*Department, error) {
	if req.Name == "" {
		return nil, ErrDepartmentNameRequired
	}

	// Validate parent exists if specified
	if req.ParentID != nil {
		parent, err := s.repo.GetByID(ctx, *req.ParentID)
		if err != nil {
			return nil, err
		}
		if parent == nil {
			return nil, ErrDepartmentNotFound
		}
	}

	dept := &Department{
		Name:             req.Name,
		ParentID:         req.ParentID,
		LeaderID:         req.LeaderID,
		OrderIndex:       req.OrderIndex,
		DepartmentLeader: req.DepartmentLeader,
		HideDept:         req.HideDept,
	}

	if req.WeComID != 0 {
		dept.WeComID = &req.WeComID
	}
	if req.WeComParentID != 0 {
		dept.WeComParentID = &req.WeComParentID
	}

	if err := s.repo.Create(ctx, dept); err != nil {
		return nil, err
	}

	return dept, nil
}

// GetByID gets a department by ID
func (s *Service) GetByID(ctx context.Context, id int) (*Department, error) {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dept == nil {
		return nil, ErrDepartmentNotFound
	}

	// Load leader info
	if dept.LeaderID != nil {
		leader, _ := s.repo.GetDepartmentLeader(ctx, *dept.LeaderID)
		dept.Leader = leader
	}

	return dept, nil
}

// GetTree gets the department tree
func (s *Service) GetTree(ctx context.Context) ([]*Department, error) {
	return s.repo.GetTree(ctx)
}

// List lists departments with filtering
func (s *Service) List(ctx context.Context, filter *DepartmentFilter) (*DepartmentListResponse, error) {
	if filter == nil {
		filter = &DepartmentFilter{}
	}

	items, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	// Load leader info for each department
	for _, dept := range items {
		if dept.LeaderID != nil {
			leader, _ := s.repo.GetDepartmentLeader(ctx, *dept.LeaderID)
			dept.Leader = leader
		}
	}

	return &DepartmentListResponse{
		Items:    items,
		Total:    total,
		Page:     filter.Page,
		PageSize: filter.PageSize,
	}, nil
}

// Update updates a department
func (s *Service) Update(ctx context.Context, id int, req *UpdateDepartmentRequest) (*Department, error) {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dept == nil {
		return nil, ErrDepartmentNotFound
	}

	// Validate name
	if req.Name != "" {
		dept.Name = req.Name
	}

	// Validate parent change
	if req.ParentID != nil {
		if *req.ParentID != 0 {
			// Check for cycle
			hasCycle, err := s.repo.HasCycle(ctx, id, *req.ParentID)
			if err != nil {
				return nil, err
			}
			if hasCycle {
				return nil, ErrDepartmentCycle
			}

			// Check parent exists
			parent, err := s.repo.GetByID(ctx, *req.ParentID)
			if err != nil {
				return nil, err
			}
			if parent == nil {
				return nil, ErrDepartmentNotFound
			}
			dept.ParentID = req.ParentID
		} else {
			dept.ParentID = nil // Move to root
		}
	}

	if req.LeaderID != nil {
		dept.LeaderID = req.LeaderID
	}

	dept.OrderIndex = req.OrderIndex
	dept.DepartmentLeader = req.DepartmentLeader
	dept.HideDept = req.HideDept

	if err := s.repo.Update(ctx, dept); err != nil {
		return nil, err
	}

	// Load leader info
	if dept.LeaderID != nil {
		leader, _ := s.repo.GetDepartmentLeader(ctx, *dept.LeaderID)
		dept.Leader = leader
	}

	return dept, nil
}

// Delete deletes a department (soft delete)
func (s *Service) Delete(ctx context.Context, id int) error {
	// Check if department has children
	children, err := s.repo.GetChildren(ctx, id)
	if err != nil {
		return err
	}
	if len(children) > 0 {
		return ErrDepartmentHasChildren
	}

	return s.repo.Delete(ctx, id)
}

// GetByWeComID gets a department by WeCom ID
func (s *Service) GetByWeComID(ctx context.Context, wecomID int) (*Department, error) {
	return s.repo.GetByWeComID(ctx, wecomID)
}

// UpsertByWeComID creates or updates a department by WeCom ID (for sync)
func (s *Service) UpsertByWeComID(ctx context.Context, wecomID int, name string, parentWeComID *int, orderIndex int, departmentLeader []string, hideDept bool) (*Department, error) {
	existing, err := s.repo.GetByWeComID(ctx, wecomID)
	if err != nil {
		return nil, err
	}

	var parentID *int
	if parentWeComID != nil {
		parent, err := s.repo.GetByWeComID(ctx, *parentWeComID)
		if err != nil {
			return nil, err
		}
		if parent != nil {
			parentID = &parent.ID
		}
	}

	deptLeader := ""
	if len(departmentLeader) > 0 {
		deptLeader = departmentLeader[0]
		for i := 1; i < len(departmentLeader); i++ {
			deptLeader += "," + departmentLeader[i]
		}
	}
	var deptLeaderPtr *string
	if deptLeader != "" {
		deptLeaderPtr = &deptLeader
	}

	if existing != nil {
		// Update existing
		existing.Name = name
		existing.ParentID = parentID
		existing.OrderIndex = orderIndex
		existing.DepartmentLeader = deptLeaderPtr
		existing.HideDept = hideDept
		if err := s.repo.Update(ctx, existing); err != nil {
			return nil, err
		}
		return existing, nil
	}

	// Create new
	dept := &Department{
		Name:             name,
		ParentID:         parentID,
		WeComID:          &wecomID,
		OrderIndex:       orderIndex,
		DepartmentLeader: deptLeaderPtr,
		HideDept:         hideDept,
	}
	if err := s.repo.Create(ctx, dept); err != nil {
		return nil, err
	}

	return dept, nil
}

// Reorder updates sort_order for multiple departments
func (s *Service) Reorder(ctx context.Context, items []ReorderItem) error {
	if len(items) == 0 {
		return nil
	}

	// Validate all departments exist
	for _, item := range items {
		dept, err := s.repo.GetByID(ctx, item.ID)
		if err != nil {
			return err
		}
		if dept == nil {
			return ErrDepartmentNotFound
		}
	}

	return s.repo.BatchUpdateSortOrder(ctx, items)
}
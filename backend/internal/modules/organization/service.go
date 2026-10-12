package organization

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"go.uber.org/zap"
)

var (
	ErrDepartmentNotFound      = errors.New("department not found")
	ErrDepartmentNameRequired  = errors.New("department name is required")
	ErrDepartmentHasChildren   = errors.New("department has children, cannot delete")
	ErrDepartmentCycle         = errors.New("would create a cycle in department hierarchy")
	ErrBadMergeTarget          = errors.New("a department cannot be merged into itself")
)

// DepartmentInUseError: people are in the department or a WeCom department stands for it, and no department to hand
// them over to was given. Deleting it anyway would leave them pointing at a department that no longer exists.
type DepartmentInUseError struct{ Usage DepartmentUsage }

func (e *DepartmentInUseError) Error() string {
	return fmt.Sprintf("department is still in use: %d member(s), %d WeCom mapping(s)", e.Usage.Members, e.Usage.Mappings)
}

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
		leader, err := s.repo.GetDepartmentLeader(ctx, *dept.LeaderID)
		if err != nil {
			return nil, err
		}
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
			leader, err := s.repo.GetDepartmentLeader(ctx, *dept.LeaderID)
			if err != nil {
				return nil, err
			}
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

	// What the request does not send stays as it was: the edit form sends a name, a leader and the hidden flag, and
	// must not reset the order or the free-text leader.
	if req.OrderIndex != nil {
		dept.OrderIndex = *req.OrderIndex
	}
	if req.DepartmentLeader != nil {
		dept.DepartmentLeader = req.DepartmentLeader
	}
	if req.HideDept != nil {
		dept.HideDept = *req.HideDept
	}

	if err := s.repo.Update(ctx, dept); err != nil {
		return nil, err
	}

	// Load leader info. The update has already succeeded, so a failure here
	// is logged rather than turned into an error response.
	if dept.LeaderID != nil {
		leader, err := s.repo.GetDepartmentLeader(ctx, *dept.LeaderID)
		if err != nil {
			zap.L().Warn("failed to load department leader", zap.Int("department_id", dept.ID), zap.Error(err))
		}
		dept.Leader = leader
	}

	return dept, nil
}

// Move puts a department under another parent (or at the top level) at a position among its new siblings, in one
// step: the parent and the order of the new siblings change together. The department's people are tied to the
// department itself, so they and everything below it go with it.
func (s *Service) Move(ctx context.Context, id int, req *MoveDepartmentRequest) (*Department, error) {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dept == nil {
		return nil, ErrDepartmentNotFound
	}
	var parent *int
	if req.ParentID != nil && *req.ParentID != 0 {
		p, err := s.repo.GetByID(ctx, *req.ParentID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, ErrDepartmentNotFound
		}
		cycle, err := s.repo.HasCycle(ctx, id, *req.ParentID)
		if err != nil {
			return nil, err
		}
		if cycle {
			return nil, ErrDepartmentCycle
		}
		parent = req.ParentID
	}
	if err := s.repo.MoveDepartment(ctx, id, parent, req.Index); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, id)
}

// Usage says what still points at a department.
func (s *Service) Usage(ctx context.Context, id int) (*DepartmentUsage, error) {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dept == nil {
		return nil, ErrDepartmentNotFound
	}
	return s.repo.Usage(ctx, id)
}

// Delete deletes a department (soft delete). While people are in it or a WeCom department stands for it, a department
// to hand them over to (moveTo) is required: they move there and the department goes, in one step.
func (s *Service) Delete(ctx context.Context, id int, moveTo *int) error {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if dept == nil {
		return ErrDepartmentNotFound
	}
	// Check if department has children
	children, err := s.repo.GetChildren(ctx, id)
	if err != nil {
		return err
	}
	if len(children) > 0 {
		return ErrDepartmentHasChildren
	}

	if moveTo != nil {
		if *moveTo == id {
			return ErrBadMergeTarget
		}
		target, err := s.repo.GetByID(ctx, *moveTo)
		if err != nil {
			return err
		}
		if target == nil {
			return ErrDepartmentNotFound
		}
		return s.repo.DeleteMovingTo(ctx, id, *moveTo)
	}

	usage, err := s.repo.Usage(ctx, id)
	if err != nil {
		return err
	}
	if usage.Members > 0 || usage.Mappings > 0 {
		return &DepartmentInUseError{Usage: *usage}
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

// Import bulk-imports departments. Rows are processed in order of parent-path
// depth (shallowest first) so that parents are created before their children,
// regardless of the order they appear in the input file.
func (s *Service) Import(ctx context.Context, req *ImportDepartmentRequest, overwrite bool) (*ImportDepartmentResult, error) {
	result := &ImportDepartmentResult{Total: len(req.Rows)}

	// Sort by depth of parent path so ancestors are resolved before descendants
	rows := make([]ImportDepartmentRow, len(req.Rows))
	copy(rows, req.Rows)
	sort.SliceStable(rows, func(i, j int) bool {
		return depth(rows[i].ParentPath) < depth(rows[j].ParentPath)
	})

	// Cache of resolved path -> department ID, seeded lazily via lookups/creates
	resolved := make(map[string]int)

	for _, row := range rows {
		fullPath := row.ParentPath
		if fullPath != "" {
			fullPath = fullPath + "/" + row.Name
		} else {
			fullPath = row.Name
		}
		r := ImportDepartmentResultRow{Name: row.Name, Path: fullPath}

		if row.Name == "" {
			r.Action = "error"
			r.Error = "name is required"
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		parentID, err := s.resolveParentPath(ctx, row.ParentPath, resolved)
		if err != nil {
			r.Action = "error"
			r.Error = err.Error()
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		existing, err := s.repo.GetByNameAndParentID(ctx, row.Name, parentID)
		if err != nil {
			r.Action = "error"
			r.Error = err.Error()
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if existing != nil && overwrite {
			existing.OrderIndex = row.OrderIndex
			existing.HideDept = row.HideDept
			if err := s.repo.Update(ctx, existing); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
				resolved[fullPath] = existing.ID
			}
		} else if existing != nil {
			r.Action = "skipped"
			result.Skipped++
			resolved[fullPath] = existing.ID
		} else {
			dept := &Department{
				Name:       row.Name,
				ParentID:   parentID,
				OrderIndex: row.OrderIndex,
				HideDept:   row.HideDept,
			}
			if err := s.repo.Create(ctx, dept); err != nil {
				r.Action = "error"
				r.Error = err.Error()
				result.Errors++
			} else {
				r.Action = "created"
				result.Created++
				resolved[fullPath] = dept.ID
			}
		}
		result.Rows = append(result.Rows, r)
	}

	return result, nil
}

// resolveParentPath resolves a "/"-separated department name path to a parent ID,
// using the resolved cache first and falling back to a DB lookup by name+parent.
func (s *Service) resolveParentPath(ctx context.Context, path string, resolved map[string]int) (*int, error) {
	if path == "" {
		return nil, nil
	}
	if id, ok := resolved[path]; ok {
		return &id, nil
	}

	segments := strings.Split(path, "/")
	var parentID *int
	var walked string
	for _, seg := range segments {
		if walked != "" {
			walked += "/" + seg
		} else {
			walked = seg
		}
		if id, ok := resolved[walked]; ok {
			parentID = &id
			continue
		}
		dept, err := s.repo.GetByNameAndParentID(ctx, seg, parentID)
		if err != nil {
			return nil, err
		}
		if dept == nil {
			return nil, fmt.Errorf("parent department not found: %s", walked)
		}
		resolved[walked] = dept.ID
		parentID = &dept.ID
	}
	return parentID, nil
}

// depth returns the number of "/"-separated segments in a path (0 for empty)
func depth(path string) int {
	if path == "" {
		return 0
	}
	return len(strings.Split(path, "/"))
}
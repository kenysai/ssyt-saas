package organization

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"go.uber.org/zap"
)

var (
	ErrDepartmentNotFound     = apperrors.DepartmentNotFound
	ErrDepartmentNameRequired = apperrors.Def(http.StatusBadRequest, "DEPARTMENT_NAME_REQUIRED", "部门名称不能为空")
	ErrDepartmentHasChildren  = apperrors.Def(http.StatusBadRequest, "DEPARTMENT_HAS_CHILDREN", "部门下还有子部门，不能删除")
	ErrDepartmentCycle        = apperrors.Def(http.StatusBadRequest, "DEPARTMENT_CYCLE", "不能把部门移到它自己或它的下级部门下")
	ErrBadMergeTarget         = apperrors.Def(http.StatusBadRequest, "DEPARTMENT_MERGE_INTO_SELF", "部门不能合并到自己")
	ErrParentNotFound         = apperrors.Def(http.StatusNotFound, "DEPARTMENT_PARENT_NOT_FOUND", "上级部门不存在")
	ErrMoveTargetNotFound     = apperrors.Def(http.StatusNotFound, "DEPARTMENT_MOVE_TARGET_NOT_FOUND", "要转移到的部门不存在")
	ErrDepartmentChanged      = apperrors.Def(http.StatusConflict, "DEPARTMENT_CHANGED", "部门在移动过程中被修改，请刷新后重试")
	ErrImportParentNotFound   = apperrors.Def(http.StatusBadRequest, "DEPARTMENT_IMPORT_PARENT_NOT_FOUND", "找不到上级部门“{{path}}”")
	// ErrDepartmentInUse: people are in the department or a WeCom department stands for it, and no department to hand
	// them over to was given. Deleting it anyway would leave them pointing at a department that no longer exists.
	// Its details say what is in the way (see departmentInUse).
	ErrDepartmentInUse = apperrors.Def(http.StatusConflict, "DEPARTMENT_IN_USE", "部门下还有人员或企业微信映射，请选择转移到的部门")
	// ErrDepartmentHasProjects: projects are attributed to this department as their BU. There is nowhere to hand
	// them over to, so the projects are moved to another BU first.
	ErrDepartmentHasProjects = apperrors.Def(http.StatusConflict, "DEPARTMENT_HAS_PROJECTS", "仍有 {{count}} 个项目属于这个BU，请先修改这些项目的所属BU")
)

// What a department is for. A BU sells and carries projects, a delivery department does the work, a function
// department (HR, finance) serves the company. Until the pages let someone set it, the kind follows the rule that was
// implicit until now: a top-level department is a BU, everything below it delivers.
const (
	KindBU       = "bu"
	KindDelivery = "delivery"
	KindFunction = "function"
)

// KindFor is the kind a department has at its place in the tree: a top-level department is a BU, everything below it
// delivers.
func KindFor(parentID *int) string {
	if parentID == nil {
		return KindBU
	}
	return KindDelivery
}

// kindFrom is the kind the request asks for, or the one its place in the tree gives it. An empty kind means "decide
// by the tree".
func kindFrom(wanted string, parentID *int) (string, error) {
	switch wanted {
	case "":
		return KindFor(parentID), nil
	case KindBU, KindDelivery, KindFunction:
		return wanted, nil
	}
	return "", apperrors.Invalid("kind")
}

// refuseNestedBU refuses a change that takes a BU under another department while projects still name it: they are
// attributed to a BU by id and it would stop being one under them. Whoever writes the change asks the same question.
func (s *Service) refuseNestedBU(ctx context.Context, id int, kindBefore string, parentAfter *int) error {
	if parentAfter == nil || kindBefore != KindBU {
		return nil
	}
	usage, err := s.repo.Usage(ctx, id)
	if err != nil {
		return err
	}
	if usage.Projects > 0 {
		return ErrDepartmentHasProjects.With("count", strconv.Itoa(usage.Projects))
	}
	return nil
}

// departmentInUse is ErrDepartmentInUse with the counts the screen shows (as strings, as the frontend reads them).
func departmentInUse(u DepartmentUsage) error {
	return ErrDepartmentInUse.With(
		"reason", "department_in_use",
		"member_count", strconv.Itoa(u.Members),
		"mapping_count", strconv.Itoa(u.Mappings),
	)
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
			return nil, ErrParentNotFound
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

	kind, err := kindFrom(req.Kind, req.ParentID)
	if err != nil {
		return nil, err
	}
	dept.Kind = kind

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

// Update changes a department. It also returns the department as it was before the change: the audit trail says what
// changed, and the old name is gone from the row once the new one is written.
func (s *Service) Update(ctx context.Context, id int, req *UpdateDepartmentRequest) (after, before *Department, err error) {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if dept == nil {
		return nil, nil, ErrDepartmentNotFound
	}
	previous := *dept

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
				return nil, nil, err
			}
			if hasCycle {
				return nil, nil, ErrDepartmentCycle
			}

			// Check parent exists
			parent, err := s.repo.GetByID(ctx, *req.ParentID)
			if err != nil {
				return nil, nil, err
			}
			if parent == nil {
				return nil, nil, ErrParentNotFound
			}
			dept.ParentID = req.ParentID
		} else {
			dept.ParentID = nil // Move to root
		}
	}

	if req.LeaderID != nil {
		if *req.LeaderID > 0 {
			dept.LeaderID = req.LeaderID
		} else {
			dept.LeaderID = nil
		}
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

	if err := s.refuseNestedBU(ctx, id, previous.Kind, dept.ParentID); err != nil {
		return nil, nil, err
	}

	// The kind follows the level a department is put at unless the request says which one it is.
	if req.Kind != nil {
		kind, err := kindFrom(*req.Kind, dept.ParentID)
		if err != nil {
			return nil, nil, err
		}
		dept.Kind = kind
	} else if req.ParentID != nil {
		dept.Kind = KindFor(dept.ParentID)
	}

	if err := s.repo.Update(ctx, dept); err != nil {
		return nil, nil, err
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

	return dept, &previous, nil
}

// Move puts a department under another parent (or at the top level) at a position among its new siblings, in one
// step: the parent and the order of the new siblings change together. The department's people are tied to the
// department itself, so they and everything below it go with it.
func (s *Service) Move(ctx context.Context, id int, req *MoveDepartmentRequest) (after, before *Department, err error) {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if dept == nil {
		return nil, nil, ErrDepartmentNotFound
	}
	previous := *dept
	var parent *int
	if req.ParentID != nil && *req.ParentID != 0 {
		p, err := s.repo.GetByID(ctx, *req.ParentID)
		if err != nil {
			return nil, nil, err
		}
		if p == nil {
			return nil, nil, ErrParentNotFound
		}
		cycle, err := s.repo.HasCycle(ctx, id, *req.ParentID)
		if err != nil {
			return nil, nil, err
		}
		if cycle {
			return nil, nil, ErrDepartmentCycle
		}
		parent = req.ParentID
	}
	// Projects are attributed to a BU by id: taken under another department a BU stops being a BU while the projects
	// keep pointing at it. They are moved to another BU first, as for a deletion.
	if err := s.refuseNestedBU(ctx, id, dept.Kind, parent); err != nil {
		return nil, nil, err
	}
	if err := s.repo.MoveDepartment(ctx, id, parent, req.Index, KindFor(parent)); err != nil {
		return nil, nil, err
	}
	moved, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return moved, &previous, nil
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
// to hand them over to (moveTo) is required: they move there and the department goes, in one step. changedBy goes into
// the history of every person who is moved. The deleted department is returned for the audit trail: its name is no
// longer in any list afterwards.
func (s *Service) Delete(ctx context.Context, id int, moveTo *int, changedBy string) (*Department, error) {
	dept, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dept == nil {
		return nil, ErrDepartmentNotFound
	}
	// Check if department has children
	children, err := s.repo.GetChildren(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(children) > 0 {
		return nil, ErrDepartmentHasChildren
	}

	usage, err := s.repo.Usage(ctx, id)
	if err != nil {
		return nil, err
	}
	// Projects stay where they are when people are handed over, so a BU that still carries projects cannot be
	// deleted or merged away: the DB would refuse it (projects.bu_id) and the projects would lose their side.
	if usage.Projects > 0 {
		return nil, ErrDepartmentHasProjects.With("count", strconv.Itoa(usage.Projects))
	}

	if moveTo != nil {
		if *moveTo == id {
			return nil, ErrBadMergeTarget
		}
		target, err := s.repo.GetByID(ctx, *moveTo)
		if err != nil {
			return nil, err
		}
		if target == nil {
			return nil, ErrMoveTargetNotFound
		}
		return dept, s.repo.DeleteMovingTo(ctx, id, *moveTo, changedBy)
	}

	if usage.Members > 0 || usage.Mappings > 0 {
		return nil, departmentInUse(*usage)
	}
	return dept, s.repo.Delete(ctx, id)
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
		existing.Kind = KindFor(parentID)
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
		Kind:             KindFor(parentID),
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
			r.fail(ErrDepartmentNameRequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if err := apperrors.CheckLen("name", row.Name, 255); err != nil { // the column's limit, like CreateDepartmentRequest's tag
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		parentID, err := s.resolveParentPath(ctx, row.ParentPath, resolved)
		if err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		existing, err := s.repo.GetByNameAndParentID(ctx, row.Name, parentID)
		if err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if existing != nil && overwrite {
			existing.OrderIndex = row.OrderIndex
			existing.HideDept = row.HideDept
			if err := s.repo.Update(ctx, existing); err != nil {
				r.fail(err)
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
				Kind:       KindFor(parentID),
			}
			if err := s.repo.Create(ctx, dept); err != nil {
				r.fail(err)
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
			return nil, ErrImportParentNotFound.With("path", walked)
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

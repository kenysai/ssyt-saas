package wecom

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/dgt-saas/backend/internal/modules/organization"
	"go.uber.org/zap"
)

// What a department stands for in WeCom can differ from what it is here: it may be named differently, and WeCom may
// have it under another department. The diff lists exactly that, for the departments that have a mapping, so that a
// person can look at each difference and take over the ones that should follow WeCom. Nothing is changed by looking.

const (
	// ParentSame: the department already is under the one its WeCom parent stands for.
	ParentSame = "same"
	// ParentDiffers: WeCom has it under another department, and that one is known here: it can be moved there.
	ParentDiffers = "differs"
	// ParentUnknown: WeCom's parent has no counterpart here (or none is mapped), so there is nothing to move it under.
	ParentUnknown = "unknown"
	// ParentCycle: moving it where WeCom has it would put it under one of its own sub-departments here.
	ParentCycle = "cycle"
)

// DepartmentDiffItem is one local department that stands for exactly one WeCom department, and how they differ.
type DepartmentDiffItem struct {
	DepartmentID     int    `json:"department_id"`
	LocalName        string `json:"local_name"`
	LocalPath        string `json:"local_path"`
	WxDeptID         int    `json:"wx_dept_id"`
	WxName           string `json:"wx_name"`
	NameDiffers      bool   `json:"name_differs"`
	LocalParentID    *int   `json:"local_parent_id"`
	LocalParentPath  string `json:"local_parent_path"`
	ParentStatus     string `json:"parent_status"`
	WantedParentID   *int   `json:"wanted_parent_id"` // where WeCom has it, as a local department; null with "differs" = the top level
	WantedParentPath string `json:"wanted_parent_path"`
}

// DepartmentDiffView is the difference list, with how many mapped departments were left out and why.
type DepartmentDiffView struct {
	Items     []DepartmentDiffItem `json:"items"`
	Compared  int                  `json:"compared"`  // mapped departments looked at
	Ambiguous int                  `json:"ambiguous"` // left out: several WeCom departments stand for the same local one, so which to follow is unclear
}

type diffLocal struct {
	ID       int
	Name     string
	ParentID int // 0 = top level
}

// computeDepartmentDiff compares every mapped WeCom department with the local one it stands for.
func computeDepartmentDiff(wx []wxDepartment, mapping map[int]int, locals []diffLocal) *DepartmentDiffView {
	byID := make(map[int]diffLocal, len(locals))
	names, parents := make(map[int]string, len(locals)), make(map[int]int, len(locals))
	for _, l := range locals {
		byID[l.ID] = l
		names[l.ID], parents[l.ID] = l.Name, l.ParentID
	}
	path := func(id int) string { return pathOf(id, names, parents) }

	standingFor := map[int]int{} // local department -> how many WeCom departments stand for it
	for _, d := range wx {
		if local, ok := mapping[d.ID]; ok && d.Known {
			standingFor[local]++
		}
	}

	// is `ancestor` the department itself or above it, in the local tree?
	isAboveOrSelf := func(ancestor, id int) bool {
		for n, i := id, 0; n != 0 && i < 1000; n, i = parents[n], i+1 {
			if n == ancestor {
				return true
			}
		}
		return false
	}

	view := &DepartmentDiffView{Items: []DepartmentDiffItem{}}
	for _, d := range wx {
		local, mapped := mapping[d.ID]
		l, exists := byID[local]
		if !d.Known || !mapped || !exists || strings.TrimSpace(d.Name) == "" {
			continue // nothing reliable to compare with
		}
		if standingFor[local] > 1 {
			view.Ambiguous++
			continue
		}
		view.Compared++
		item := DepartmentDiffItem{
			DepartmentID: l.ID, LocalName: l.Name, LocalPath: path(l.ID), WxDeptID: d.ID, WxName: d.Name,
			NameDiffers:  strings.TrimSpace(d.Name) != strings.TrimSpace(l.Name),
			ParentStatus: ParentUnknown,
		}
		if l.ParentID != 0 {
			p := l.ParentID
			item.LocalParentID, item.LocalParentPath = &p, path(p)
		}

		// where WeCom has it: the local department its WeCom parent stands for (WeCom's own top level = our top level)
		wanted, known := 0, false
		if d.ParentID == 0 {
			known = true
		} else if p, ok := mapping[d.ParentID]; ok {
			if _, there := byID[p]; there {
				wanted, known = p, true
			}
		}
		if known {
			if wanted != 0 {
				w := wanted
				item.WantedParentID, item.WantedParentPath = &w, path(w)
			}
			switch {
			case wanted == l.ParentID:
				item.ParentStatus = ParentSame
			case wanted != 0 && isAboveOrSelf(l.ID, wanted):
				item.ParentStatus = ParentCycle
			default:
				item.ParentStatus = ParentDiffers
			}
		}
		if item.NameDiffers || item.ParentStatus == ParentDiffers || item.ParentStatus == ParentCycle {
			view.Items = append(view.Items, item)
		}
	}
	sort.Slice(view.Items, func(i, j int) bool { return view.Items[i].LocalPath < view.Items[j].LocalPath })
	return view
}

func (s *OrgSyncService) loadDiffLocals(ctx context.Context) ([]diffLocal, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, COALESCE(parent_id, 0) FROM departments WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}
	defer rows.Close()
	var out []diffLocal
	for rows.Next() {
		var l diffLocal
		if err := rows.Scan(&l.ID, &l.Name, &l.ParentID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ListDepartmentDiff reads what differs between the mapped departments and WeCom.
func (s *OrgSyncService) ListDepartmentDiff(ctx context.Context) (*DepartmentDiffView, error) {
	wx, _, err := s.wecomDepartments(ctx)
	if err != nil {
		return nil, err
	}
	mapping, err := s.wxToLocal(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	locals, err := s.loadDiffLocals(ctx)
	if err != nil {
		return nil, err
	}
	return computeDepartmentDiff(wx, mapping, locals), nil
}

// DepartmentDiffApply is what the person chose: the departments (by local id) that take WeCom's name, and those that
// move to where WeCom has them.
type DepartmentDiffApply struct {
	Names []int `json:"names"`
	Moves []int `json:"moves"`
}

// DiffFailure says why a chosen difference was not taken over.
type DiffFailure struct {
	DepartmentID int    `json:"department_id"`
	Kind         string `json:"kind"`   // "name" or "move"
	Reason       string `json:"reason"` // not_listed: no longer a difference (or not mapped one to one); unknown_parent; cycle; failed
}

type DepartmentDiffApplyResult struct {
	Renamed int           `json:"renamed"`
	Moved   int           `json:"moved"`
	Failed  []DiffFailure `json:"failed"`
}

// ApplyDepartmentDiff takes over the chosen differences. It looks at the differences again first: only what still is
// one is applied, so a list that was looked at a while ago cannot write anything that is no longer true. Each change
// stands on its own: one that cannot be made is reported and the others go ahead.
func (s *OrgSyncService) ApplyDepartmentDiff(ctx context.Context, by string, req DepartmentDiffApply) (*DepartmentDiffApplyResult, error) {
	view, err := s.ListDepartmentDiff(ctx)
	if err != nil {
		return nil, err
	}
	current := make(map[int]DepartmentDiffItem, len(view.Items))
	for _, it := range view.Items {
		current[it.DepartmentID] = it
	}
	res := &DepartmentDiffApplyResult{Failed: []DiffFailure{}}
	orgRepo := organization.NewRepository(s.pool)

	for _, id := range req.Names {
		it, ok := current[id]
		if !ok || !it.NameDiffers {
			res.Failed = append(res.Failed, DiffFailure{DepartmentID: id, Kind: "name", Reason: "not_listed"})
			continue
		}
		name := strings.TrimSpace(it.WxName)
		if _, err := s.pool.Exec(ctx, `UPDATE departments SET name = $2, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id, name); err != nil {
			zap.L().Warn("rename department from WeCom failed", zap.Int("department_id", id), zap.Error(err))
			res.Failed = append(res.Failed, DiffFailure{DepartmentID: id, Kind: "name", Reason: "failed"})
			continue
		}
		zap.L().Info("department renamed to follow WeCom", zap.Int("department_id", id), zap.String("from", it.LocalName), zap.String("to", name), zap.String("by", by))
		res.Renamed++
	}

	for _, id := range req.Moves {
		it, ok := current[id]
		switch {
		case !ok || (it.ParentStatus != ParentDiffers && it.ParentStatus != ParentCycle):
			res.Failed = append(res.Failed, DiffFailure{DepartmentID: id, Kind: "move", Reason: "not_listed"})
			continue
		case it.ParentStatus == ParentCycle:
			res.Failed = append(res.Failed, DiffFailure{DepartmentID: id, Kind: "move", Reason: "cycle"})
			continue
		}
		// earlier moves in this request may have changed the tree: check again against it
		if it.WantedParentID != nil {
			if cycle, err := orgRepo.HasCycle(ctx, id, *it.WantedParentID); err != nil || cycle {
				res.Failed = append(res.Failed, DiffFailure{DepartmentID: id, Kind: "move", Reason: "cycle"})
				continue
			}
		}
		if err := orgRepo.MoveDepartment(ctx, id, it.WantedParentID, nil, organization.KindFor(it.WantedParentID)); err != nil {
			zap.L().Warn("move department to follow WeCom failed", zap.Int("department_id", id), zap.Error(err))
			res.Failed = append(res.Failed, DiffFailure{DepartmentID: id, Kind: "move", Reason: "failed"})
			continue
		}
		zap.L().Info("department moved to follow WeCom", zap.Int("department_id", id), zap.String("from", it.LocalParentPath), zap.String("to", it.WantedParentPath), zap.String("by", by))
		res.Moved++
	}
	return res, nil
}

package wecom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// ---------------------------------------------------------------------------------------------------------
// Names and paths: pure helpers, tested without a database.
// ---------------------------------------------------------------------------------------------------------

// normalizeDeptName makes two spellings of the same department comparable: "BU-服务" and "BU服务", or
// "其他（待设置部门）" typed with half-width brackets. Case, spaces and punctuation do not count.
func normalizeDeptName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// pathOf joins the names from the root down to id, following parents, with a guard against loops.
func pathOf(id int, names map[int]string, parents map[int]int) string {
	var parts []string
	seen := map[int]bool{}
	for cur := id; cur != 0 && !seen[cur]; cur = parents[cur] {
		seen[cur] = true
		name, ok := names[cur]
		if !ok {
			break
		}
		parts = append([]string{name}, parts...)
	}
	return strings.Join(parts, " / ")
}

// LocalDepartment is a department of this system, with its path from the root, for the picker.
type LocalDepartment struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// Suggestion reasons.
const (
	ReasonSameNameAndParent = "same_name_and_parent"
	ReasonSameName          = "same_name"
)

// DeptSuggestion is the local department a WeCom department most likely stands for.
type DeptSuggestion struct {
	Department LocalDepartment `json:"department"`
	Reason     string          `json:"reason"`
}

type localDept struct {
	LocalDepartment
	ParentName string
}

// suggestDepartment finds the local department a WeCom department (by its name and its parent's name) most
// likely stands for: the same name under the same parent, else the only department of that name. When
// several share the name and the parent cannot tell them apart, it suggests nothing rather than guess.
func suggestDepartment(name, parentName string, locals []localDept) *DeptSuggestion {
	want := normalizeDeptName(name)
	if want == "" {
		return nil
	}
	var sameName, sameBoth []localDept
	for _, l := range locals {
		if normalizeDeptName(l.Name) != want {
			continue
		}
		sameName = append(sameName, l)
		if normalizeDeptName(l.ParentName) == normalizeDeptName(parentName) {
			sameBoth = append(sameBoth, l)
		}
	}
	switch {
	case len(sameBoth) == 1:
		return &DeptSuggestion{Department: sameBoth[0].LocalDepartment, Reason: ReasonSameNameAndParent}
	case len(sameBoth) == 0 && len(sameName) == 1:
		return &DeptSuggestion{Department: sameName[0].LocalDepartment, Reason: ReasonSameName}
	}
	return nil
}

// ---------------------------------------------------------------------------------------------------------
// The mapping view.
// ---------------------------------------------------------------------------------------------------------

// DepartmentMapItem is one WeCom department with what it is mapped to, or the best guess.
type DepartmentMapItem struct {
	WxDeptID      int              `json:"wx_dept_id"`
	Name          string           `json:"name"`
	ParentWxID    int              `json:"parent_wx_dept_id"`
	Path          string           `json:"path"`
	EmployeeCount int              `json:"employee_count"` // employees whose main department it is
	Mapped        *LocalDepartment `json:"mapped"`
	Suggestion    *DeptSuggestion  `json:"suggestion"`
}

// DepartmentMapView is everything the mapping page shows.
type DepartmentMapView struct {
	Items       []DepartmentMapItem `json:"items"`
	Departments []LocalDepartment   `json:"departments"` // every local department, for the picker
}

// DepartmentMapChange sets one mapping, or removes it when DepartmentID is nil.
type DepartmentMapChange struct {
	WxDeptID     int  `json:"wx_dept_id"`
	DepartmentID *int `json:"department_id"`
}

var ErrUnknownLocalDepartment = errors.New("the department to map to does not exist")

type wxDepartment struct {
	ID       int
	Name     string
	ParentID int
	Known    bool // described by a sync; false for an id only an employee's main department points at
}

// wecomDepartments returns the WeCom departments as last staged by a sync (the newest proposal per id), plus
// any id an employee's main department points at that no sync has described, which is named by its id.
func (s *OrgSyncService) wecomDepartments(ctx context.Context) ([]wxDepartment, map[int]int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (wecom_id) wecom_id::int, proposed_data->>'name', COALESCE((proposed_data->>'parentid')::int, 0)
		FROM wecom_sync_pending_changes WHERE entity_type = 'department' ORDER BY wecom_id, id DESC`)
	if err != nil {
		return nil, nil, fmt.Errorf("list staged wecom departments: %w", err)
	}
	defer rows.Close()
	var out []wxDepartment
	known := map[int]bool{}
	for rows.Next() {
		var d wxDepartment
		if err := rows.Scan(&d.ID, &d.Name, &d.ParentID); err != nil {
			return nil, nil, err
		}
		d.Known = true
		out = append(out, d)
		known[d.ID] = true
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	// employees per WeCom main department
	counts := map[int]int{}
	crow, err := s.pool.Query(ctx, `SELECT main_department_id, count(*) FROM employees
		WHERE deleted_at IS NULL AND main_department_id IS NOT NULL AND main_department_id > 0 GROUP BY 1`)
	if err != nil {
		return nil, nil, fmt.Errorf("count employees per wecom department: %w", err)
	}
	defer crow.Close()
	for crow.Next() {
		var id, n int
		if err := crow.Scan(&id, &n); err != nil {
			return nil, nil, err
		}
		counts[id] = n
		if !known[id] {
			out = append(out, wxDepartment{ID: id, Name: fmt.Sprintf("(企业微信部门 %d)", id)})
		}
	}
	return out, counts, crow.Err()
}

func (s *OrgSyncService) localDepartments(ctx context.Context) ([]localDept, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, COALESCE(parent_id, 0) FROM departments WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}
	defer rows.Close()
	names := map[int]string{}
	parents := map[int]int{}
	var ids []int
	for rows.Next() {
		var id, parent int
		var name string
		if err := rows.Scan(&id, &name, &parent); err != nil {
			return nil, err
		}
		names[id], parents[id] = name, parent
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]localDept, 0, len(ids))
	for _, id := range ids {
		out = append(out, localDept{
			LocalDepartment: LocalDepartment{ID: id, Name: names[id], Path: pathOf(id, names, parents)},
			ParentName:      names[parents[id]],
		})
	}
	return out, nil
}

// wxToLocal reads the mapping: the table, and the older departments.wx_dept_id for departments linked by a sync.
func (s *OrgSyncService) wxToLocal(ctx context.Context, q pgxQuerier) (map[int]int, error) {
	out := map[int]int{}
	rows, err := q.Query(ctx, `SELECT wx_dept_id, id FROM departments WHERE wx_dept_id IS NOT NULL AND deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var wx, local int
		if err := rows.Scan(&wx, &local); err != nil {
			rows.Close()
			return nil, err
		}
		out[wx] = local
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT m.wx_dept_id, m.department_id FROM wecom_department_map m
		JOIN departments d ON d.id = m.department_id AND d.deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var wx, local int
		if err := rows.Scan(&wx, &local); err != nil {
			return nil, err
		}
		out[wx] = local // an explicit mapping wins
	}
	return out, rows.Err()
}

// pgxQuerier is what the mapping reads need; a pool and a transaction both have it.
type pgxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ListDepartmentMap builds the mapping page: every WeCom department, what it maps to, a suggestion for those
// that map to nothing, and the local departments to choose from.
func (s *OrgSyncService) ListDepartmentMap(ctx context.Context) (*DepartmentMapView, error) {
	wx, counts, err := s.wecomDepartments(ctx)
	if err != nil {
		return nil, err
	}
	locals, err := s.localDepartments(ctx)
	if err != nil {
		return nil, err
	}
	mapping, err := s.wxToLocal(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	byID := map[int]LocalDepartment{}
	for _, l := range locals {
		byID[l.ID] = l.LocalDepartment
	}
	names, parents := map[int]string{}, map[int]int{}
	for _, d := range wx {
		names[d.ID], parents[d.ID] = d.Name, d.ParentID
	}

	items := make([]DepartmentMapItem, 0, len(wx))
	for _, d := range wx {
		item := DepartmentMapItem{
			WxDeptID: d.ID, Name: d.Name, ParentWxID: d.ParentID,
			Path: pathOf(d.ID, names, parents), EmployeeCount: counts[d.ID],
		}
		if local, ok := mapping[d.ID]; ok {
			l := byID[local]
			item.Mapped = &l
		} else {
			item.Suggestion = suggestDepartment(d.Name, names[d.ParentID], locals)
		}
		items = append(items, item)
	}
	// the biggest unmapped departments first: that is where the work is
	sort.SliceStable(items, func(i, j int) bool {
		if (items[i].Mapped == nil) != (items[j].Mapped == nil) {
			return items[i].Mapped == nil
		}
		if items[i].EmployeeCount != items[j].EmployeeCount {
			return items[i].EmployeeCount > items[j].EmployeeCount
		}
		return items[i].Path < items[j].Path
	})
	view := &DepartmentMapView{Items: items, Departments: make([]LocalDepartment, 0, len(locals))}
	for _, l := range locals {
		view.Departments = append(view.Departments, l.LocalDepartment)
	}
	sort.Slice(view.Departments, func(i, j int) bool { return view.Departments[i].Path < view.Departments[j].Path })
	return view, nil
}

// SaveDepartmentMap sets or removes mappings in one transaction.
func (s *OrgSyncService) SaveDepartmentMap(ctx context.Context, by string, changes []DepartmentMapChange) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, c := range changes {
		if c.WxDeptID <= 0 {
			return fmt.Errorf("invalid wecom department id %d", c.WxDeptID)
		}
		if c.DepartmentID == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM wecom_department_map WHERE wx_dept_id = $1`, c.WxDeptID); err != nil {
				return err
			}
			continue
		}
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM departments WHERE id = $1 AND deleted_at IS NULL`, *c.DepartmentID).Scan(&one); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUnknownLocalDepartment
			}
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES ($1, $2, $3)
			ON CONFLICT (wx_dept_id) DO UPDATE SET department_id = EXCLUDED.department_id, mapped_by = EXCLUDED.mapped_by, mapped_at = NOW()`,
			c.WxDeptID, *c.DepartmentID, by); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ---------------------------------------------------------------------------------------------------------
// Giving existing employees their departments from the mapping.
// ---------------------------------------------------------------------------------------------------------

// fillCandidate is an employee with no department yet, with what WeCom says about their departments.
type fillCandidate struct {
	EmployeeID int
	Name       string
	WxDepts    []int // WeCom's department list for them, main first when known
	MainWx     int
	LeaderWx   map[int]bool
}

// FillOutcome is what would happen, or happened, to one employee.
type FillOutcome struct {
	EmployeeID int
	Name       string
	Status     string // filled | unmapped | unknown
	Local      []int  // the local departments, primary first, when filled
	PrimaryIdx int
	Leader     map[int]bool // local id -> leads it
}

const (
	FillFilled   = "filled"
	FillUnmapped = "unmapped" // WeCom lists departments for them, but none is mapped yet
	FillUnknown  = "unknown"  // nothing is known about their departments
)

// planFill works out, from the mapping, which local departments each candidate gets. A WeCom department that
// is not mapped adds nothing; two that map to the same local department count once. The primary one is the
// local department of WeCom's main department when that is mapped, else the first.
func planFill(cands []fillCandidate, mapping map[int]int) []FillOutcome {
	out := make([]FillOutcome, 0, len(cands))
	for _, c := range cands {
		o := FillOutcome{EmployeeID: c.EmployeeID, Name: c.Name, Leader: map[int]bool{}}
		if len(c.WxDepts) == 0 {
			o.Status = FillUnknown
			out = append(out, o)
			continue
		}
		seen := map[int]bool{}
		for _, wx := range c.WxDepts {
			local, ok := mapping[wx]
			if !ok {
				continue
			}
			if !seen[local] {
				seen[local] = true
				o.Local = append(o.Local, local)
			}
			if c.LeaderWx[wx] {
				o.Leader[local] = true
			}
		}
		if len(o.Local) == 0 {
			o.Status = FillUnmapped
			out = append(out, o)
			continue
		}
		o.Status = FillFilled
		if mainLocal, ok := mapping[c.MainWx]; ok {
			for i, l := range o.Local {
				if l == mainLocal {
					o.PrimaryIdx = i
				}
			}
		}
		out = append(out, o)
	}
	return out
}

// fillCandidates reads the employees that have no department yet, with WeCom's department list from the
// newest staged change for them (their main department alone when there is none).
func (s *OrgSyncService) fillCandidates(ctx context.Context, q pgxQuerier) ([]fillCandidate, int, error) {
	var already int
	if err := q.QueryRow(ctx, `SELECT count(DISTINCT ed.employee_id) FROM employee_departments ed
		JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL`).Scan(&already); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, `
		SELECT e.id, e.name, COALESCE(e.main_department_id, 0),
		       (SELECT c.proposed_data FROM wecom_sync_pending_changes c
		         WHERE c.entity_type = 'employee' AND c.wecom_id = e.wecom_userid ORDER BY c.id DESC LIMIT 1)
		FROM employees e
		WHERE e.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM employee_departments ed WHERE ed.employee_id = e.id)
		ORDER BY e.id`)
	if err != nil {
		return nil, 0, fmt.Errorf("list employees without departments: %w", err)
	}
	defer rows.Close()
	var out []fillCandidate
	for rows.Next() {
		var c fillCandidate
		var proposed []byte
		if err := rows.Scan(&c.EmployeeID, &c.Name, &c.MainWx, &proposed); err != nil {
			return nil, 0, err
		}
		c.LeaderWx = map[int]bool{}
		if len(proposed) > 0 {
			var u struct {
				Department     []int `json:"department"`
				MainDepartment int   `json:"main_department"`
				IsLeaderInDept []int `json:"is_leader_in_dept"`
			}
			if json.Unmarshal(proposed, &u) == nil && len(u.Department) > 0 {
				c.WxDepts = u.Department
				if u.MainDepartment > 0 {
					c.MainWx = u.MainDepartment
				}
				for i, wx := range u.Department {
					if i < len(u.IsLeaderInDept) && u.IsLeaderInDept[i] == 1 {
						c.LeaderWx[wx] = true
					}
				}
			}
		}
		if len(c.WxDepts) == 0 && c.MainWx > 0 {
			c.WxDepts = []int{c.MainWx}
		}
		out = append(out, c)
	}
	return out, already, rows.Err()
}

// FillSample is one employee named in a preview.
type FillSample struct {
	EmployeeID int      `json:"employee_id"`
	Name       string   `json:"name"`
	To         []string `json:"to,omitempty"` // the local departments they would get
}

// FillSummary says how an apply would go, or went.
type FillSummary struct {
	Filled          int          `json:"filled"`           // employees who get departments
	Unmapped        int          `json:"unmapped"`         // WeCom lists departments for them, none mapped
	Unknown         int          `json:"unknown"`          // nothing known about their departments
	AlreadyHave     int          `json:"already_have"`     // employees who already have departments (left alone)
	FilledSamples   []FillSample `json:"filled_samples"`   // first few
	UnmappedSamples []FillSample `json:"unmapped_samples"` // first few
}

const sampleSize = 15

// PreviewEmployeeDepartments describes what ApplyEmployeeDepartments would do, writing nothing.
func (s *OrgSyncService) PreviewEmployeeDepartments(ctx context.Context) (*FillSummary, error) {
	sum, _, err := s.fillPlan(ctx, s.pool)
	return sum, err
}

func (s *OrgSyncService) fillPlan(ctx context.Context, q pgxQuerier) (*FillSummary, []FillOutcome, error) {
	mapping, err := s.wxToLocal(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	locals, err := s.localDepartments(ctx)
	if err != nil {
		return nil, nil, err
	}
	pathByID := map[int]string{}
	for _, l := range locals {
		pathByID[l.ID] = l.Path
	}
	cands, already, err := s.fillCandidates(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	plan := planFill(cands, mapping)
	sum := &FillSummary{AlreadyHave: already}
	for _, o := range plan {
		switch o.Status {
		case FillFilled:
			sum.Filled++
			if len(sum.FilledSamples) < sampleSize {
				smp := FillSample{EmployeeID: o.EmployeeID, Name: o.Name}
				for _, l := range o.Local {
					smp.To = append(smp.To, pathByID[l])
				}
				sum.FilledSamples = append(sum.FilledSamples, smp)
			}
		case FillUnmapped:
			sum.Unmapped++
			if len(sum.UnmappedSamples) < sampleSize {
				sum.UnmappedSamples = append(sum.UnmappedSamples, FillSample{EmployeeID: o.EmployeeID, Name: o.Name})
			}
		default:
			sum.Unknown++
		}
	}
	return sum, plan, nil
}

// ApplyEmployeeDepartments gives the employees who have no department the local departments their WeCom
// departments map to. Employees who already have departments are left as they are.
func (s *OrgSyncService) ApplyEmployeeDepartments(ctx context.Context) (*FillSummary, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	sum, plan, err := s.fillPlan(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, o := range plan {
		if o.Status != FillFilled {
			continue
		}
		if err := writeEmployeeDepartments(ctx, tx, o.EmployeeID, o.Local, o.Leader, o.PrimaryIdx); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return sum, nil
}

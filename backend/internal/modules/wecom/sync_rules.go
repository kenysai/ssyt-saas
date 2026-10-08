package wecom

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

// Since 2022 WeCom no longer returns phone, email, gender, avatar and the like to
// self-built apps created after 2022-06-20, so those fields arrive empty for
// everyone. A sync must therefore never treat "WeCom sent nothing" as "clear the
// local value": an empty WeCom value is ignored, a non-empty one that differs from
// the local value is a difference a human has to confirm, and a non-empty one is
// the only kind that is ever written.
//
// name, wecom_status and the department fields are always supplied by WeCom, so
// they follow WeCom as before.

// differs reports whether a field whose emptiness means "WeCom did not tell us"
// carries a difference worth reviewing.
func differs(proposed, local string) bool {
	p := strings.TrimSpace(proposed)
	return p != "" && p != strings.TrimSpace(local)
}

// optionalEmployeeFields are the employee fields subject to the rule above, keyed
// by the diff/field name the review page shows.
func optionalEmployeeFields(user client.UserResponse) map[string]string {
	return map[string]string{
		"email":             user.Email,
		"phone":             user.Mobile,
		"english_name":      user.EnglishName,
		"alias":             user.Alias,
		"position":          user.Position,
		"external_position": user.ExternalPosition,
		"gender":            convertWeComGender(user.Gender),
	}
}

// leaderDepartments returns the WeCom department ids a member leads. WeCom sends
// is_leader_in_dept as a 0/1 array aligned with department.
func leaderDepartments(departments, isLeaderInDept []int) []int {
	leads := make([]int, 0, len(departments))
	for i, id := range departments {
		if i < len(isLeaderInDept) && isLeaderInDept[i] == 1 {
			leads = append(leads, id)
		}
	}
	return leads
}

// localDepartment is the part of a local department the name+parent match needs.
type localDepartment struct {
	ID       int
	Name     string
	ParentID int // local parent id; 0 for a root
	WxID     int // WeCom department id it is already linked to; 0 = not linked
}

// planDepartmentBindings decides which still-unlinked local departments are the
// WeCom departments they appear to be, matching by name and by parent. It never
// guesses: a WeCom department binds only when exactly one unlinked local
// department has its name under the matching parent, and a local department is
// handed to at most one WeCom department. Everything else is left to be created
// as a new department.
//
// A WeCom root (parentid 0) matches a local root. A WeCom child matches a local
// department whose parent is the local department of the WeCom parent, whether
// that link already exists or was decided earlier in this plan, so the plan is
// built top-down and children follow the parents they just matched.
//
// It returns WeCom department id -> local department id, only for new bindings.
func planDepartmentBindings(wecom []client.Department, local []localDepartment) map[int]int {
	byID := make(map[int]client.Department, len(wecom))
	for _, d := range wecom {
		byID[d.ID] = d
	}

	linked := map[int]int{} // WeCom id -> local id, for links that already exist
	candidates := map[string][]localDepartment{}
	for _, l := range local {
		if l.WxID != 0 {
			linked[l.WxID] = l.ID
			continue
		}
		key := strings.TrimSpace(l.Name)
		candidates[key] = append(candidates[key], l)
	}

	plan := map[int]int{}
	taken := map[int]bool{}
	localOfWx := func(wxID int) int {
		if id, ok := linked[wxID]; ok {
			return id
		}
		return plan[wxID]
	}

	depth := func(d client.Department) int {
		n := 0
		for cur := d; cur.ParentID != 0 && n <= len(wecom); n++ {
			p, ok := byID[cur.ParentID]
			if !ok {
				break
			}
			cur = p
		}
		return n
	}
	ordered := append([]client.Department(nil), wecom...)
	sort.SliceStable(ordered, func(i, j int) bool { return depth(ordered[i]) < depth(ordered[j]) })

	for _, wd := range ordered {
		if _, already := linked[wd.ID]; already {
			continue
		}
		wantParent := 0
		if wd.ParentID != 0 {
			if wantParent = localOfWx(wd.ParentID); wantParent == 0 {
				continue // the WeCom parent has no local counterpart, so there is no safe match
			}
		}
		var matches []localDepartment
		for _, c := range candidates[strings.TrimSpace(wd.Name)] {
			if !taken[c.ID] && c.ParentID == wantParent {
				matches = append(matches, c)
			}
		}
		if len(matches) == 1 {
			plan[wd.ID] = matches[0].ID
			taken[matches[0].ID] = true
		}
	}
	return plan
}

// decodeCurrent reads a current_data JSON object into strings. The stored object
// mixes strings, numbers and booleans; decoding it straight into map[string]string
// silently drops every non-string field, so numeric fields such as
// main_department_id and wecom_status always looked different from WeCom.
func decodeCurrent(current string) map[string]string {
	raw := map[string]any{}
	_ = json.Unmarshal([]byte(current), &raw)
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		switch x := v.(type) {
		case nil:
			out[k] = ""
		case string:
			out[k] = x
		case float64:
			out[k] = fmt.Sprintf("%.0f", x)
		default:
			out[k] = fmt.Sprint(x)
		}
	}
	return out
}

// localTarget is the local record a staged change was reviewed against: the
// existing one for an update, or the one proposed to be linked. 0 = none (create).
func localTarget(c *PendingChange) int {
	if c.LocalEntityID == nil {
		return 0
	}
	return *c.LocalEntityID
}

// syncTypesFor maps the entity types a user may handle to the sync-run types they may see
// in the history. The old combined "full" run belongs to neither alone, so only someone who
// may handle both sees it.
func syncTypesFor(entityTypes []string) []string {
	var types []string
	hasDept, hasEmp := false, false
	for _, e := range entityTypes {
		switch e {
		case "department":
			hasDept = true
			types = append(types, "department")
		case "employee":
			hasEmp = true
			types = append(types, "employee")
		}
	}
	if hasDept && hasEmp {
		types = append(types, "full")
	}
	return types
}

// recordVisible reports whether a user who may handle the given entity types may see a run.
func recordVisible(r *OrgSyncRecord, entityTypes []string) bool {
	for _, t := range syncTypesFor(entityTypes) {
		if t == r.SyncType {
			return true
		}
	}
	return false
}

package wecom

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

// The outbound push decides what to write into the WeCom address book from the local employees. It is the mirror of
// the inbound sync: that one reads WeCom and stages a change for a human to approve; this one compares the local
// records with the members WeCom returned and produces the same kind of review list. Nothing here writes.
//
// Two rules carried over from the inbound side (see sync_rules.go):
//   - an empty local value means "this system does not know", so it never clears a WeCom field;
//   - a member WeCom lists that no local employee stands for is left alone (the inbound sync's job), only counted.
//
// A local employee whose departments are not linked to WeCom departments cannot be pushed: the member would have to
// be created without a department. Those are reported as problems on the item, not silently skipped.
const (
	OutboundCreate  = "create"
	OutboundUpdate  = "update"
	OutboundArchive = "archive"
)

// OutboundDepartment is one department of a local employee, with the WeCom department it is linked to (0 = not linked).
type OutboundDepartment struct {
	ID       int
	Name     string
	WxDeptID int
	// Ambiguous marks a department mapped to more than one WeCom department: the push cannot know where its people go.
	Ambiguous bool
	Primary   bool
	Leader    bool
}

// OutboundEmployee is the local side of the preview.
type OutboundEmployee struct {
	ID          int
	EmployeeNo  string
	Name        string
	WeComUserID string
	Status      string
	Email       string
	Phone       string
	Telephone   string
	Position    string
	Alias       string
	EnglishName string
	Gender      string // male / female / ""
	Departments []OutboundDepartment
	// PushedFingerprint is the write-only fingerprint stored by the last successful push ("" = never pushed).
	PushedFingerprint string
}

// OutboundChange is one field the push would write, with the value it would replace.
type OutboundChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// OutboundItem is one employee and what the push would do with them.
type OutboundItem struct {
	Action         string           `json:"action"`
	EmployeeID     int              `json:"employee_id"`
	EmployeeNo     string           `json:"employee_no"`
	Name           string           `json:"name"`
	WeComUserID    string           `json:"wecom_userid"`
	DepartmentIDs  []int            `json:"wx_department_ids"`
	MainDepartment int              `json:"main_department_id"`
	Changes        []OutboundChange `json:"changes"`
	Problems       []string         `json:"problems"`
}

// OutboundSummary counts the preview. Create + Update + Archive + Unchanged = LocalEmployees; WeComOnly counts the
// members no local employee stands for.
type OutboundSummary struct {
	WeComMembers   int `json:"wecom_members"`
	LocalEmployees int `json:"local_employees"`
	Create         int `json:"create"`
	Update         int `json:"update"`
	Archive        int `json:"archive"`
	Unchanged      int `json:"unchanged"`
	WithProblems   int `json:"with_problems"`
	WeComOnly      int `json:"wecom_only"`
	// ReadFailures counts the departments whose members WeCom refused to list: the preview is then incomplete, and
	// applying it could propose a create for someone already in the directory.
	ReadFailures int `json:"read_failures"`
}

// OutboundPreview is the whole review list.
type OutboundPreview struct {
	GeneratedAt string          `json:"generated_at,omitempty"`
	Summary     OutboundSummary `json:"summary"`
	Problems    []string        `json:"problems"`
	// DepartmentNames names the WeCom department ids the items carry, so a page can show "研发 (#7)".
	DepartmentNames map[string]string `json:"department_names"`
	Items           []OutboundItem    `json:"items"`
}

// buildOutboundPreview compares the local employees with the members WeCom returned.
func buildOutboundPreview(locals []OutboundEmployee, members []client.UserResponse) *OutboundPreview {
	byUserID := make(map[string]client.UserResponse, len(members))
	for _, m := range members {
		byUserID[m.UserID] = m
	}

	preview := &OutboundPreview{Items: make([]OutboundItem, 0, len(locals)), DepartmentNames: departmentNames(locals)}
	preview.Summary.WeComMembers = len(byUserID)
	seenLocal := make(map[string]bool, len(locals))

	for _, local := range locals {
		userID := outboundUserID(local)
		if userID != "" {
			seenLocal[userID] = true
		}
		// Not started yet: nothing to push and nothing to archive.
		if local.Status == "pending" {
			continue
		}
		preview.Summary.LocalEmployees++

		member, inWeCom := byUserID[userID]
		if local.Status == "resigned" || local.Status == "inactive" {
			// WeCom has no "disable" API: archiving is an apply-time decision (move into an archive department or
			// delete), so the preview only says who has left. Someone already gone from WeCom needs nothing.
			if !inWeCom {
				preview.Summary.Unchanged++
				continue
			}
			preview.Summary.Archive++
			preview.Items = append(preview.Items, OutboundItem{
				Action:        OutboundArchive,
				EmployeeID:    local.ID,
				EmployeeNo:    local.EmployeeNo,
				Name:          local.Name,
				WeComUserID:   userID,
				DepartmentIDs: mappedDepartmentIDs(local),
				Problems:      archiveProblems(local),
			})
			continue
		}

		item := OutboundItem{
			Action:         OutboundCreate,
			EmployeeID:     local.ID,
			EmployeeNo:     local.EmployeeNo,
			Name:           local.Name,
			WeComUserID:    userID,
			DepartmentIDs:  mappedDepartmentIDs(local),
			MainDepartment: mainDepartmentID(local),
			Changes:        []OutboundChange{},
			Problems:       departmentProblems(local),
		}
		if userID == "" {
			item.Problems = append(item.Problems, "工号为空，无法生成企业微信 userid")
		}
		if strings.TrimSpace(local.Name) == "" {
			item.Problems = append(item.Problems, "姓名为空，企业微信不接受")
		}

		if inWeCom {
			item.Action = OutboundUpdate
			item.Changes = memberChanges(local, member)
			if warning := memberStatusWarning(member); warning != "" {
				item.Problems = append(item.Problems, warning)
			}
			if len(item.Changes) == 0 && len(item.Problems) == 0 {
				preview.Summary.Unchanged++
				continue
			}
			preview.Summary.Update++
		} else {
			preview.Summary.Create++
		}

		if len(item.Problems) > 0 {
			preview.Summary.WithProblems++
		}
		preview.Items = append(preview.Items, item)
	}

	preview.Summary.WeComOnly = 0
	for userID := range byUserID {
		if !seenLocal[userID] {
			preview.Summary.WeComOnly++
		}
	}

	markDuplicateUserIDs(preview)
	sortOutboundItems(preview.Items)
	return preview
}

// memberChanges lists the fields the push would write: a non-empty local value that differs from the member's. name is
// the exception (WeCom always has one); it is written whenever it differs, and an empty local name is a problem.
// english_name is left out: WeCom reads it back but has no field to write it with.
func memberChanges(local OutboundEmployee, member client.UserResponse) []OutboundChange {
	changes := make([]OutboundChange, 0, 8)
	add := func(field, from, to string) {
		from, to = strings.TrimSpace(from), strings.TrimSpace(to)
		if to == "" || to == from {
			return
		}
		changes = append(changes, OutboundChange{Field: field, From: from, To: to})
	}

	add("name", member.Name, local.Name)
	add("position", member.Position, local.Position)
	add("alias", member.Alias, local.Alias)
	// These four cannot be read back (WeCom stopped returning them in 2022), so a push cannot be confirmed by a read.
	// They are proposed until the local values match what was last pushed, and left out after that. The fingerprint
	// says that the set changed, not which value did, so a change re-sends the whole set (writing an unchanged value
	// is a no-op).
	if !writeOnlyAlreadyPushed(local) {
		add("phone", member.Mobile, local.Phone)
		add("telephone", member.Telephone, local.Telephone)
		add("email", member.Email, local.Email)
		add("gender", convertWeComGender(member.Gender), local.Gender)
	}

	weComDepts := sortedCopy(member.Department)
	localDepts := mappedDepartmentIDs(local)
	if !equalInts(weComDepts, localDepts) {
		changes = append(changes, OutboundChange{Field: "department", From: joinInts(weComDepts), To: joinInts(localDepts)})
	}
	if main := mainDepartmentID(local); main > 0 && main != member.MainDepartment {
		changes = append(changes, OutboundChange{Field: "main_department", From: fmt.Sprint(member.MainDepartment), To: fmt.Sprint(main)})
	}
	weComLeaders := leaderDepartmentIDs(member)
	if localLeaders := localLeaderDepartmentIDs(local); !equalInts(weComLeaders, localLeaders) {
		changes = append(changes, OutboundChange{Field: "is_leader_in_dept", From: joinInts(weComLeaders), To: joinInts(localLeaders)})
	}
	return changes
}

// writeOnlyFingerprint hashes the employee fields WeCom accepts but no longer returns. After a push the hash is stored
// on the employee; while the local values still hash to it, the preview leaves them out. A changed value hashes
// differently and is proposed again, so a real edit is never hidden by the noise of an unverifiable field.
func writeOnlyFingerprint(local OutboundEmployee) string {
	h := sha256.New()
	for _, v := range []string{local.Phone, local.Telephone, local.Email, local.Gender} {
		_, _ = io.WriteString(h, strings.TrimSpace(v))
		_, _ = io.WriteString(h, "\x00")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// writeOnlyAlreadyPushed reports whether these values are the ones the last push wrote.
func writeOnlyAlreadyPushed(local OutboundEmployee) bool {
	return local.PushedFingerprint != "" && local.PushedFingerprint == writeOnlyFingerprint(local)
}

// memberStatusWarning reports a WeCom status an update cannot fix: the member was disabled, has not activated yet or
// has left the enterprise, and only an administrator in the WeCom console can change that.
func memberStatusWarning(member client.UserResponse) string {
	switch member.Status {
	case 2:
		return "企业微信侧该成员已被禁用，更新接口不能恢复，需要管理员在企业微信后台处理"
	case 4:
		return "企业微信侧该成员尚未激活，更新接口不能激活，需要管理员在企业微信后台处理"
	case 5:
		return "企业微信侧该成员已退出企业，更新不会生效，需要管理员在企业微信后台重新邀请"
	}
	return ""
}

func archiveProblems(local OutboundEmployee) []string {
	problems := departmentProblems(local)
	return append(problems, "企业微信没有停用成员的接口：应用时移入归档部门或删除，需要先决定目标部门")
}

func departmentProblems(local OutboundEmployee) []string {
	var problems []string
	var unmapped []string
	for _, d := range local.Departments {
		if d.WxDeptID > 0 {
			continue
		}
		unmapped = append(unmapped, d.Name)
	}
	if len(mappedDepartmentIDs(local)) == 0 {
		problems = append(problems, "没有已映射到企业微信的部门，成员无处可挂：先在部门映射里关联")
	}
	if len(unmapped) > 0 {
		sort.Strings(unmapped)
		problems = append(problems, "部门未映射到企业微信："+strings.Join(unmapped, "、"))
	}
	var ambiguous []string
	for _, d := range local.Departments {
		if d.Ambiguous {
			ambiguous = append(ambiguous, d.Name)
		}
	}
	if len(ambiguous) > 0 {
		sort.Strings(ambiguous)
		problems = append(problems, "部门对应了多个企业微信部门，无法确定推送位置："+strings.Join(ambiguous, "、"))
	}
	return problems
}

// outboundUserID is the WeCom userid of a local employee: the one it is linked to, else one derived from its employee
// number (WeCom allows letters, digits and _ - . up to 64 bytes).
func outboundUserID(local OutboundEmployee) string {
	if v := strings.TrimSpace(local.WeComUserID); v != "" {
		return v
	}
	var b strings.Builder
	for _, r := range strings.TrimSpace(local.EmployeeNo) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	id := b.String()
	if len(id) > 64 {
		id = id[:64]
	}
	return id
}

// departmentNames maps every mapped WeCom department of the given employees to its local name.
func departmentNames(locals []OutboundEmployee) map[string]string {
	names := make(map[string]string)
	for _, local := range locals {
		for _, d := range local.Departments {
			if d.WxDeptID > 0 {
				names[strconv.Itoa(d.WxDeptID)] = d.Name
			}
		}
	}
	return names
}

func mappedDepartmentIDs(local OutboundEmployee) []int {
	ids := make([]int, 0, len(local.Departments))
	for _, d := range local.Departments {
		if d.WxDeptID > 0 {
			ids = append(ids, d.WxDeptID)
		}
	}
	sort.Ints(ids)
	return ids
}

// mainDepartmentID is the primary department's WeCom id, else the first mapped one.
func mainDepartmentID(local OutboundEmployee) int {
	for _, d := range local.Departments {
		if d.Primary && d.WxDeptID > 0 {
			return d.WxDeptID
		}
	}
	if ids := mappedDepartmentIDs(local); len(ids) > 0 {
		return ids[0]
	}
	return 0
}

func localLeaderDepartmentIDs(local OutboundEmployee) []int {
	ids := make([]int, 0, len(local.Departments))
	for _, d := range local.Departments {
		if d.Leader && d.WxDeptID > 0 {
			ids = append(ids, d.WxDeptID)
		}
	}
	sort.Ints(ids)
	return ids
}

// leaderDepartmentIDs reads is_leader_in_dept, which WeCom aligns with department.
func leaderDepartmentIDs(member client.UserResponse) []int {
	ids := make([]int, 0, len(member.IsLeaderInDept))
	for i, flag := range member.IsLeaderInDept {
		if flag == 1 && i < len(member.Department) {
			ids = append(ids, member.Department[i])
		}
	}
	sort.Ints(ids)
	return ids
}

// markDuplicateUserIDs flags employees that would be pushed onto the same userid: WeCom accepts one member per userid,
// so the second one would silently take over the first. Both are reported.
func markDuplicateUserIDs(preview *OutboundPreview) {
	byUserID := make(map[string][]int, len(preview.Items))
	for i, item := range preview.Items {
		if item.WeComUserID == "" {
			continue
		}
		byUserID[item.WeComUserID] = append(byUserID[item.WeComUserID], i)
	}
	for userID, indexes := range byUserID {
		if len(indexes) < 2 {
			continue
		}
		for _, i := range indexes {
			wasClean := len(preview.Items[i].Problems) == 0
			preview.Items[i].Problems = append(preview.Items[i].Problems, "userid 与其他员工重复："+userID)
			if wasClean {
				preview.Summary.WithProblems++
			}
		}
	}
}

func sortOutboundItems(items []OutboundItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].EmployeeNo != items[j].EmployeeNo {
			return items[i].EmployeeNo < items[j].EmployeeNo
		}
		return items[i].EmployeeID < items[j].EmployeeID
	})
}

func sortedCopy(ids []int) []int {
	out := append([]int(nil), ids...)
	sort.Ints(out)
	return out
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func joinInts(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprint(id)
	}
	return strings.Join(parts, ",")
}

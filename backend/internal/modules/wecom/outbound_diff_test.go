package wecom

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

func member(userID, name string, dept ...int) client.UserResponse {
	return client.UserResponse{UserID: userID, Name: name, Department: dept, MainDepartment: dept[0], Status: 1}
}

func activeLocal(no, name string, depts ...OutboundDepartment) OutboundEmployee {
	return OutboundEmployee{ID: 1, EmployeeNo: no, Name: name, Status: "active", Departments: depts}
}

func dept(id, wxID int, primary bool) OutboundDepartment {
	return OutboundDepartment{ID: id, Name: "部门" + string(rune('0'+id)), WxDeptID: wxID, Primary: primary}
}

func TestBuildOutboundPreviewCreatesAnUnlinkedEmployee(t *testing.T) {
	local := activeLocal("DGT001", "张三", dept(1, 7, true), dept(2, 9, false))

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{member("other", "别人", 7)})

	if preview.Summary.Create != 1 || len(preview.Items) != 1 {
		t.Fatalf("summary = %+v, items = %+v", preview.Summary, preview.Items)
	}
	item := preview.Items[0]
	if item.Action != OutboundCreate || item.WeComUserID != "DGT001" {
		t.Errorf("item = %+v, want create with the employee number as userid", item)
	}
	if !equalInts(item.DepartmentIDs, []int{7, 9}) || item.MainDepartment != 7 {
		t.Errorf("departments = %v main = %d, want [7 9] and 7", item.DepartmentIDs, item.MainDepartment)
	}
	if len(item.Changes) != 0 || len(item.Problems) != 0 {
		t.Errorf("changes = %v problems = %v, want none", item.Changes, item.Problems)
	}
}

func TestBuildOutboundPreviewListsTheFieldsThatDiffer(t *testing.T) {
	local := activeLocal("DGT002", "李四", dept(1, 7, true))
	local.Phone = "13800000000"
	local.Position = "工程师"
	local.Gender = "female"
	m := member("DGT002", "李四四", 7)
	m.Position = "工程师"
	m.Gender = "2"

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{m})

	if preview.Summary.Update != 1 {
		t.Fatalf("summary = %+v, want one update", preview.Summary)
	}
	changes := preview.Items[0].Changes
	fields := make([]string, len(changes))
	for i, c := range changes {
		fields[i] = c.Field
	}
	// Gender matches (2 = female); position matches (trimmed); phone is empty in WeCom and is written.
	if want := []string{"name", "phone"}; strings.Join(fields, ",") != strings.Join(want, ",") {
		t.Errorf("fields = %v, want %v", fields, want)
	}
	for _, c := range changes {
		if c.Field == "phone" && (c.From != "" || c.To != "13800000000") {
			t.Errorf("phone change = %+v", c)
		}
	}
}

// The four fields WeCom no longer returns cannot be verified by a read. Once the local values match what was pushed,
// they are left out; a real edit hashes differently and is proposed again.
func TestBuildOutboundPreviewLeavesOutWriteOnlyFieldsAlreadyPushed(t *testing.T) {
	local := activeLocal("DGT016", "褚二", dept(1, 7, true))
	local.Phone = "13800000000"
	local.Email = "c@corp.com"
	local.Gender = "male"
	local.PushedFingerprint = writeOnlyFingerprint(local)
	m := member("DGT016", "褚二", 7)

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{m})
	if len(preview.Items) != 0 || preview.Summary.Unchanged != 1 {
		t.Fatalf("summary = %+v items = %+v, want the pushed fields left out", preview.Summary, preview.Items)
	}

	local.Phone = "13900000000" // the local record changed since the last push
	preview = buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{m})
	if len(preview.Items) != 1 {
		t.Fatalf("items = %+v, want the changed phone proposed", preview.Items)
	}
	// The fingerprint says the set changed, not which member of it changed, so the whole write-only set is sent again
	// (the values are the same for the unchanged ones, so writing them is a no-op).
	fields := map[string]string{}
	for _, c := range preview.Items[0].Changes {
		fields[c.Field] = c.To
	}
	if fields["phone"] != "13900000000" || fields["email"] != "c@corp.com" || fields["gender"] != "male" {
		t.Errorf("changes = %+v, want the write-only set with the new phone", preview.Items[0].Changes)
	}
}

func TestBuildOutboundPreviewLeavesAnIdenticalEmployeeAlone(t *testing.T) {
	local := activeLocal("DGT003", "王五", dept(1, 7, true))
	m := member("DGT003", "王五", 7)

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{m})

	if preview.Summary.Unchanged != 1 || len(preview.Items) != 0 {
		t.Fatalf("summary = %+v items = %+v, want unchanged with no item", preview.Summary, preview.Items)
	}
}

func TestBuildOutboundPreviewReportsDepartmentsChanges(t *testing.T) {
	local := activeLocal("DGT004", "赵六", dept(1, 7, false), dept(2, 9, true))
	local.Departments[0].Leader = true
	m := member("DGT004", "赵六", 7)
	m.IsLeaderInDept = []int{0}

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{m})

	got := map[string]string{}
	for _, c := range preview.Items[0].Changes {
		got[c.Field] = c.From + "->" + c.To
	}
	if got["department"] != "7->7,9" {
		t.Errorf("department change = %q", got["department"])
	}
	if got["main_department"] != "7->9" {
		t.Errorf("main_department change = %q", got["main_department"])
	}
	if got["is_leader_in_dept"] != "->7" {
		t.Errorf("leader change = %q", got["is_leader_in_dept"])
	}
}

func TestBuildOutboundPreviewArchivesSomeoneWhoLeft(t *testing.T) {
	left := activeLocal("DGT005", "孙七", dept(1, 7, true))
	left.Status = "resigned"
	left.WeComUserID = "wx-sunqi"

	preview := buildOutboundPreview([]OutboundEmployee{left}, []client.UserResponse{member("wx-sunqi", "孙七", 7)})

	if preview.Summary.Archive != 1 || preview.Items[0].Action != OutboundArchive {
		t.Fatalf("summary = %+v items = %+v", preview.Summary, preview.Items)
	}
	if len(preview.Items[0].Problems) == 0 || !strings.Contains(preview.Items[0].Problems[0], "归档") {
		t.Errorf("problems = %v, want the archive decision spelled out", preview.Items[0].Problems)
	}
}

func TestBuildOutboundPreviewSkipsSomeoneAlreadyGoneFromWeCom(t *testing.T) {
	left := activeLocal("DGT006", "周八", dept(1, 7, true))
	left.Status = "resigned"

	preview := buildOutboundPreview([]OutboundEmployee{left}, []client.UserResponse{member("other", "别人", 7)})

	if len(preview.Items) != 0 || preview.Summary.Unchanged != 1 {
		t.Fatalf("summary = %+v items = %+v, want nothing to do", preview.Summary, preview.Items)
	}
}

func TestBuildOutboundPreviewSkipsPendingEmployees(t *testing.T) {
	pending := activeLocal("DGT007", "吴九", dept(1, 7, true))
	pending.Status = "pending"

	preview := buildOutboundPreview([]OutboundEmployee{pending}, []client.UserResponse{member("other", "别人", 7)})

	if len(preview.Items) != 0 || preview.Summary.LocalEmployees != 0 {
		t.Fatalf("summary = %+v items = %+v, want a pending employee left out entirely", preview.Summary, preview.Items)
	}
}

func TestBuildOutboundPreviewReportsUnmappedDepartments(t *testing.T) {
	local := activeLocal("DGT008", "郑十", dept(1, 0, true), dept(2, 5, false))

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{member("other", "别人", 5)})

	problems := strings.Join(preview.Items[0].Problems, "|")
	if !strings.Contains(problems, "部门未映射到企业微信") || preview.Summary.WithProblems != 1 {
		t.Fatalf("problems = %q summary = %+v", problems, preview.Summary)
	}
	if !equalInts(preview.Items[0].DepartmentIDs, []int{5}) {
		t.Errorf("departments = %v, want only the mapped one", preview.Items[0].DepartmentIDs)
	}
}

func TestBuildOutboundPreviewReportsADepartmentMappedTwice(t *testing.T) {
	local := activeLocal("DGT014", "陈一", OutboundDepartment{ID: 1, Name: "研发", Ambiguous: true, Primary: true})

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{member("other", "别人", 5)})

	problems := strings.Join(preview.Items[0].Problems, "|")
	if !strings.Contains(problems, "对应了多个企业微信部门") {
		t.Fatalf("problems = %v", preview.Items[0].Problems)
	}
	if len(preview.Items[0].DepartmentIDs) != 0 {
		t.Errorf("departments = %v, want the ambiguous one left out", preview.Items[0].DepartmentIDs)
	}
}

func TestBuildOutboundPreviewReportsAnEmployeeWithoutAnyDepartment(t *testing.T) {
	local := activeLocal("DGT009", "无人")

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{member("other", "别人", 5)})

	if !strings.Contains(strings.Join(preview.Items[0].Problems, "|"), "没有已映射到企业微信的部门") {
		t.Fatalf("problems = %v", preview.Items[0].Problems)
	}
}

func TestBuildOutboundPreviewDerivesAValidUserID(t *testing.T) {
	tests := map[string]string{
		"DGT001":      "DGT001",
		"  DGT 002 ":  "DGT_002",
		"张三":          "__",
		"a/b@c.d-e_f": "a_b_c.d-e_f",
	}
	for no, want := range tests {
		if got := outboundUserID(OutboundEmployee{EmployeeNo: no}); got != want {
			t.Errorf("userID(%q) = %q, want %q", no, got, want)
		}
	}
	long := strings.Repeat("a", 80)
	if got := outboundUserID(OutboundEmployee{EmployeeNo: long}); len(got) != 64 {
		t.Errorf("long userid = %d bytes, want 64", len(got))
	}
}

func TestBuildOutboundPreviewFlagsADuplicateUserID(t *testing.T) {
	first := activeLocal("DGT010", "甲", dept(1, 7, true))
	second := activeLocal("DGT011", "乙", dept(1, 7, true))
	second.WeComUserID = "DGT010" // the pair would be pushed onto one WeCom member

	preview := buildOutboundPreview([]OutboundEmployee{first, second}, []client.UserResponse{member("other", "别人", 7)})

	if len(preview.Items) != 2 {
		t.Fatalf("items = %+v, want both employees", preview.Items)
	}
	for _, item := range preview.Items {
		if !strings.Contains(strings.Join(item.Problems, "|"), "userid 与其他员工重复") {
			t.Errorf("%s: problems = %v", item.EmployeeNo, item.Problems)
		}
	}
}

func TestBuildOutboundPreviewWarnsAboutAWeComStatusAnUpdateCannotFix(t *testing.T) {
	local := activeLocal("DGT012", "钱一", dept(1, 7, true))
	m := member("DGT012", "钱一", 7)
	m.Status = 5

	preview := buildOutboundPreview([]OutboundEmployee{local}, []client.UserResponse{m})

	if preview.Summary.Update != 1 {
		t.Fatalf("summary = %+v, want an update row to carry the warning", preview.Summary)
	}
	if !strings.Contains(strings.Join(preview.Items[0].Problems, "|"), "已退出企业") {
		t.Errorf("problems = %v", preview.Items[0].Problems)
	}
}

func TestBuildOutboundPreviewCountsMembersWithoutAnEmployee(t *testing.T) {
	local := activeLocal("DGT013", "冯二", dept(1, 7, true))

	preview := buildOutboundPreview([]OutboundEmployee{local},
		[]client.UserResponse{member("DGT013", "冯二", 7), member("wx-only", "只在企业微信", 7)})

	if preview.Summary.WeComOnly != 1 || preview.Summary.WeComMembers != 2 {
		t.Errorf("summary = %+v, want one WeCom-only member", preview.Summary)
	}
}

func TestBuildOutboundPreviewSortsByEmployeeNumber(t *testing.T) {
	b := activeLocal("B001", "乙", dept(1, 7, true))
	a := activeLocal("A001", "甲", dept(1, 7, true))
	a.ID, b.ID = 2, 1

	preview := buildOutboundPreview([]OutboundEmployee{b, a}, []client.UserResponse{member("other", "别人", 7)})

	if preview.Items[0].EmployeeNo != "A001" || preview.Items[1].EmployeeNo != "B001" {
		t.Errorf("order = %s, %s", preview.Items[0].EmployeeNo, preview.Items[1].EmployeeNo)
	}
}

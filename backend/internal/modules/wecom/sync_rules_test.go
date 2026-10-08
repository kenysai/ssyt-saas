package wecom

import (
	"reflect"
	"testing"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

func TestDiffersIgnoresEmptyWeComValues(t *testing.T) {
	tests := []struct {
		name, proposed, local string
		want                  bool
	}{
		{"WeCom sends nothing, local has a value", "", "13800001111", false},
		{"WeCom sends nothing, local is empty", "", "", false},
		{"WeCom whitespace only", "   ", "x", false},
		{"same value", "a@b.c", "a@b.c", false},
		{"same value, padded", " a@b.c ", "a@b.c", false},
		{"different non-empty value", "new@b.c", "old@b.c", true},
		{"local empty, WeCom has a value", "a@b.c", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := differs(tt.proposed, tt.local); got != tt.want {
				t.Errorf("differs(%q, %q) = %v, want %v", tt.proposed, tt.local, got, tt.want)
			}
		})
	}
}

// The case that motivated the rules: a member WeCom returns with everything
// optional empty must produce no difference against a fully filled local record.
func TestDiffEmployeeDoesNotFlagEmptyWeComFields(t *testing.T) {
	local := `{"name":"侯鑫","email":"hx@corp.com","phone":"13800001111","position":"Engineer","english_name":"Hou","alias":"hx","gender":"male","main_department_id":56,"wecom_status":1,"hide_mobile":false}`
	user := client.UserResponse{UserID: "lumen", Name: "侯鑫", MainDepartment: 56, Status: 1}

	if got := diffEmployee(user, local, false); len(got) != 0 {
		t.Fatalf("diff = %v, want none: empty WeCom values must not count as changes", got)
	}
}

func TestDiffEmployeeFlagsDifferentNonEmptyValuesOnly(t *testing.T) {
	local := `{"name":"侯鑫","email":"old@corp.com","phone":"13800001111","position":"","main_department_id":56,"wecom_status":1}`
	user := client.UserResponse{
		UserID: "lumen", Name: "侯鑫", MainDepartment: 56, Status: 1,
		Email:    "new@corp.com", // differs -> needs confirmation
		Mobile:   "",             // empty -> ignored
		Position: "Engineer",     // local empty, WeCom has it -> fill, needs confirmation
	}
	got := diffEmployee(user, local, false)
	want := []string{"email", "position"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("diff = %v, want %v", got, want)
	}
}

func TestDiffEmployeeStillFollowsWeComForNameAndStatus(t *testing.T) {
	local := `{"name":"Old Name","main_department_id":1,"wecom_status":1}`
	user := client.UserResponse{UserID: "u", Name: "New Name", MainDepartment: 2, Status: 2}
	got := diffEmployee(user, local, false)
	want := []string{"name", "main_department_id", "wecom_status"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("diff = %v, want %v", got, want)
	}
}

func TestLeaderDepartments(t *testing.T) {
	tests := []struct {
		name         string
		depts, leads []int
		want         []int
	}{
		{"leads the second only", []int{3, 5}, []int{0, 1}, []int{5}},
		{"leads both", []int{3, 5}, []int{1, 1}, []int{3, 5}},
		{"leads none", []int{3, 5}, []int{0, 0}, []int{}},
		{"field missing", []int{3, 5}, nil, []int{}},
		{"shorter than departments", []int{3, 5, 7}, []int{1}, []int{3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := leaderDepartments(tt.depts, tt.leads); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func wx(id, parent int, name string) client.Department {
	return client.Department{ID: id, ParentID: parent, Name: name}
}

func TestPlanDepartmentBindingsMatchesByNameAndParent(t *testing.T) {
	wecom := []client.Department{wx(1, 0, "公司"), wx(2, 1, "研发"), wx(3, 2, "后端"), wx(4, 1, "市场")}
	local := []localDepartment{
		{ID: 10, Name: "公司", ParentID: 0},
		{ID: 11, Name: "研发", ParentID: 10},
		{ID: 12, Name: "后端", ParentID: 11},
	}
	got := planDepartmentBindings(wecom, local)
	want := map[int]int{1: 10, 2: 11, 3: 12} // 市场 has no local counterpart -> created later
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %v, want %v", got, want)
	}
}

func TestPlanDepartmentBindingsDoesNotGuessWhenAmbiguous(t *testing.T) {
	wecom := []client.Department{wx(1, 0, "公司"), wx(2, 1, "研发")}
	local := []localDepartment{
		{ID: 10, Name: "公司", ParentID: 0},
		{ID: 11, Name: "研发", ParentID: 10},
		{ID: 12, Name: "研发", ParentID: 10}, // same name under the same parent
	}
	got := planDepartmentBindings(wecom, local)
	if _, bound := got[2]; bound {
		t.Errorf("plan = %v: an ambiguous name must not be bound", got)
	}
	if got[1] != 10 {
		t.Errorf("plan = %v: the unambiguous root should still bind", got)
	}
}

func TestPlanDepartmentBindingsRespectsTheParent(t *testing.T) {
	wecom := []client.Department{wx(1, 0, "公司"), wx(2, 1, "研发"), wx(3, 1, "市场"), wx(4, 3, "研发")}
	local := []localDepartment{
		{ID: 10, Name: "公司", ParentID: 0},
		{ID: 11, Name: "研发", ParentID: 10}, // under 公司
		{ID: 12, Name: "市场", ParentID: 10},
	}
	got := planDepartmentBindings(wecom, local)
	// WeCom 4 is 研发 under 市场, not under 公司: it must not take local 研发.
	if got[2] != 11 {
		t.Errorf("plan = %v, want WeCom 研发 under 公司 -> local 11", got)
	}
	if _, bound := got[4]; bound {
		t.Errorf("plan = %v: a same-named department under a different parent must not bind", got)
	}
}

func TestPlanDepartmentBindingsSkipsAlreadyLinkedAndNeverReuses(t *testing.T) {
	wecom := []client.Department{wx(1, 0, "公司"), wx(2, 1, "研发"), wx(5, 1, "研发")}
	local := []localDepartment{
		{ID: 10, Name: "公司", ParentID: 0, WxID: 1}, // already linked
		{ID: 11, Name: "研发", ParentID: 10},
	}
	got := planDepartmentBindings(wecom, local)
	if _, relinked := got[1]; relinked {
		t.Errorf("plan = %v: an already linked department must not be planned again", got)
	}
	bound := 0
	for _, id := range got {
		if id == 11 {
			bound++
		}
	}
	if bound != 1 {
		t.Errorf("plan = %v: local 研发 must be bound to exactly one WeCom department", got)
	}
}

func TestPlanDepartmentBindingsNeedsABoundParent(t *testing.T) {
	// The WeCom parent has no local counterpart, so its child must not bind to a
	// same-named local root even though the names agree.
	wecom := []client.Department{wx(1, 0, "总部"), wx(2, 1, "研发")}
	local := []localDepartment{{ID: 11, Name: "研发", ParentID: 0}}
	if got := planDepartmentBindings(wecom, local); len(got) != 0 {
		t.Errorf("plan = %v, want no bindings", got)
	}
}

// current_data stores numbers and booleans next to strings. decoding it into a
// map[string]string used to fail silently and leave later keys empty, which made
// every numeric field look different on every sync.
func TestDecodeCurrentDataKeepsAllFields(t *testing.T) {
	cur := decodeCurrent(`{"name":"侯鑫","email":"a@b.c","main_department_id":56,"wecom_status":1,"hide_mobile":false}`)
	for k, want := range map[string]string{"name": "侯鑫", "email": "a@b.c", "main_department_id": "56", "wecom_status": "1", "hide_mobile": "false"} {
		if cur[k] != want {
			t.Errorf("cur[%q] = %q, want %q", k, cur[k], want)
		}
	}
}

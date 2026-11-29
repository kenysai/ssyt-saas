package wecom

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

func TestCreateUserRequestCarriesTheLocalDetails(t *testing.T) {
	local := OutboundEmployee{
		ID: 1, EmployeeNo: "DGT001", Name: "张三", Phone: "13800000000", Email: "z@corp.com",
		Position: "工程师", Alias: "三哥", Telephone: "010-1234", Gender: "female",
		Departments: []OutboundDepartment{{ID: 1, Name: "研发", WxDeptID: 9}, {ID: 2, Name: "平台", WxDeptID: 7, Primary: true}},
	}

	req := createUserRequest(local)

	if req.UserID != "DGT001" || req.Name != "张三" || req.Mobile != "13800000000" || req.Email != "z@corp.com" {
		t.Errorf("request = %+v", req)
	}
	if req.Gender != 2 {
		t.Errorf("gender = %d, want 2 for female", req.Gender)
	}
	if !equalInts(req.Department, []int{7, 9}) || req.MainDepartment != 7 {
		t.Errorf("departments = %v main = %d, want [7 9] and 7 (the primary)", req.Department, req.MainDepartment)
	}
}

func TestUpdateUserRequestSendsOnlyChangedFields(t *testing.T) {
	local := OutboundEmployee{
		ID: 1, EmployeeNo: "DGT001", Name: "张三", Phone: "13800000000", Position: "工程师",
		Departments: []OutboundDepartment{{ID: 1, Name: "A", WxDeptID: 9, Leader: true}, {ID: 2, Name: "B", WxDeptID: 7}},
	}

	req := updateUserRequest(local, []OutboundChange{{Field: "name", From: "张三三", To: "张三"}})

	if req.UserID != "DGT001" || req.Name != "张三" {
		t.Errorf("request = %+v", req)
	}
	if req.Mobile != "" || req.Position != "" || len(req.Department) != 0 || req.Gender != 0 {
		t.Errorf("request carries fields that did not change: %+v", req)
	}
}

// WeCom aligns is_leader_in_dept with department, so both travel together and in the same order.
func TestUpdateUserRequestSendsAlignedDepartmentArrays(t *testing.T) {
	local := OutboundEmployee{
		ID: 1, EmployeeNo: "DGT001", Name: "张三",
		Departments: []OutboundDepartment{{ID: 1, Name: "A", WxDeptID: 9, Leader: true}, {ID: 2, Name: "B", WxDeptID: 7, Leader: false}},
	}

	req := updateUserRequest(local, []OutboundChange{{Field: "is_leader_in_dept", From: "", To: "9"}})

	if !equalInts(req.Department, []int{7, 9}) {
		t.Fatalf("departments = %v, want them sorted like the leader array", req.Department)
	}
	if !equalInts(req.IsLeaderInDept, []int{0, 1}) {
		t.Errorf("leaders = %v, want [0 1] aligned with [7 9]", req.IsLeaderInDept)
	}
	if req.MainDepartment != 7 {
		t.Errorf("main_department = %d, want 7 (the first mapped department)", req.MainDepartment)
	}
}

func TestGenderCode(t *testing.T) {
	for in, want := range map[string]int{"male": 1, "female": 2, "": 0, "其他": 0} {
		if got := genderCode(in); got != want {
			t.Errorf("genderCode(%q) = %d, want %d", in, got, want)
		}
	}
}

// A WeCom refusal is turned into a hint the operator can act on, without the raw code in the response text.
func TestDescribeOutboundErrorHidesTheCode(t *testing.T) {
	err := &client.APIError{Code: 60004, Msg: "userid existed"}
	msg := describeOutboundError(err)
	if !strings.Contains(msg, "已存在该 userid") {
		t.Errorf("message = %q", msg)
	}
	if strings.Contains(msg, "60004") {
		t.Errorf("message leaks the WeCom code: %q", msg)
	}
}

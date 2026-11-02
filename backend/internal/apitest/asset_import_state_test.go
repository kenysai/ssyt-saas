//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The spreadsheet import carries who holds an asset (an employee, or someone outside the employee table) and in
// which state it is, so a full inventory can be loaded in one call.
func TestAssetImportStateAndHolder(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "BU-Asset", 0)
	emp := env.Employee(t, "使用人甲", dept)
	var empNo string
	_ = env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id=$1`, emp).Scan(&empNo)

	r := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"rows": []map[string]any{
			{"asset_no": "FA-S-001", "name": "ThinkPad T14", "asset_type": "laptop", "department_name": "BU-Asset", "assignee_employee_no": empNo},
			{"asset_no": "FA-S-002", "name": "Dell U2720", "asset_type": "monitor", "assignee_name": "使用人甲"},
			{"asset_no": "FA-S-003", "name": "Didi MacBook", "asset_type": "laptop", "ownership": "didi", "holder_name": "张三（供应商）"},
			{"asset_no": "FA-S-004", "name": "旧主机", "asset_type": "desktop", "status": "pending_retire"},
			{"asset_no": "FA-S-005", "name": "旧手机", "asset_type": "phone", "status": "retired", "ownership": "didi"},
			{"asset_no": "FA-S-006", "name": "备用显示器", "asset_type": "monitor"},
			{"asset_no": "FA-S-007", "name": "微波炉", "asset_type": "other", "quantity": 2},
		},
	})
	want(t, r, 200)
	if res := r.Map(t); int(res["created"].(float64)) != 7 || int(res["errors"].(float64)) != 0 {
		t.Fatalf("import: %v", res)
	}

	check := func(assetNo, where string) {
		t.Helper()
		if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE asset_no=$1 AND deleted_at IS NULL AND `+where, assetNo); n != 1 {
			t.Fatalf("%s: want %s", assetNo, where)
		}
	}
	check("FA-S-001", `status='assigned' AND assigned_to=`+itoa(emp)+` AND holder_name IS NULL AND department_id=`+itoa(dept))
	check("FA-S-002", `status='assigned' AND assigned_to=`+itoa(emp))
	check("FA-S-003", `status='assigned' AND assigned_to IS NULL AND holder_name='张三（供应商）' AND ownership='didi'`)
	check("FA-S-004", `status='pending_retire' AND ownership='company'`)
	check("FA-S-005", `status='retired' AND ownership='didi'`)
	check("FA-S-006", `status='in_stock' AND assigned_to IS NULL`)
	check("FA-S-007", `quantity=2`)

	// the history says how each asset got where it is
	events := func(assetNo, evtType string) int {
		return env.QueryInt(t, `SELECT count(*) FROM asset_lifecycle_events ev JOIN assets a ON a.id=ev.asset_id
			WHERE a.asset_no=$1 AND ev.event_type=$2`, assetNo, evtType)
	}
	if n := events("FA-S-001", "assign"); n != 1 {
		t.Fatalf("FA-S-001 assign events: %d", n)
	}
	if n := events("FA-S-003", "assign"); n != 1 {
		t.Fatalf("FA-S-003 assign events: %d", n)
	}
	if n := events("FA-S-004", "retire_request"); n != 1 {
		t.Fatalf("FA-S-004 retire_request events: %d", n)
	}
	if n := events("FA-S-005", "outbound"); n != 1 {
		t.Fatalf("FA-S-005 outbound events: %d", n)
	}
	if n := events("FA-S-006", "assign"); n != 0 {
		t.Fatalf("FA-S-006 assign events: %d", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assets a JOIN asset_lifecycle_events ev ON ev.asset_id=a.id
		WHERE a.asset_no='FA-S-003' AND ev.employee_id IS NOT NULL`); n != 0 {
		t.Fatalf("an external holder must not be an employee id, got %d events", n)
	}

	// re-importing the same file changes nothing and adds no event
	before := env.QueryInt(t, `SELECT count(*) FROM asset_lifecycle_events`)
	r2 := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"overwrite": true,
		"rows": []map[string]any{
			{"asset_no": "FA-S-003", "name": "Didi MacBook", "asset_type": "laptop", "ownership": "didi", "holder_name": "张三（供应商）"},
			{"asset_no": "FA-S-004", "name": "旧主机", "asset_type": "desktop", "status": "pending_retire"},
		},
	})
	want(t, r2, 200)
	if res := r2.Map(t); int(res["updated"].(float64)) != 2 {
		t.Fatalf("re-import: %v", res)
	}
	if after := env.QueryInt(t, `SELECT count(*) FROM asset_lifecycle_events`); after != before {
		t.Fatalf("re-import added %d events", after-before)
	}

	// a row without a status keeps the state it already had
	r3 := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"overwrite": true,
		"rows":      []map[string]any{{"asset_no": "FA-S-004", "name": "旧主机（改名）", "asset_type": "desktop"}},
	})
	want(t, r3, 200)
	check("FA-S-004", `status='pending_retire' AND name='旧主机（改名）'`)
}

func TestAssetImportRejectsBadHolderState(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "BU-Asset", 0)
	env.Employee(t, "重名甲", dept)
	env.Employee(t, "重名甲", dept)

	r := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"rows": []map[string]any{
			{"asset_no": "FA-E-001", "name": "甲", "asset_type": "laptop", "status": "assigned"},
			{"asset_no": "FA-E-002", "name": "乙", "asset_type": "laptop", "status": "in_stock", "holder_name": "张三"},
			{"asset_no": "FA-E-003", "name": "丙", "asset_type": "laptop", "assignee_name": "查无此人"},
			{"asset_no": "FA-E-004", "name": "丁", "asset_type": "laptop", "ownership": "mine"},
			{"asset_no": "FA-E-005", "name": "戊", "asset_type": "laptop", "status": "lost"},
			{"asset_no": "FA-E-006", "name": "己", "asset_type": "laptop", "assignee_name": "重名甲"},
			{"asset_no": "FA-E-007", "name": "庚", "asset_type": "laptop", "assignee_employee_no": "NOPE-1"},
		},
	})
	want(t, r, 200)
	res := r.Map(t)
	if int(res["errors"].(float64)) != 7 || int(res["created"].(float64)) != 0 {
		t.Fatalf("import: %v", res)
	}
	rows := res["rows"].([]any)
	cases := []struct{ code, message string }{
		{"ASSET_ASSIGNEE_REQUIRED", "在用资产需要填写使用人或外部持有人"},
		{"ASSET_HOLDER_NEEDS_ASSIGNED", "只有在用资产可以填写使用人或外部持有人"},
		{"ASSET_REFERENCE_NOT_FOUND", "所选的assignee_name不存在"},
		{"ASSET_OWNERSHIP_INVALID", "归属只能是 company、didi、client 或 supplier"},
		{"ASSET_STATUS_INVALID", "资产状态不正确"},
		{"ASSET_ASSIGNEE_AMBIGUOUS", "使用人「重名甲」对应多名员工，请改用员工编号"},
		{"ASSET_REFERENCE_NOT_FOUND", "所选的assignee_employee_no不存在"},
	}
	for i, c := range cases {
		wantRow(t, rows[i], c.code, c.message, nil)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assets`); n != 0 {
		t.Fatalf("failed rows stored %d assets", n)
	}
}

// A department name must be a BU: leaf names repeat across the tree.
func TestAssetImportDepartmentIsTheBU(t *testing.T) {
	env := testutil.New(t)
	bu := env.Department(t, "BU-Import", 0)
	other := env.Department(t, "BU-Other", 0)
	env.Department(t, "Team-后端", bu)
	env.Department(t, "Team-后端", other)

	r := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"rows": []map[string]any{
			{"asset_no": "FA-D-001", "name": "笔记本", "asset_type": "laptop", "department_name": "Team-后端"},
			{"asset_no": "FA-D-002", "name": "笔记本", "asset_type": "laptop", "department_name": "BU-Import"},
			{"asset_no": "FA-D-003", "name": "笔记本", "asset_type": "laptop", "department_name": "没有的部门"},
		},
	})
	want(t, r, 200)
	rows := r.Map(t)["rows"].([]any)
	wantRow(t, rows[0], "ASSET_DEPARTMENT_AMBIGUOUS", "部门名称「Team-后端」对应多个部门，请填写 BU 名称", map[string]any{"name": "Team-后端"})
	wantRow(t, rows[2], "ASSET_REFERENCE_NOT_FOUND", "所选的department_id不存在", nil)
	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE asset_no='FA-D-002' AND department_id=$1`, bu); n != 1 {
		t.Fatalf("BU-Import row: %d", n)
	}
}

func TestAssetStatsCountOurAssetsOnly(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "BU-Asset", 0)
	emp := env.Employee(t, "使用人甲", dept)
	var empNo string
	_ = env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id=$1`, emp).Scan(&empNo)

	r := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"rows": []map[string]any{
			{"asset_no": "FA-C-001", "name": "在库笔记本", "asset_type": "laptop"},
			{"asset_no": "FA-C-002", "name": "在用笔记本", "asset_type": "laptop", "assignee_employee_no": empNo},
			{"asset_no": "FA-C-003", "name": "滴滴笔记本", "asset_type": "laptop", "ownership": "didi", "assignee_employee_no": empNo},
			{"asset_no": "FA-C-004", "name": "客户 POS", "asset_type": "peripheral", "ownership": "client", "holder_name": "门店"},
		},
	})
	want(t, r, 200)
	if res := r.Map(t); int(res["errors"].(float64)) != 0 {
		t.Fatalf("import: %v", res)
	}

	stats := func(query string) map[string]any {
		t.Helper()
		res := env.Do(t, testutil.Admin, "GET", "/api/assets/stats"+query, nil)
		want(t, res, 200)
		return res.Map(t)
	}
	mine := stats("")
	if mine["in_stock"].(float64) != 1 || mine["assigned"].(float64) != 1 {
		t.Fatalf("company stats: %v", mine)
	}
	all := stats("?ownership=all")
	if all["in_stock"].(float64) != 1 || all["assigned"].(float64) != 3 {
		t.Fatalf("all stats: %v", all)
	}
	didi := stats("?ownership=didi")
	if didi["assigned"].(float64) != 1 || didi["in_stock"].(float64) != 0 {
		t.Fatalf("didi stats: %v", didi)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/assets/stats?ownership=mine", nil), 400)

	list := env.Do(t, testutil.Admin, "GET", "/api/assets?ownership=didi", nil)
	want(t, list, 200)
	if total := list.Map(t)["total"].(float64); total != 1 {
		t.Fatalf("didi list total: %v", total)
	}

	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE ownership='didi' AND assigned_to=$1`, emp); n != 1 {
		t.Fatalf("didi asset held by the employee: %d", n)
	}
}

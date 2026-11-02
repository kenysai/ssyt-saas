//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// An asset is not "stored somewhere" in free text: it sits at a workplace of the workplace table, chosen by id, named
// by the server, set by the import from a workplace name, and taken over from the assignee on an assign.
func TestAssetWorkplace(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	wuxi := env.Workplace(t, cid, "无锡-测试楼")
	xuzhou := env.Workplace(t, cid, "徐州-测试楼")
	dept := env.Department(t, "BU-Asset-Workplace", 0)
	empWith := env.Employee(t, "有职场", dept)
	env.Exec(t, `UPDATE employees SET workplace_id=$1 WHERE id=$2`, xuzhou, empWith)
	empWithout := env.Employee(t, "无职场", dept)

	// the workplace of an asset as the API shows it: 0 when it has none
	workplaceOf := func(id int) int {
		t.Helper()
		id64, _ := env.Do(t, testutil.Admin, "GET", "/api/assets/"+itoa(id), nil).Map(t)["workplace_id"].(float64)
		return int(id64)
	}

	// the workplace is stored by id and named by the server
	r := env.Do(t, testutil.Admin, "POST", "/api/assets", map[string]any{
		"name": "工作站", "asset_type": "desktop", "workplace_id": wuxi})
	want(t, r, 201)
	assetID := int(r.Map(t)["id"].(float64))
	created := env.Do(t, testutil.Admin, "GET", "/api/assets/"+itoa(assetID), nil).Map(t)
	if id, name := workplaceOf(assetID), created["workplace_name"]; id != wuxi || name != "无锡-测试楼" {
		t.Fatalf("created asset: workplace %d %v, want %d 无锡-测试楼", id, name, wuxi)
	}

	// assigning hands the asset over to the workplace of the employee who takes it
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(assetID)+"/assign", map[string]any{"employee_id": empWith}), 200)
	if id := workplaceOf(assetID); id != xuzhou {
		t.Fatalf("after assigning an employee of 徐州-测试楼: workplace %d, want %d", id, xuzhou)
	}

	// an employee without a workplace does not move the asset: a blank there says nothing about the asset
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(assetID)+"/unassign", map[string]any{"note": "归还"}), 200)
	if id := workplaceOf(assetID); id != xuzhou {
		t.Fatalf("after unassigning: workplace %d, want %d kept", id, xuzhou)
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(assetID)+"/assign", map[string]any{"employee_id": empWithout}), 200)
	if id := workplaceOf(assetID); id != xuzhou {
		t.Fatalf("after assigning an employee without a workplace: workplace %d, want %d kept", id, xuzhou)
	}

	// the form clears it: an update without a workplace leaves the asset with none
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/assets/"+itoa(assetID), map[string]any{
		"name": "工作站", "asset_type": "desktop"}), 200)
	if id, name := workplaceOf(assetID), env.Do(t, testutil.Admin, "GET", "/api/assets/"+itoa(assetID), nil).Map(t)["workplace_name"]; id != 0 || name != nil {
		t.Fatalf("after clearing: workplace %d %v, want none", id, name)
	}

	// the import names the workplace: a known name is resolved, an unknown one fails the row and stores nothing
	r = env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{"rows": []map[string]any{
		{"asset_no": "WP-001", "name": "显示器", "asset_type": "monitor", "workplace_name": "无锡-测试楼"},
		{"asset_no": "WP-002", "name": "键盘", "asset_type": "peripheral", "workplace_name": "不存在的职场"},
	}})
	want(t, r, 200)
	var res struct {
		Created int `json:"created"`
		Errors  int `json:"errors"`
		Rows    []struct {
			Action       string         `json:"action"`
			ErrorCode    string         `json:"error_code"`
			ErrorDetails map[string]any `json:"error_details"`
		} `json:"rows"`
	}
	r.Decode(t, &res)
	if res.Created != 1 || res.Errors != 1 || res.Rows[1].ErrorCode != "ASSET_REFERENCE_NOT_FOUND" ||
		res.Rows[1].ErrorDetails["field"] != "workplace_id" {
		t.Fatalf("import: %v", res)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE asset_no='WP-001' AND workplace_id=`+itoa(wuxi)); n != 1 {
		t.Fatal("WP-001 was not created at 无锡-测试楼")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE asset_no='WP-002'`); n != 0 {
		t.Fatal("the row naming an unknown workplace stored an asset")
	}

	// an overwrite row that does not name a workplace keeps the one the asset has
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"overwrite": true,
		"rows":      []map[string]any{{"asset_no": "WP-001", "name": "显示器（改名）", "asset_type": "monitor"}}}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE asset_no='WP-001' AND name='显示器（改名）' AND workplace_id=`+itoa(wuxi)); n != 1 {
		t.Fatal("the overwrite dropped the workplace")
	}
}

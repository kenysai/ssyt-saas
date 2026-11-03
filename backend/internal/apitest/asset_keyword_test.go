//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The asset list keyword also finds an asset by the name of the employee who holds it.
func TestAssetKeywordMatchesHolderName(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "BU-Asset-Keyword", 0)
	holder := env.Employee(t, "检索持有人甲", dept)

	r := env.Do(t, testutil.Admin, "POST", "/api/assets", map[string]any{"name": "关键词设备", "asset_type": "laptop"})
	want(t, r, 201)
	id := int(r.Map(t)["id"].(float64))
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(id)+"/assign", map[string]any{"employee_id": holder}), 200)

	count := func(kw string) int {
		t.Helper()
		m := env.Do(t, testutil.Admin, "GET", "/api/assets?keyword="+kw, nil).Map(t)
		return int(m["total"].(float64))
	}
	if n := count("检索持有人"); n != 1 {
		t.Fatalf("keyword by holder name: %d assets, want 1", n)
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(id)+"/unassign", map[string]any{"note": "归还"}), 200)
	if n := count("检索持有人"); n != 0 {
		t.Fatalf("after unassign, keyword by former holder: %d assets, want 0", n)
	}
}

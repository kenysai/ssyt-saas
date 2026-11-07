//go:build integration

package apitest

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/testutil"
	"sync"
	"testing"
)

func TestCreatePermissionCannotOverwriteImports(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO roles(code,name,description,is_system,data_scope) VALUES ('integrity_creator','creator','',false,'all') ON CONFLICT(code) DO UPDATE SET description='',data_scope='all'`)
	env.Exec(t, `INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r,permissions p WHERE r.code='integrity_creator' AND p.code IN ('project:create','asset:create') ON CONFLICT DO NOTHING`)
	who := env.CreateUser(t, "integrity-creator", 0, "integrity_creator")
	for _, path := range []string{"/api/projects/import", "/api/assets/import"} {
		want(t, env.Do(t, who, "POST", path, map[string]any{"overwrite": true, "rows": []any{map[string]any{"name": "blocked"}}}), 403)
	}
}

func TestAssetDetailEnforcesDepartmentScope(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r,permissions p WHERE r.code='t_dept' AND p.code='asset:view' ON CONFLICT DO NOTHING`)
	r := env.Do(t, testutil.Admin, "POST", "/api/assets", map[string]any{"name": "Outside asset", "asset_type": "laptop"})
	want(t, r, 201)
	want(t, env.Do(t, testutil.User("t-dept-empty"), "GET", "/api/assets/"+itoa(idOf(r.Map(t))), nil), 404)
	list := env.Do(t, testutil.User("t-dept-empty"), "GET", "/api/assets", nil)
	want(t, list, 200)
	if list.Map(t)["total"].(float64) != 0 {
		t.Fatal("asset list leaked rows outside department scope")
	}
	stats := env.Do(t, testutil.User("t-dept-empty"), "GET", "/api/assets/stats", nil)
	want(t, stats, 200)
	if stats.Map(t)["in_stock"].(float64) != 0 {
		t.Fatal("asset statistics leaked rows outside department scope")
	}

}

func TestSettlementReversesRemovedHistoricalAssignment(t *testing.T) {
	f := newCloseFixture(t)
	employee := f.person(t, "撤销测试", f.teamA, "mid")
	project := f.projectIn(t, f.buB, "撤销项目")
	f.price(t, "mid", 10000)
	assignment := f.env.Assignment(t, employee, project, 100, "2026-01-01", "")

	f.close(t, "2026-11")
	f.env.Exec(t, `UPDATE project_assignments SET deleted_at=NOW() WHERE id=$1`, assignment)
	view := f.close(t, "2026-12")
	found := false
	for _, line := range view.Lines {
		if line.Kind == "adjustment" && line.EmployeeID == employee && line.Amount < 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing reversal: %+v", view)
	}
}

func TestSettlementPreservesOrganizationUntilExplicitCorrection(t *testing.T) {
	f := newCloseFixture(t)
	employee := f.person(t, "归属测试", f.teamA, "mid")
	project := f.projectIn(t, f.buB, "归属项目")
	f.price(t, "mid", 10000)
	f.env.Assignment(t, employee, project, 100, "2026-01-01", "")
	f.close(t, "2026-09")
	f.env.Exec(t, `UPDATE projects SET bu_id=$1 WHERE id=$2`, f.buA, project)
	view := f.close(t, "2026-10")
	for _, line := range view.Lines {
		if line.Kind == "adjustment" {
			t.Fatalf("ordinary BU move changed history: %+v", line)
		}
	}
	path := "/api/settlement/months/2026-09/context-correction"
	want(t, f.env.Do(t, f.leader, "POST", path, map[string]any{"reason": "历史归属录入错误"}), 403)
	want(t, f.env.Do(t, f.finance, "POST", path, map[string]any{"reason": ""}), 400)
	want(t, f.env.Do(t, f.finance, "POST", path, map[string]any{"reason": "历史归属录入错误"}), 204)
	view = f.close(t, "2026-11")
	found := false
	for _, line := range view.Lines {
		if line.Kind == "adjustment" && line.Amount < 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("explicit correction did not reverse historical charge")
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_context_corrections WHERE reason='历史归属录入错误'`); n != 1 {
		t.Fatalf("missing audit: %d", n)
	}
}

func TestSettlementLegacyCloseKeepsHistoryUntilCorrection(t *testing.T) {
	f := newCloseFixture(t)
	employee := f.person(t, "升级前历史", f.teamA, "mid")
	project := f.projectIn(t, f.buB, "旧关账项目")
	f.price(t, "mid", 10000)
	f.env.Assignment(t, employee, project, 100, "2026-01-01", "")
	f.close(t, "2026-09")
	// Simulate a close created before organization snapshots existed.
	f.env.Exec(t, `DELETE FROM settlement_context WHERE month='2026-09-01'`)
	f.env.Exec(t, `UPDATE projects SET bu_id=$1 WHERE id=$2`, f.buA, project)
	view := f.close(t, "2026-10")
	for _, line := range view.Lines {
		if line.Kind == "adjustment" {
			t.Fatalf("legacy history was inferred without a correction: %+v", line)
		}
	}
	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/months/2026-09/context-correction", map[string]any{"reason": "确认升级前历史归属"}), 204)
	view = f.close(t, "2026-11")
	for _, line := range view.Lines {
		if line.Kind == "adjustment" && line.Amount < 0 {
			return
		}
	}
	t.Fatal("explicit legacy correction did not generate an adjustment")
}

func TestPasskeyLoginBeginIsRateLimited(t *testing.T) {
	env := testutil.New(t)
	for i := 0; i < 30; i++ {
		want(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/begin", nil), 200)
	}
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/begin", nil), 429)
}

func TestReadinessChecksDependencies(t *testing.T) {
	env := testutil.New(t)
	want(t, env.Do(t, testutil.Anonymous, "GET", "/ready", nil), 200)
}

func TestLiveAccountAuthorityAndEffectiveDeparture(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "权限测试")
	env.CreateUser(t, "integrity-admin", emp, "admin")
	token, id, err := env.JWT.GenerateAccessToken("integrity-admin", emp, "权限测试", []string{"admin"})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.Sess.CreateSession(t.Context(), &auth.Session{UserID: "integrity-admin", TokenID: id}); err != nil {
		t.Fatal(err)
	}
	want(t, env.DoWithToken(t, token, "GET", "/api/users"), 200)
	env.Exec(t, `DELETE FROM user_roles WHERE user_id='integrity-admin'`)
	want(t, env.DoWithToken(t, token, "GET", "/api/users"), 401)
	env.Exec(t, `INSERT INTO user_roles(user_id,role_id) SELECT 'integrity-admin',id FROM roles WHERE code='admin'`)
	env.Exec(t, `UPDATE users SET status='inactive' WHERE id='integrity-admin'`)
	want(t, env.DoWithToken(t, token, "GET", "/api/auth/me"), 401)
	env.Exec(t, `UPDATE users SET status='active' WHERE id='integrity-admin'`)
	env.Exec(t, `UPDATE employees SET status='resigned',resign_date=business_today()+1 WHERE id=$1`, emp)
	want(t, env.DoWithToken(t, token, "GET", "/api/auth/me"), 200)
	env.Exec(t, `UPDATE employees SET resign_date=business_today() WHERE id=$1`, emp)
	want(t, env.DoWithToken(t, token, "GET", "/api/auth/me"), 401)
}

func TestAssetConcurrentAssignmentHasOneWinner(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "领用测试")
	r := env.Do(t, testutil.Admin, "POST", "/api/assets", map[string]any{"name": "并发资产", "asset_type": "laptop"})
	want(t, r, 201)
	id := idOf(r.Map(t))
	start := make(chan struct{})
	results := make(chan *testutil.Resp, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(id)+"/assign", map[string]any{"employee_id": emp})
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	wins := 0
	for r := range results {
		if r.Status == 200 {
			wins++
		} else {
			want(t, r, 400)
		}
	}
	if wins != 1 {
		t.Fatalf("winners=%d", wins)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM asset_lifecycle_events WHERE asset_id=$1 AND event_type='assign'`, id); n != 1 {
		t.Fatalf("assignment events=%d", n)
	}
}

func TestAssetEventFailureRollsBackState(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "回滚测试")
	r := env.Do(t, testutil.Admin, "POST", "/api/assets", map[string]any{"name": "回滚资产", "asset_type": "laptop"})
	want(t, r, 201)
	id := idOf(r.Map(t))
	env.Exec(t, `CREATE FUNCTION integrity_reject_event() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test event failure'; END $$`)
	env.Exec(t, `CREATE TRIGGER integrity_reject_event BEFORE INSERT ON asset_lifecycle_events FOR EACH ROW EXECUTE FUNCTION integrity_reject_event()`)
	t.Cleanup(func() {
		env.Exec(t, `DROP TRIGGER integrity_reject_event ON asset_lifecycle_events; DROP FUNCTION integrity_reject_event()`)
	})
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(id)+"/assign", map[string]any{"employee_id": emp}), 500)
	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE id=$1 AND status='in_stock' AND assigned_to IS NULL`, id); n != 1 {
		t.Fatal("failed event left a partial assignment")
	}
}

func TestInvoiceProjectLinkRequiresInvoiceAccessAndProjectScope(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "安全测试卖方", true)
	client := env.Client(t, "安全测试客户")
	outside := env.Project(t, client, "范围外项目", "INTEGRITY-OUT")
	inv := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-09-01"))
	path := "/api/invoices/" + itoa(idOf(inv)) + "/project"
	env.Exec(t, `INSERT INTO roles(code,name,description,data_scope) VALUES ('integrity_pm','pm','','department') ON CONFLICT(code) DO UPDATE SET description='',data_scope='department'`)
	env.Exec(t, `DELETE FROM role_permissions WHERE role_id=(SELECT id FROM roles WHERE code='integrity_pm')`)
	env.Exec(t, `INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r,permissions p WHERE r.code='integrity_pm' AND p.code='project:edit'`)
	who := env.CreateUser(t, "integrity-pm", 0, "integrity_pm")
	want(t, env.Do(t, who, "PUT", path, map[string]any{"project_id": outside}), 403)
	env.Exec(t, `INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r,permissions p WHERE r.code='integrity_pm' AND p.code='invoice:view'`)
	want(t, env.Do(t, who, "PUT", path, map[string]any{"project_id": outside}), 404)
	if n := env.QueryInt(t, `SELECT count(*) FROM invoices WHERE id=$1 AND project_id IS NULL`, idOf(inv)); n != 1 {
		t.Fatal("unauthorized link was written")
	}
}

func TestProjectStatusLogFailureRollsBackTransition(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "状态测试客户")
	id := env.Project(t, client, "状态测试项目", "STATE-TX")
	env.Exec(t, `UPDATE projects SET status='pending' WHERE id=$1`, id)
	env.Exec(t, `CREATE FUNCTION integrity_reject_status() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test status failure'; END $$`)
	env.Exec(t, `CREATE TRIGGER integrity_reject_status BEFORE INSERT ON project_status_logs FOR EACH ROW EXECUTE FUNCTION integrity_reject_status()`)
	t.Cleanup(func() {
		env.Exec(t, `DROP TRIGGER integrity_reject_status ON project_status_logs; DROP FUNCTION integrity_reject_status()`)
	})
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id)+"/status", map[string]any{"status": "active"}), 500)
	if n := env.QueryInt(t, `SELECT count(*) FROM projects WHERE id=$1 AND status='pending'`, id); n != 1 {
		t.Fatal("log failure left a partial state change")
	}
}

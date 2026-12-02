//go:build integration

package apitest

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/testutil"
)

// newSyncService wires an OrgSyncService to a fake WeCom API. users maps a
// department id to the JSON array served for /user/list.
func newSyncService(t *testing.T, env *testutil.Env, depts string, users map[string]string) *wecom.OrgSyncService {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"tok","expires_in":7200}`))
	})
	mux.HandleFunc("/department/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","department":` + depts + `}`))
	})
	mux.HandleFunc("/user/list", func(w http.ResponseWriter, r *http.Request) {
		list := users[r.URL.Query().Get("department_id")]
		if list == "" {
			list = "[]"
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","userlist":` + list + `}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := &client.Config{CorpID: "corp", Secret: "secret-" + t.Name(), APIBaseURL: srv.URL}
	c := client.NewClient(cfg, client.NewTokenManager(cfg, nil, zap.NewNop()), zap.NewNop())
	return wecom.NewOrgSyncService(c, env.Pool)
}

// Regression: a sync that gets no members from WeCom (e.g. the app's visible
// range is empty) used to report "completed" with 0 and unlink every employee.
func TestWeComSyncEmployeesFailsWhenWeComReturnsNoMembers(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "Linked Employee")
	env.Exec(t, `UPDATE employees SET wecom_userid = 'linked-user' WHERE id = $1`, emp)

	svc := newSyncService(t, env, `[{"id":1,"name":"Root","parentid":0}]`, nil)
	record, err := svc.SyncEmployees(t.Context(), "tester")

	if !errors.Is(err, wecom.ErrSyncNoMembers) {
		t.Fatalf("err = %v, want WECOM_SYNC_NO_MEMBERS (400)", err)
	}
	if record == nil || record.Status != "failed" {
		t.Fatalf("record = %+v, want status failed", record)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_records WHERE id = $1 AND status = 'failed' AND error_message IS NOT NULL`, record.ID); n != 1 {
		t.Errorf("failed sync record not persisted with its error message")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = 'linked-user'`, emp); n != 1 {
		t.Errorf("employee was unlinked by a sync that saw no members")
	}
}

func TestWeComSyncEmployeesFailsWhenWeComReturnsNoDepartments(t *testing.T) {
	env := testutil.New(t)
	svc := newSyncService(t, env, `[]`, nil)
	record, err := svc.SyncEmployees(t.Context(), "tester")

	if !errors.Is(err, wecom.ErrSyncNoDepartments) {
		t.Fatalf("err = %v, want WECOM_SYNC_NO_DEPARTMENTS (400)", err)
	}
	if record == nil || record.Status != "failed" {
		t.Fatalf("record = %+v, want status failed", record)
	}
}

func TestWeComSyncEmployeesStagesNewMembers(t *testing.T) {
	env := testutil.New(t)
	svc := newSyncService(t, env,
		`[{"id":1,"name":"Root","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"newbie","name":"Newbie","department":[1],"main_department":1,"status":1}]`})

	record, err := svc.SyncEmployees(t.Context(), "tester")
	if err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	if record.Status != "completed" || record.SuccessCount != 1 {
		t.Fatalf("record = %+v, want completed with 1 staged", record)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE entity_type = 'employee' AND wecom_id = 'newbie' AND change_type = 'create'`); n != 1 {
		t.Errorf("expected one staged create for the new member")
	}
}

// A permission failure from WeCom (48009 here) used to surface as a bare 500
// "internal server error". It is now a 400 with a message the operator can act
// on, the failed run is recorded, and the WeCom code does not reach the client.
func TestWeComSyncReportsAPermissionDenialFromWeCom(t *testing.T) {
	env := testutil.New(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"tok","expires_in":7200}`))
	})
	mux.HandleFunc("/department/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":48009,"errmsg":"api forbidden for contact assistant"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &client.Config{CorpID: "corp", Secret: "secret-" + t.Name(), APIBaseURL: srv.URL}
	c := client.NewClient(cfg, client.NewTokenManager(cfg, nil, zap.NewNop()), zap.NewNop())
	svc := wecom.NewOrgSyncService(c, env.Pool)

	for name, run := range map[string]func() (*wecom.OrgSyncRecord, error){
		"departments": func() (*wecom.OrgSyncRecord, error) { return svc.SyncDepartments(t.Context(), "tester") },
		"employees":   func() (*wecom.OrgSyncRecord, error) { return svc.SyncEmployees(t.Context(), "tester") },
	} {
		record, err := run()
		var appErr *apperrors.AppError
		if !errors.As(err, &appErr) || appErr.Code != "WECOM_ACCESS_DENIED" || appErr.HTTPStatus() != 400 {
			t.Fatalf("%s: err = %v, want 400 WECOM_ACCESS_DENIED", name, err)
		}
		if strings.Contains(appErr.Message, "48009") || strings.Contains(appErr.Message, "contact assistant") {
			t.Errorf("%s: client message leaks WeCom internals: %q", name, appErr.Message)
		}
		if record == nil || record.Status != "failed" || record.ErrorMessage == nil || !strings.Contains(*record.ErrorMessage, "48009") {
			t.Errorf("%s: the failed record should keep the WeCom code for the operator, got %+v", name, record)
		}
	}
}

// Anything that is not a WeCom permission denial stays an internal error.
func TestWeComSyncKeepsOtherWeComFailuresInternal(t *testing.T) {
	env := testutil.New(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"tok","expires_in":7200}`))
	})
	mux.HandleFunc("/department/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"system busy"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &client.Config{CorpID: "corp", Secret: "secret-" + t.Name(), APIBaseURL: srv.URL}
	c := client.NewClient(cfg, client.NewTokenManager(cfg, nil, zap.NewNop()), zap.NewNop())

	_, err := wecom.NewOrgSyncService(c, env.Pool).SyncDepartments(t.Context(), "tester")
	var appErr *apperrors.AppError
	if err == nil || errors.As(err, &appErr) {
		t.Errorf("err = %v, want a plain (internal) error for a non-permission WeCom failure", err)
	}
}

// ---- matching local records to WeCom and not blanking local data ----

// fakeDirectory serves a department tree and the members of each department.
func newDirectoryService(t *testing.T, env *testutil.Env, depts string, users map[string]string) *wecom.OrgSyncService {
	t.Helper()
	return newSyncService(t, env, depts, users)
}

// reviewer makes the mock admin ("dev_user") a real user so approvals can record who reviewed.
func reviewer(t *testing.T, env *testutil.Env) {
	t.Helper()
	env.CreateUser(t, "dev_user", 0)
}

func pendingFor(t *testing.T, env *testutil.Env, entity, wecomID string) (id int, changeType string, diff string, local int) {
	t.Helper()
	var l *int
	row := env.Pool.QueryRow(t.Context(),
		`SELECT id, change_type, array_to_string(diff_fields, ','), local_entity_id
		 FROM wecom_sync_pending_changes WHERE entity_type = $1 AND wecom_id = $2 ORDER BY id DESC LIMIT 1`, entity, wecomID)
	if err := row.Scan(&id, &changeType, &diff, &l); err != nil {
		t.Fatalf("no pending %s change for %s: %v", entity, wecomID, err)
	}
	if l != nil {
		local = *l
	}
	return
}

// Local departments were created by hand and have never been linked to WeCom. A
// sync must propose linking the ones that match by name and parent (not create
// duplicates), and linking must only happen once a reviewer approves.
func TestWeComSyncProposesLinkingLocalDepartmentsByNameAndParent(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	root := env.Department(t, "公司", 0)
	dev := env.Department(t, "研发", root)
	env.Department(t, "研发", root) // a second 研发 under the same parent: ambiguous, must not be linked
	be := env.Department(t, "后端", dev)

	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"公司","parentid":0},{"id":2,"name":"研发","parentid":1},{"id":3,"name":"后端","parentid":2},{"id":4,"name":"市场","parentid":1}]`, nil)
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncDepartments: %v", err)
	}

	// 公司 matches the single local root, 后端 matches under the *matched* parent chain only
	// when its parent resolved; 研发 is ambiguous so it is a plain create, which also means
	// 后端 (whose parent has no safe counterpart) is a create too.
	_, ct, diff, local := pendingFor(t, env, "department", "1")
	if ct != "conflict" || local != root || !strings.Contains(diff, "wx_dept_id") {
		t.Errorf("公司: change=%s local=%d diff=%q, want a conflict proposing to link local %d", ct, local, diff, root)
	}
	if _, ct, _, _ := pendingFor(t, env, "department", "2"); ct != "create" {
		t.Errorf("ambiguous 研发 must stay a create, got %s", ct)
	}
	if _, ct, _, _ := pendingFor(t, env, "department", "4"); ct != "create" {
		t.Errorf("市场 has no local counterpart and must be a create, got %s", ct)
	}
	_ = be

	// Nothing is linked until it is approved.
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE wx_dept_id IS NOT NULL`); n != 0 {
		t.Fatalf("%d departments were linked before any review", n)
	}

	id, _, _, _ := pendingFor(t, env, "department", "1")
	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil); resp.Status != 200 {
		t.Fatalf("approve = %s", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND wx_dept_id = 1`, root); n != 1 {
		t.Errorf("approving did not link the matched local department")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE deleted_at IS NULL`); n != 4 {
		t.Errorf("departments = %d, want the 4 local ones (approving a link must not create a duplicate)", n)
	}
}

// Approving a link must not steal a local department that another WeCom
// department linked in the meantime.
func TestWeComApprovingALinkRefusesAnAlreadyLinkedDepartment(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	root := env.Department(t, "公司", 0)
	svc := newDirectoryService(t, env, `[{"id":1,"name":"公司","parentid":0}]`, nil)
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncDepartments: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "department", "1")

	env.Exec(t, `UPDATE departments SET wx_dept_id = 99 WHERE id = $1`, root) // someone else got there first
	resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil)
	if resp.Status == 200 {
		t.Fatalf("approve = %s, want a refusal", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND wx_dept_id = 99`, root); n != 1 {
		t.Errorf("the existing link was overwritten")
	}
}

// 327 local employees have never been linked to WeCom and WeCom no longer sends
// emails to new apps. A member whose name matches exactly one local employee is
// proposed as that employee; the link is only made on approval.
func TestWeComSyncLinksEmployeesByUniqueName(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	hou := env.Employee(t, "侯鑫", dept)
	env.Exec(t, `UPDATE employees SET email = 'hx@corp.com', phone = '13800001111', position = '后端工程师' WHERE id = $1`, hou)
	env.Employee(t, "李雷", dept)
	env.Employee(t, "李雷", dept) // two local 李雷: ambiguous

	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[
			{"UserId":"lumen","name":"侯鑫","department":[1],"main_department":1,"status":1},
			{"UserId":"lilei","name":"李雷","department":[1],"main_department":1,"status":1},
			{"UserId":"newbie","name":"新人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}

	id, ct, diff, local := pendingFor(t, env, "employee", "lumen")
	if ct != "conflict" || local != hou {
		t.Fatalf("侯鑫: change=%s local=%d diff=%q, want a conflict against local %d", ct, local, diff, hou)
	}
	for _, f := range []string{"email", "phone", "position"} {
		if strings.Contains(diff, f) {
			t.Errorf("diff %q lists %s, but WeCom sent nothing for it, so it must not be a difference", diff, f)
		}
	}
	if _, ct, _, _ := pendingFor(t, env, "employee", "lilei"); ct != "create" {
		t.Errorf("an ambiguous name must stay a create, got %s", ct)
	}
	if _, ct, _, _ := pendingFor(t, env, "employee", "newbie"); ct != "create" {
		t.Errorf("an unknown name must be a create, got %s", ct)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE wecom_userid IS NOT NULL`); n != 0 {
		t.Fatalf("%d employees were linked before any review", n)
	}

	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil); resp.Status != 200 {
		t.Fatalf("approve = %s", resp)
	}
	var wx, email, phone, position string
	if err := env.Pool.QueryRow(t.Context(),
		`SELECT COALESCE(wecom_userid,''), COALESCE(email,''), COALESCE(phone,''), COALESCE(position,'') FROM employees WHERE id = $1`, hou,
	).Scan(&wx, &email, &phone, &position); err != nil {
		t.Fatal(err)
	}
	if wx != "lumen" {
		t.Errorf("wecom_userid = %q, want lumen", wx)
	}
	if email != "hx@corp.com" || phone != "13800001111" || position != "后端工程师" {
		t.Errorf("approving blanked local data: email=%q phone=%q position=%q (WeCom sent none of them)", email, phone, position)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE deleted_at IS NULL`); n != 3 {
		t.Errorf("employees = %d, want the 3 local ones (a link must not create a duplicate)", n)
	}
}

// A value WeCom does send that differs from the local one is a difference to
// review, and approving it overwrites; one it does not send never does.
func TestWeComSyncOverwritesOnlyWithAReviewedNonEmptyValue(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	emp := env.Employee(t, "王五", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wangwu', email = 'old@corp.com', phone = '13900000000', wecom_status = 1, main_department_id = 1 WHERE id = $1`, emp)

	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"wangwu","name":"王五","email":"new@corp.com","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, _, diff, _ := pendingFor(t, env, "employee", "wangwu")
	if diff != "email" {
		t.Fatalf("diff = %q, want only email (phone was not sent, so it is not a difference)", diff)
	}
	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil); resp.Status != 200 {
		t.Fatalf("approve = %s", resp)
	}
	var email, phone string
	if err := env.Pool.QueryRow(t.Context(), `SELECT email, phone FROM employees WHERE id = $1`, emp).Scan(&email, &phone); err != nil {
		t.Fatal(err)
	}
	if email != "new@corp.com" {
		t.Errorf("email = %q, want the reviewed WeCom value", email)
	}
	if phone != "13900000000" {
		t.Errorf("phone = %q, want the local value kept because WeCom sent none", phone)
	}
}

// Approving a member writes the departments WeCom listed, with WeCom's main department as the primary one. WeCom also
// sends is_leader_in_dept here; that flag is no longer recorded, because who leads a department is
// departments.leader_id, set by the department's own confirmation and not by each member's payload.
func TestWeComApprovalWritesTheMembersDepartments(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0},{"id":2,"name":"后端","parentid":1}]`,
		map[string]string{"1": `[{"UserId":"boss","name":"老板","department":[1,2],"is_leader_in_dept":[0,1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatal(err)
	}
	env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/approve-all-new", map[string]any{"sync_record_id": env.QueryInt(t, `SELECT max(id) FROM wecom_sync_records`)})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatal(err)
	}
	id, _, _, _ := pendingFor(t, env, "employee", "boss")
	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil); resp.Status != 200 {
		t.Fatalf("approve = %s", resp)
	}
	const ofBoss = `FROM employee_departments ed
		JOIN departments d ON d.id = ed.department_id
		JOIN employees e ON e.id = ed.employee_id WHERE e.name = '老板'`
	if n := env.QueryInt(t, `SELECT count(*) `+ofBoss); n != 2 {
		t.Errorf("the member is in %d departments, want both WeCom listed", n)
	}
	if wx := env.QueryInt(t, `SELECT d.wx_dept_id `+ofBoss+` AND ed.is_primary`); wx != 1 {
		t.Errorf("the primary department is WeCom's %d, want 1", wx)
	}
}

// ---- removals are proposals, never silent deletes ----

// WeCom stops listing a linked department and a linked employee (for example the
// app's visible range was narrowed). The sync used to soft-delete the department and
// unlink the employee on its own; it must only propose it.
func TestWeComSyncProposesRemovalsInsteadOfApplyingThem(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	keep := env.Department(t, "保留", 0)
	gone := env.Department(t, "已移除", 0)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 1 WHERE id = $1`, keep)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 2 WHERE id = $1`, gone)
	stay := env.Employee(t, "留下的人", keep)
	leaver := env.Employee(t, "不再列出的人", keep)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'stay' WHERE id = $1`, stay)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'leaver' WHERE id = $1`, leaver)

	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"保留","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"stay","name":"留下的人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncDepartments: %v", err)
	}
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}

	// Nothing changed yet.
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND deleted_at IS NULL`, gone); n != 1 {
		t.Fatalf("the department was removed by the sync itself")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = 'leaver'`, leaver); n != 1 {
		t.Fatalf("the employee was unlinked by the sync itself")
	}
	deptRemoval, ct, _, local := pendingFor(t, env, "department", "2")
	if ct != "remove" || local != gone {
		t.Fatalf("department proposal = %s local=%d, want a remove for local %d", ct, local, gone)
	}
	empRemoval, ct, _, local := pendingFor(t, env, "employee", "leaver")
	if ct != "remove" || local != leaver {
		t.Fatalf("employee proposal = %s local=%d, want a remove for local %d", ct, local, leaver)
	}

	// Approving applies exactly that: the department is soft-deleted, the employee is
	// unlinked but still exists, and nothing else is touched.
	for _, id := range []int{deptRemoval, empRemoval} {
		if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil); resp.Status != 200 {
			t.Fatalf("approve %d = %s", id, resp)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND deleted_at IS NOT NULL`, gone); n != 1 {
		t.Errorf("the approved removal did not remove the department")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND deleted_at IS NULL`, keep); n != 1 {
		t.Errorf("an unrelated department was removed")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND deleted_at IS NULL AND wecom_userid IS NULL`, leaver); n != 1 {
		t.Errorf("the approved unlink must clear wecom_userid and keep the employee")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = 'stay'`, stay); n != 1 {
		t.Errorf("an unrelated employee was unlinked")
	}
}

// A removal proposal that went stale (the employee was re-linked to someone else
// before anyone approved it) must not unlink whatever it points to now.
func TestWeComApprovingAStaleRemovalIsRefused(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 1 WHERE id = $1`, dept)
	emp := env.Employee(t, "某人", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'gone-user' WHERE id = $1`, emp)

	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"someone-else","name":"别人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "employee", "gone-user")

	env.Exec(t, `UPDATE employees SET wecom_userid = 'now-linked-elsewhere' WHERE id = $1`, emp)
	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil); resp.Status == 200 {
		t.Fatalf("approve = %s, want a refusal for a stale removal", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = 'now-linked-elsewhere'`, emp); n != 1 {
		t.Errorf("a stale removal changed the employee's current link")
	}
}

// ---- a new run replaces the queue instead of piling onto it ----

func TestWeComNewRunSupersedesOnlyUnreviewedProposals(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	depts := `[{"id":1,"name":"研发","parentid":0},{"id":2,"name":"市场","parentid":0}]`
	svc := newDirectoryService(t, env, depts, nil)

	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatal(err)
	}
	approved, _, _, _ := pendingFor(t, env, "department", "1")
	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(approved)+"/approve", nil); resp.Status != 200 {
		t.Fatalf("approve = %s", resp)
	}

	// The same WeCom answer a second and third time: the old copies must not pile up.
	for i := 0; i < 2; i++ {
		if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
			t.Fatal(err)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE entity_type='department' AND status='pending'`); n != 1 {
		t.Errorf("pending department proposals = %d, want 1 (only 市场 is still undecided)", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE status='superseded'`); n < 2 {
		t.Errorf("superseded = %d, want the replaced copies kept as history", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE id = $1 AND status='approved'`, approved); n != 1 {
		t.Errorf("a reviewed proposal was touched by a later run")
	}
	// The queue the page reads (pending) shows each department once.
	resp := env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/pending?status=pending&entity_type=department", nil)
	if resp.Status != 200 {
		t.Fatalf("list = %s", resp)
	}
	var list struct {
		Total int `json:"total"`
	}
	resp.Decode(t, &list)
	if list.Total != 1 {
		t.Errorf("queue total = %d, want 1", list.Total)
	}
}

// A run that fails must leave the last good proposals in place instead of emptying the queue.
func TestWeComFailedRunKeepsThePreviousQueue(t *testing.T) {
	env := testutil.New(t)
	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`, nil)
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatal(err)
	}

	empty := newDirectoryService(t, env, `[]`, nil)
	if _, err := empty.SyncDepartments(t.Context(), "tester"); err == nil {
		t.Fatalf("an empty answer from WeCom must fail the run")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE status='pending'`); n != 1 {
		t.Errorf("pending = %d, want the earlier proposal kept after a failed run", n)
	}
}

// A run that was cut off leaves its record "running" forever; the next run closes it.
func TestWeComNextRunClosesAnAbandonedRun(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO wecom_sync_records (sync_type, status, started_at) VALUES ('employee', 'running', NOW() - interval '1 hour')`)
	env.Exec(t, `INSERT INTO wecom_sync_records (sync_type, status, started_at) VALUES ('employee', 'running', NOW())`) // a live one

	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"a","name":"甲","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatal(err)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_records WHERE status='failed' AND error_message LIKE 'interrupted%'`); n != 1 {
		t.Errorf("abandoned runs closed = %d, want exactly the 1-hour-old one", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_records WHERE status='running'`); n != 1 {
		t.Errorf("a run that is still within its time must stay running, running = %d", n)
	}
}

// A member listed under several departments is one proposal, not one per department.
func TestWeComSyncStagesAMultiDepartmentMemberOnce(t *testing.T) {
	env := testutil.New(t)
	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0},{"id":2,"name":"后端","parentid":1}]`,
		map[string]string{
			"1": `[{"UserId":"both","name":"双部门","department":[1,2],"main_department":1,"status":1}]`,
			"2": `[{"UserId":"both","name":"双部门","department":[1,2],"main_department":1,"status":1}]`,
		})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatal(err)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE entity_type='employee' AND wecom_id='both'`); n != 1 {
		t.Errorf("proposals for the multi-department member = %d, want 1", n)
	}
}

// Regression: proposed_data and current_data reached the client as quoted JSON strings, so the review page could not
// read the member's name from them and showed the WeCom userid (letters) for every new member.
func TestWeComPendingChangesReturnDataAsObjects(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	svc := newSyncService(t, env,
		`[{"id":1,"name":"Root","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"ZhaoXuan","name":"赵旋","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}

	p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/pending?entity_type=employee", nil))
	if len(p.Items) != 1 {
		t.Fatalf("want one staged member, got %d", len(p.Items))
	}
	proposed, ok := p.Items[0]["proposed_data"].(map[string]any)
	if !ok {
		t.Fatalf("proposed_data = %#v, want a JSON object", p.Items[0]["proposed_data"])
	}
	if proposed["name"] != "赵旋" {
		t.Errorf("proposed_data.name = %v, want 赵旋", proposed["name"])
	}
}

// A review must not need the reviewer to have a `users` row: the development mock login has none, and the foreign key
// on reviewed_by used to turn the confirm into a 500. The reviewer's id is recorded as it is.
func TestWeComSyncApprovesWhenTheReviewerHasNoUsersRow(t *testing.T) {
	env := testutil.New(t)
	root := env.Department(t, "公司", 0)

	svc := newDirectoryService(t, env, `[{"id":1,"name":"公司","parentid":0}]`, nil)
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncDepartments: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "department", "1")
	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil); resp.Status != 200 {
		t.Fatalf("approve = %s, want 200", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE id = $1 AND status = 'approved' AND reviewed_by = 'dev_user'`, id); n != 1 {
		t.Errorf("the review must record the reviewer even without a users row")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND wx_dept_id = 1`, root); n != 1 {
		t.Errorf("approving did not link the matched local department")
	}
}

// A second successful run replaces the queue of the first instead of adding a second copy of every member: one row
// stays pending, the earlier proposal is retired.
func TestWeComSyncSecondRunKeepsOnePendingCopyPerMember(t *testing.T) {
	env := testutil.New(t)
	svc := newSyncService(t, env,
		`[{"id":1,"name":"Root","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"newbie","name":"Newbie","department":[1],"main_department":1,"status":1}]`})

	for run := 1; run <= 2; run++ {
		if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
			t.Fatalf("SyncEmployees run %d: %v", run, err)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE wecom_id = 'newbie' AND status = 'pending'`); n != 1 {
		t.Errorf("pending rows for the member = %d, want one", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE wecom_id = 'newbie' AND status = 'superseded'`); n != 1 {
		t.Errorf("superseded rows = %d, want the earlier run's copy", n)
	}
}

// A batch approval says what it could not apply. With no company marked as the WeCom source every create fails to
// write, so the response names the skipped change instead of reporting a clean success over a row that stays pending.
func TestWeComSyncApproveAllNewReportsWhatItSkipped(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	svc := newSyncService(t, env,
		`[{"id":1,"name":"Root","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"newbie","name":"Newbie","department":[1],"main_department":1,"status":1}]`})
	record, err := svc.SyncEmployees(t.Context(), "tester")
	if err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	env.Exec(t, `UPDATE companies SET is_wecom_synced = FALSE`)

	resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/approve-all-new", map[string]any{"sync_record_id": record.ID})
	if resp.Status != 200 {
		t.Fatalf("approve-all-new = %s", resp)
	}
	data := resp.Map(t)
	if applied, _ := data["applied"].(float64); applied != 0 {
		t.Errorf("applied = %v, want 0", data["applied"])
	}
	skipped, _ := data["skipped"].([]any)
	if len(skipped) != 1 {
		t.Fatalf("skipped = %v, want the one create it could not apply", data["skipped"])
	}
	first := skipped[0].(map[string]any)
	if first["wecom_id"] != "newbie" || first["reason"] == "" {
		t.Errorf("skipped entry = %v, want the member and the reason", first)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE wecom_id = 'newbie' AND status = 'pending'`); n != 1 {
		t.Errorf("a skipped change must stay pending")
	}
}

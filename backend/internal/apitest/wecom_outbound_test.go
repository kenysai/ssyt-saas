//go:build integration

package apitest

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/dgt-saas/backend/internal/testutil"
)

// fakeDirectory is a fake WeCom directory. It serves the read endpoints the preview uses and records the writes the
// apply makes; reply may refuse a write (nil answers success).
type fakeDirectory struct {
	srv     *httptest.Server
	mu      sync.Mutex
	creates []map[string]any
	updates []map[string]any
	reply   func(path, body string) string
}

func newFakeDirectory(t *testing.T, depts string, users map[string]string) *fakeDirectory {
	t.Helper()
	d := &fakeDirectory{}
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"tok","expires_in":7200}`))
	})
	mux.HandleFunc("/department/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","department":` + depts + `}`))
	})
	mux.HandleFunc("/user/list", func(w http.ResponseWriter, r *http.Request) {
		list := users[r.URL.Query().Get("department_id")]
		if strings.HasPrefix(list, "ERR:") { // the department may not be read
			_, _ = w.Write([]byte(strings.TrimPrefix(list, "ERR:")))
			return
		}
		if list == "" {
			list = "[]"
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","userlist":` + list + `}`))
	})
	write := func(collect *[]map[string]any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			d.mu.Lock()
			*collect = append(*collect, body)
			reply := d.reply
			d.mu.Unlock()
			answer := `{"errcode":0,"errmsg":"ok"}`
			if reply != nil {
				if got := reply(r.URL.Path, string(raw)); got != "" {
					answer = got
				}
			}
			_, _ = w.Write([]byte(answer))
		}
	}
	mux.HandleFunc("/user/create", write(&d.creates))
	mux.HandleFunc("/user/update", write(&d.updates))
	d.srv = httptest.NewServer(mux)
	t.Cleanup(d.srv.Close)
	return d
}

func (d *fakeDirectory) refuse(reply func(path, body string) string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reply = reply
}

func (d *fakeDirectory) lastCreate(t *testing.T) map[string]any {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.creates) == 0 {
		t.Fatalf("no user/create was sent")
	}
	return d.creates[len(d.creates)-1]
}

func (d *fakeDirectory) createCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.creates)
}

// newOutboundService wires an OutboundService to the fake. With writable false the writer points at an address that
// refuses connections, so a preview that touches it fails loudly (and an apply reports the credential is missing).
func newOutboundService(t *testing.T, env *testutil.Env, dir *fakeDirectory, writable bool, echo *wecom.PushEcho) *wecom.OutboundService {
	t.Helper()
	readerCfg := &client.Config{CorpID: "corp", Secret: "app-" + t.Name(), APIBaseURL: dir.srv.URL}
	reader := client.NewClient(readerCfg, client.NewTokenManager(readerCfg, nil, zap.NewNop()), zap.NewNop())
	writerURL := "http://127.0.0.1:1"
	if writable {
		writerURL = dir.srv.URL
	}
	writerCfg := &client.Config{CorpID: "corp", Secret: "contact-" + t.Name(), APIBaseURL: writerURL}
	writer := client.NewClient(writerCfg, client.NewTokenManager(writerCfg, nil, zap.NewNop()), zap.NewNop())
	return wecom.NewOutboundService(reader, writer, env.Pool, echo)
}

// readerOnly is the common case of a preview test: a readable fake and a writer that must never be used.
func readerOnly(t *testing.T, env *testutil.Env, depts string, users map[string]string) *wecom.OutboundService {
	t.Helper()
	return newOutboundService(t, env, newFakeDirectory(t, depts, users), false, nil)
}

func previewFor(t *testing.T, svc *wecom.OutboundService) *wecom.OutboundPreview {
	t.Helper()
	preview, err := svc.PreviewEmployees(t.Context())
	if err != nil {
		t.Fatalf("PreviewEmployees: %v", err)
	}
	return preview
}

const directory = `[{"id":1,"name":"研发","parentid":0}]`

func mapDepartment(t *testing.T, env *testutil.Env, deptID, wxDeptID int) {
	t.Helper()
	env.Exec(t, `UPDATE departments SET wx_dept_id = $2 WHERE id = $1`, deptID, wxDeptID)
}

// A local employee WeCom does not have yet is proposed as a create, with the departments it would be put in.
func TestOutboundPreviewCreatesALocalEmployeeWeComLacks(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)

	svc := readerOnly(t, env, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"别人","department":[1],"main_department":1,"status":1}]`})
	preview := previewFor(t, svc)

	if preview.Summary.Create != 1 || preview.Summary.LocalEmployees != 1 || preview.Summary.WeComMembers != 1 {
		t.Fatalf("summary = %+v", preview.Summary)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("items = %+v", preview.Items)
	}
	item := preview.Items[0]
	if item.Action != wecom.OutboundCreate || item.EmployeeID != emp {
		t.Errorf("item = %+v, want a create for employee %d", item, emp)
	}
	if item.WeComUserID == "" || len(item.DepartmentIDs) != 1 || item.DepartmentIDs[0] != 1 || item.MainDepartment != 1 {
		t.Errorf("item = %+v, want the employee number as userid and department 1 as main", item)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid IS NULL`, emp); n != 1 {
		t.Errorf("the preview linked the employee; it must write nothing")
	}
	if preview.DepartmentNames["1"] != "研发" {
		t.Errorf("department_names = %v, want the local name of the mapped department", preview.DepartmentNames)
	}
}

// A department mapped on the department mapping page (wecom_department_map) is mapped for the push too, with no
// wx_dept_id on the department itself.
func TestOutboundPreviewUsesTheDepartmentMap(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	env.Exec(t, `INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES (1, $1, 'tester')`, dept)
	emp := env.Employee(t, "张三", dept)

	svc := readerOnly(t, env, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"别人","department":[1],"main_department":1,"status":1}]`})
	preview := previewFor(t, svc)

	if preview.Summary.Create != 1 || len(preview.Items) != 1 {
		t.Fatalf("summary = %+v items = %+v", preview.Summary, preview.Items)
	}
	item := preview.Items[0]
	if item.EmployeeID != emp || len(item.DepartmentIDs) != 1 || item.DepartmentIDs[0] != 1 || len(item.Problems) != 0 {
		t.Errorf("item = %+v, want the mapped department and no problem", item)
	}
}

// A member whose local record changed is proposed as an update naming the fields that differ.
func TestOutboundPreviewUpdatesAChangedEmployee(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1', phone = '13800000000' WHERE id = $1`, emp)

	svc := readerOnly(t, env, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"张三三","department":[1],"main_department":1,"status":1}]`})
	preview := previewFor(t, svc)

	if preview.Summary.Update != 1 {
		t.Fatalf("summary = %+v, want one update", preview.Summary)
	}
	fields := map[string]bool{}
	for _, c := range preview.Items[0].Changes {
		fields[c.Field] = true
	}
	if !fields["name"] || !fields["phone"] {
		t.Errorf("changes = %+v, want name and phone", preview.Items[0].Changes)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND name = '张三'`, emp); n != 1 {
		t.Errorf("the preview wrote the new name; it must write nothing")
	}
}

func TestOutboundPreviewArchivesAResignedEmployee(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "李四", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1', status = 'resigned', resign_date = '2025-06-30' WHERE id = $1`, emp)

	svc := readerOnly(t, env, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"李四","department":[1],"main_department":1,"status":1}]`})
	preview := previewFor(t, svc)

	if preview.Summary.Archive != 1 || preview.Items[0].Action != wecom.OutboundArchive {
		t.Fatalf("summary = %+v items = %+v", preview.Summary, preview.Items)
	}
}

// One department the app may not read must not fail the preview: its members would look like creates, so the preview
// says it is incomplete instead.
func TestOutboundPreviewToleratesAnUnreadableDepartment(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1' WHERE id = $1`, emp)

	svc := readerOnly(t, env, `[{"id":1,"name":"研发","parentid":0},{"id":2,"name":"保密","parentid":0}]`,
		map[string]string{
			"1": `[{"UserId":"wx-1","name":"张三","department":[1],"main_department":1,"status":1}]`,
			"2": `ERR:{"errcode":60011,"errmsg":"no privilege to access/modify contact/party/agent"}`,
		})
	preview := previewFor(t, svc)

	if preview.Summary.ReadFailures != 1 {
		t.Fatalf("summary = %+v, want one read failure", preview.Summary)
	}
	if len(preview.Problems) != 1 || !strings.Contains(preview.Problems[0], "预览可能不完整") {
		t.Errorf("problems = %v", preview.Problems)
	}
	if preview.Summary.Update != 0 || preview.Summary.Unchanged != 1 {
		t.Errorf("summary = %+v, want the readable department compared as usual", preview.Summary)
	}
}

// A directory that reads as empty is refused: read as data it would propose creating the whole company twice.
func TestOutboundPreviewRefusesAnEmptyDirectory(t *testing.T) {
	env := testutil.New(t)

	_, err := readerOnly(t, env, `[]`, nil).PreviewEmployees(t.Context())
	if !errors.Is(err, wecom.ErrSyncNoDepartments) {
		t.Errorf("no departments: err = %v, want WECOM_SYNC_NO_DEPARTMENTS", err)
	}

	_, err = readerOnly(t, env, directory, nil).PreviewEmployees(t.Context())
	if !errors.Is(err, wecom.ErrSyncNoMembers) {
		t.Errorf("no members: err = %v, want WECOM_SYNC_NO_MEMBERS", err)
	}
}

func TestOutboundPreviewNeedsASyncedCompany(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `UPDATE companies SET is_wecom_synced = FALSE`)
	svc := readerOnly(t, env, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"别人","department":[1],"main_department":1,"status":1}]`})

	_, err := svc.PreviewEmployees(t.Context())
	if !errors.Is(err, wecom.ErrNoSyncedCompany) {
		t.Fatalf("err = %v, want WECOM_NO_SYNCED_COMPANY", err)
	}
}

func TestOutboundPreviewRoute(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	employeeNo := ""
	env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id = $1`, emp).Scan(&employeeNo)

	resp := env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/outbound/preview", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("GET = %s", resp)
	}
	var payload struct {
		Summary struct {
			LocalEmployees int `json:"local_employees"`
			Create         int `json:"create"`
			WeComOnly      int `json:"wecom_only"`
		} `json:"summary"`
		Items []struct {
			Action     string `json:"action"`
			EmployeeNo string `json:"employee_no"`
		} `json:"items"`
	}
	resp.Decode(t, &payload)
	if payload.Summary.Create != 1 || payload.Summary.LocalEmployees != 1 || payload.Summary.WeComOnly != 1 {
		t.Fatalf("summary = %+v", payload.Summary)
	}
	if len(payload.Items) != 1 || payload.Items[0].EmployeeNo != employeeNo {
		t.Fatalf("items = %+v", payload.Items)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid IS NULL`, emp); n != 1 {
		t.Errorf("the route wrote to the employee; the preview must write nothing")
	}
}

func TestOutboundPreviewRouteNeedsTheEmployeeSyncPermission(t *testing.T) {
	env := testutil.New(t)

	wantErr(t, env.Do(t, testutil.User("t-none"), "GET", "/api/wecom/sync/outbound/preview", nil), http.StatusForbidden, "FORBIDDEN")
	if resp := env.Do(t, testutil.Anonymous, "GET", "/api/wecom/sync/outbound/preview", nil); resp.Status != http.StatusUnauthorized {
		t.Fatalf("anonymous: %s, want 401", resp)
	}
}

// Applying a create writes the member with the local details, links the local record and remembers the push.
func TestOutboundApplyCreatesAndLinksTheEmployee(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET phone = '13800000000', email = 'z@corp.com', position = '工程师', gender = 'male' WHERE id = $1`, emp)
	employeeNo := ""
	env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id = $1`, emp).Scan(&employeeNo)

	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"别人","department":[1],"main_department":1,"status":1}]`})
	echo := wecom.NewPushEcho()
	svc := newOutboundService(t, env, dir, true, echo)

	result, err := svc.ApplyEmployees(t.Context(), []int{emp})
	if err != nil {
		t.Fatalf("ApplyEmployees: %v", err)
	}
	if result.Applied != 1 || result.Results[0].Status != wecom.OutboundApplied {
		t.Fatalf("result = %+v", result)
	}
	body := dir.lastCreate(t)
	if body["userid"] != employeeNo || body["name"] != "张三" || body["mobile"] != "13800000000" ||
		body["email"] != "z@corp.com" || body["position"] != "工程师" {
		t.Errorf("create body = %v", body)
	}
	if body["main_department"] != float64(1) {
		t.Errorf("main_department = %v, want 1", body["main_department"])
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = $2`, emp, employeeNo); n != 1 {
		t.Errorf("the created userid was not linked back onto the employee")
	}
	if !echo.RecentlyPushed(employeeNo) {
		t.Errorf("the push was not remembered, so its callback would be staged as an inbound change")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND COALESCE(wecom_pushed_fingerprint, '') <> ''`, emp); n != 1 {
		t.Errorf("the write-only fingerprint was not stored, so the next preview would propose the same fields again")
	}
}

// An update sends only the fields that differ, and only the departments when a department field changed.
func TestOutboundApplyUpdatesOnlyWhatDiffers(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1', phone = '13800000000' WHERE id = $1`, emp)

	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"张三三","department":[1],"main_department":1,"status":1}]`})
	svc := newOutboundService(t, env, dir, true, nil)

	result, err := svc.ApplyEmployees(t.Context(), []int{emp})
	if err != nil {
		t.Fatalf("ApplyEmployees: %v", err)
	}
	if result.Applied != 1 {
		t.Fatalf("result = %+v", result)
	}
	if len(dir.updates) != 1 {
		t.Fatalf("updates = %+v", dir.updates)
	}
	body := dir.updates[0]
	if body["userid"] != "wx-1" || body["name"] != "张三" || body["mobile"] != "13800000000" {
		t.Errorf("update body = %v", body)
	}
	if _, sent := body["department"]; sent {
		t.Errorf("the update sent departments although they did not change: %v", body)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND name = '张三'`, emp); n != 1 {
		t.Errorf("the apply changed the local name; the push must only write WeCom")
	}
}

// A member without a mapped department is refused before any call: it would land in no department.
func TestOutboundApplyRefusesAnUnmappedDepartment(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0) // wx_dept_id stays NULL
	emp := env.Employee(t, "张三", dept)
	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"别人","department":[1],"main_department":1,"status":1}]`})
	svc := newOutboundService(t, env, dir, true, nil)

	result, err := svc.ApplyEmployees(t.Context(), []int{emp})
	if err != nil {
		t.Fatalf("ApplyEmployees: %v", err)
	}
	if result.Refused != 1 || result.Results[0].Status != wecom.OutboundRefused {
		t.Fatalf("result = %+v", result)
	}
	if dir.createCount() != 0 {
		t.Errorf("the apply called user/create for an employee it should refuse")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid IS NULL`, emp); n != 1 {
		t.Errorf("a refused employee was linked")
	}
}

// Archiving is not implemented: WeCom has no disable call, and the destination is a decision for the archive step.
func TestOutboundApplyRefusesAnArchive(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "李四", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1', status = 'resigned', resign_date = '2025-06-30' WHERE id = $1`, emp)
	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"李四","department":[1],"main_department":1,"status":1}]`})
	svc := newOutboundService(t, env, dir, true, nil)

	result, err := svc.ApplyEmployees(t.Context(), []int{emp})
	if err != nil {
		t.Fatalf("ApplyEmployees: %v", err)
	}
	if result.Refused != 1 || !strings.Contains(result.Results[0].Message, "归档尚未实现") {
		t.Fatalf("result = %+v", result)
	}
	if dir.createCount() != 0 || len(dir.updates) != 0 {
		t.Errorf("the apply wrote an archive")
	}
}

// One refused write does not stop the others, and the employee whose write failed is not linked.
func TestOutboundApplyContinuesAfterAWeComRefusal(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	first := env.Employee(t, "张三", dept)
	second := env.Employee(t, "李四", dept)
	secondNo := ""
	env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id = $1`, second).Scan(&secondNo)

	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"别人","department":[1],"main_department":1,"status":1}]`})
	dir.refuse(func(path, body string) string {
		if strings.Contains(body, `"userid":"`+secondNo+`"`) {
			return `{"errcode":60011,"errmsg":"no privilege to access/modify contact/party/agent"}`
		}
		return ""
	})
	svc := newOutboundService(t, env, dir, true, nil)

	result, err := svc.ApplyEmployees(t.Context(), []int{first, second})
	if err != nil {
		t.Fatalf("ApplyEmployees: %v", err)
	}
	if result.Applied != 1 || result.Failed != 1 {
		t.Fatalf("result = %+v", result)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid IS NOT NULL`, first); n != 1 {
		t.Errorf("the successful employee was not linked")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid IS NULL`, second); n != 1 {
		t.Errorf("the failed employee was linked anyway")
	}
}

// WeCom never returns phone/email/gender, so a push cannot be confirmed by a read. The fingerprint written by the
// push keeps the next preview from proposing them forever: only a local change brings them back.
func TestOutboundApplyRemembersTheWriteOnlyFields(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1', phone = '13800000000' WHERE id = $1`, emp)
	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"张三","department":[1],"main_department":1,"status":1}]`})
	svc := newOutboundService(t, env, dir, true, nil)

	before := previewFor(t, svc)
	if len(before.Items) != 1 || len(before.Items[0].Changes) != 1 || before.Items[0].Changes[0].Field != "phone" {
		t.Fatalf("before: items = %+v, want the phone proposed", before.Items)
	}
	if result, err := svc.ApplyEmployees(t.Context(), []int{emp}); err != nil || result.Applied != 1 {
		t.Fatalf("apply: result = %+v err = %v", result, err)
	}
	after := previewFor(t, svc)
	if len(after.Items) != 0 || after.Summary.Unchanged != 1 {
		t.Fatalf("after: items = %+v, want the pushed phone left out", after.Items)
	}
}

// A member of two departments is listed once per department; the preview counts them once.
func TestOutboundPreviewCountsAMemberOfTwoDepartmentsOnce(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	env.Employee(t, "张三", dept)
	memberInBoth := `[{"UserId":"wx-1","name":"别人","department":[1,2],"main_department":1,"status":1}]`
	svc := readerOnly(t, env, `[{"id":1,"name":"A","parentid":0},{"id":2,"name":"B","parentid":0}]`,
		map[string]string{"1": memberInBoth, "2": memberInBoth})

	preview := previewFor(t, svc)
	if preview.Summary.WeComMembers != 1 || preview.Summary.WeComOnly != 1 {
		t.Errorf("summary = %+v, want the member counted once", preview.Summary)
	}
}

// An employee with nothing to change is reported as skipped, not written.
func TestOutboundApplySkipsUnchangedEmployees(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1' WHERE id = $1`, emp)
	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"张三","department":[1],"main_department":1,"status":1}]`})
	svc := newOutboundService(t, env, dir, true, nil)

	result, err := svc.ApplyEmployees(t.Context(), []int{emp})
	if err != nil {
		t.Fatalf("ApplyEmployees: %v", err)
	}
	if result.Skipped != 1 || result.Results[0].Message != "无需变更" {
		t.Fatalf("result = %+v", result)
	}
	if dir.createCount() != 0 || len(dir.updates) != 0 {
		t.Errorf("an unchanged employee was written")
	}
}

// A repeated id is one employee: the page may send overlapping batches.
func TestOutboundApplyReportsARepeatedEmployeeOnce(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	dir := newFakeDirectory(t, directory,
		map[string]string{"1": `[{"UserId":"wx-1","name":"别人","department":[1],"main_department":1,"status":1}]`})
	svc := newOutboundService(t, env, dir, true, nil)

	result, err := svc.ApplyEmployees(t.Context(), []int{emp, emp})
	if err != nil {
		t.Fatalf("ApplyEmployees: %v", err)
	}
	if result.Applied != 1 || len(result.Results) != 1 || dir.createCount() != 1 {
		t.Fatalf("result = %+v, creates = %d, want one write", result, dir.createCount())
	}
}

func TestOutboundApplyNeedsASelection(t *testing.T) {
	env := testutil.New(t)
	svc := readerOnly(t, env, directory, nil)
	if _, err := svc.ApplyEmployees(t.Context(), nil); !errors.Is(err, wecom.ErrOutboundNoSelection) {
		t.Fatalf("err = %v, want WECOM_OUTBOUND_NO_SELECTION", err)
	}
}

func TestOutboundApplyRoute(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)

	resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/outbound/apply", map[string]any{"employee_ids": []int{emp}})
	if resp.Status != http.StatusOK {
		t.Fatalf("POST = %s", resp)
	}
	var payload struct {
		Applied int `json:"applied"`
		Skipped int `json:"skipped"`
		Results []struct {
			EmployeeID int    `json:"employee_id"`
			Status     string `json:"status"`
		} `json:"results"`
	}
	resp.Decode(t, &payload)
	// The environment's fake directory has no members for the test's department, and the writer is not configured in
	// bootstrap (no WECOM_CONTACTS_SECRET), so the write is reported as failed rather than silently skipped.
	if len(payload.Results) != 1 || payload.Results[0].EmployeeID != emp {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Results[0].Status != wecom.OutboundFailed {
		t.Errorf("status = %q, want failed without a contact secret", payload.Results[0].Status)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid IS NULL`, emp); n != 1 {
		t.Errorf("a failed write linked the employee")
	}
}

func TestOutboundApplyRouteNeedsTheEmployeeSyncPermission(t *testing.T) {
	env := testutil.New(t)
	body := map[string]any{"employee_ids": []int{1}}

	wantErr(t, env.Do(t, testutil.User("t-none"), "POST", "/api/wecom/sync/outbound/apply", body), http.StatusForbidden, "FORBIDDEN")
	if resp := env.Do(t, testutil.Anonymous, "POST", "/api/wecom/sync/outbound/apply", body); resp.Status != http.StatusUnauthorized {
		t.Fatalf("anonymous: %s, want 401", resp)
	}
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/outbound/apply", map[string]any{}), http.StatusBadRequest, "WECOM_OUTBOUND_NO_SELECTION")
}

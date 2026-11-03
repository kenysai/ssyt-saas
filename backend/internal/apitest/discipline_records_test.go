//go:build integration

package apitest

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func disciplinePath(emp int) string { return "/api/employees/" + itoa(emp) + "/discipline-records" }

var (
	pdfBytes = append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 100)...)
	pngBytes = append([]byte{0x89, 'P', 'N', 'G'}, bytes.Repeat([]byte("x"), 100)...)
)

func newDiscipline(t *testing.T, env *testutil.Env, id testutil.Identity, emp int) int {
	t.Helper()
	r := env.Do(t, id, "POST", disciplinePath(emp), map[string]any{"kind": "penalty", "category": "fine", "amount": 200, "occurred_on": "2025-03-01", "reason": "迟到"})
	want(t, r, 201)
	return idOf(r.Map(t))
}

func TestDisciplineRecordsAddListDelete(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "奖惩员工")
	want(t, env.Do(t, testutil.Admin, "POST", disciplinePath(emp), map[string]any{"kind": "reward", "category": "honor", "occurred_on": "2025-05-01", "reason": "年度之星"}), 201)
	rid := newDiscipline(t, env, testutil.Admin, emp)

	r := env.Do(t, testutil.Admin, "GET", disciplinePath(emp), nil)
	want(t, r, 200)
	var rows []struct {
		ID         int      `json:"id"`
		Kind       string   `json:"kind"`
		Amount     *float64 `json:"amount"`
		OccurredOn string   `json:"occurred_on"`
	}
	r.Decode(t, &rows)
	if len(rows) != 2 || rows[0].Kind != "reward" || rows[0].Amount != nil || rows[1].ID != rid || *rows[1].Amount != 200 {
		t.Fatalf("newest occurrence first, amount optional: %+v", rows)
	}

	other := env.Employee(t, "别人")
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", disciplinePath(other)+"/"+itoa(rid), nil), 404, "EMPLOYEE_DISCIPLINE_NOT_FOUND")
	want(t, env.Do(t, testutil.Admin, "DELETE", disciplinePath(emp)+"/"+itoa(rid), nil), 200)
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", disciplinePath(emp)+"/"+itoa(rid), nil), 404, "EMPLOYEE_DISCIPLINE_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "GET", disciplinePath(999999), nil), 404, "EMPLOYEE_NOT_FOUND")
}

func TestDisciplineRecordsRefuseBadInput(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "奖惩校验")
	post := func(m map[string]any) *testutil.Resp {
		return env.Do(t, testutil.Admin, "POST", disciplinePath(emp), m)
	}
	ok := func() map[string]any {
		return map[string]any{"kind": "penalty", "category": "warning", "occurred_on": "2025-03-01", "reason": "r"}
	}
	with := func(k string, v any) map[string]any { m := ok(); m[k] = v; return m }

	wantErr(t, post(with("kind", "bonus")), 400, "EMPLOYEE_DISCIPLINE_KIND_INVALID")
	wantErr(t, post(with("category", "honor")), 400, "EMPLOYEE_DISCIPLINE_CATEGORY_INVALID") // a reward category on a penalty
	wantErr(t, post(with("occurred_on", dayFromNow(1))), 400, "EMPLOYEE_DISCIPLINE_DATE_INVALID")
	wantErr(t, post(with("occurred_on", "03/01/2025")), 400, "EMPLOYEE_DISCIPLINE_DATE_INVALID")
	want(t, post(with("amount", -1)), 400)
	want(t, post(with("reason", "")), 400)
	want(t, post(with("reason", strings.Repeat("长", 2001))), 400)
	want(t, post(with("reason", strings.Repeat("长", 2000))), 201)
	want(t, post(with("occurred_on", dayFromNow(0))), 201) // today is fine
}

func TestDisciplineAttachments(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "附件员工")
	rid := newDiscipline(t, env, testutil.Admin, emp)
	base := disciplinePath(emp) + "/" + itoa(rid) + "/attachments"
	upload := func(name string, data []byte) *testutil.Resp {
		return env.DoMultipart(t, testutil.Admin, "POST", base, nil, testutil.FormFile{Field: "file", Name: name, Data: data})
	}

	r := upload("通报.pdf", pdfBytes)
	want(t, r, 201)
	aid := idOf(r.Map(t))
	want(t, upload("现场.png", pngBytes), 201)

	// the bytes come back unchanged, as a download
	d := env.Do(t, testutil.Admin, "GET", base+"/"+itoa(aid), nil)
	want(t, d, 200)
	if !bytes.Equal(d.Body, pdfBytes) {
		t.Fatal("downloaded bytes differ")
	}
	if d.Header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(d.Header.Get("Content-Disposition"), "attachment") || d.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers: %v", d.Header)
	}

	wantErr(t, upload("a.exe", pdfBytes), 400, "EMPLOYEE_DISCIPLINE_ATTACHMENT_TYPE")
	wantErr(t, upload("fake.pdf", []byte("<html>not a pdf</html>")), 400, "EMPLOYEE_DISCIPLINE_ATTACHMENT_TYPE") // content is checked
	wantErr(t, upload("empty.pdf", nil), 400, "EMPLOYEE_DISCIPLINE_ATTACHMENT_REQUIRED")
	big := append([]byte("%PDF-"), make([]byte, 10<<20)...)
	wantErr(t, upload("big.pdf", big), 413, "EMPLOYEE_DISCIPLINE_ATTACHMENT_TOO_LARGE")
	wantErr(t, env.Do(t, testutil.Admin, "POST", base, nil), 400, "EMPLOYEE_DISCIPLINE_ATTACHMENT_REQUIRED")

	// at most 5 per record
	for i := 0; i < 3; i++ {
		want(t, upload("p.pdf", pdfBytes), 201)
	}
	wantErr(t, upload("sixth.pdf", pdfBytes), 409, "EMPLOYEE_DISCIPLINE_ATTACHMENT_LIMIT")

	// the list shows the count, the attachments list shows the files, a file of another employee's record is not reachable
	var rows []struct {
		AttachmentCount int `json:"attachment_count"`
	}
	l := env.Do(t, testutil.Admin, "GET", disciplinePath(emp), nil)
	l.Decode(t, &rows)
	if rows[0].AttachmentCount != 5 {
		t.Fatalf("attachment_count: %+v", rows)
	}
	other := env.Employee(t, "别人")
	wantErr(t, env.Do(t, testutil.Admin, "GET", disciplinePath(other)+"/"+itoa(rid)+"/attachments/"+itoa(aid), nil), 404, "EMPLOYEE_DISCIPLINE_ATTACHMENT_NOT_FOUND")

	want(t, env.Do(t, testutil.Admin, "DELETE", base+"/"+itoa(aid), nil), 200)
	wantErr(t, env.Do(t, testutil.Admin, "GET", base+"/"+itoa(aid), nil), 404, "EMPLOYEE_DISCIPLINE_ATTACHMENT_NOT_FOUND")

	// deleting the record takes its files along
	want(t, env.Do(t, testutil.Admin, "DELETE", disciplinePath(emp)+"/"+itoa(rid), nil), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_discipline_attachments WHERE record_id = $1`, rid); n != 0 {
		t.Fatalf("%d orphan attachments", n)
	}
}

// The audit trail names what happened and never the amount or the reason: employee:view alone reads the employee audit log.
func TestDisciplineAttachmentWithAnOverlongNameIsStored(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "长文件名员工")
	rid := newDiscipline(t, env, testutil.Admin, emp)
	base := disciplinePath(emp) + "/" + itoa(rid) + "/attachments"
	name := strings.Repeat("长", 300) + ".pdf"
	r := env.DoMultipart(t, testutil.Admin, "POST", base, nil, testutil.FormFile{Field: "file", Name: name, Data: pdfBytes})
	want(t, r, 201)
	got, _ := r.Map(t)["file_name"].(string)
	if n := len([]rune(got)); n != 255 || !strings.HasSuffix(got, ".pdf") {
		t.Fatalf("file name is %d characters, ends %q; want 255 ending in .pdf", n, got[len(got)-6:])
	}
}

func TestDisciplineAudit(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "奖惩审计")
	r := env.Do(t, testutil.Admin, "POST", disciplinePath(emp), map[string]any{"kind": "penalty", "category": "fine", "amount": 135790, "occurred_on": "2025-03-01", "reason": "绝密事由"})
	want(t, r, 201)
	rid := idOf(r.Map(t))
	want(t, env.DoMultipart(t, testutil.Admin, "POST", disciplinePath(emp)+"/"+itoa(rid)+"/attachments", nil, testutil.FormFile{Field: "file", Name: "a.pdf", Data: pdfBytes}), 201)
	want(t, env.Do(t, testutil.Admin, "DELETE", disciplinePath(emp)+"/"+itoa(rid), nil), 200)

	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id = $1 AND field_name = 'discipline_record'`, emp); n != 3 {
		t.Fatalf("add, upload, delete are three audit rows, got %d", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id = $1 AND (remark LIKE '%135790%' OR remark LIKE '%绝密%' OR new_value LIKE '%135790%' OR new_value LIKE '%绝密%')`, emp); n != 0 {
		t.Fatal("amount or reason leaked into the audit log")
	}
}

// Who reads and who writes, by the roles the migration seeds: hr-side roles and the managers read and write inside
// their data scope; finance reads and writes nothing here.
func TestDisciplinePermissionMatrix(t *testing.T) {
	env := testutil.New(t)
	root, child, _ := env.DeptTree(t)
	inDept := env.Employee(t, "部门内", child)
	outside := env.Employee(t, "部门外", root)
	rid := newDiscipline(t, env, testutil.Admin, inDept)
	newDiscipline(t, env, testutil.Admin, outside)
	body := map[string]any{"kind": "reward", "category": "bonus", "occurred_on": "2025-03-01", "reason": "r"}
	attPath := disciplinePath(inDept) + "/" + itoa(rid) + "/attachments"

	for _, role := range []string{"hr_director", "hr"} {
		u := env.CreateUser(t, "u-"+role, 0, role)
		want(t, env.Do(t, u, "GET", disciplinePath(outside), nil), 200)
		want(t, env.Do(t, u, "POST", disciplinePath(outside), body), 201)
	}

	for _, role := range []string{"manager", "bu_leader"} {
		u := env.CreateUser(t, "u-"+role, inDept, role)
		want(t, env.Do(t, u, "GET", disciplinePath(inDept), nil), 200)
		want(t, env.Do(t, u, "POST", disciplinePath(inDept), body), 201)
		want(t, env.Do(t, u, "GET", disciplinePath(outside), nil), 404)
		want(t, env.Do(t, u, "POST", disciplinePath(outside), body), 404)
		want(t, env.Do(t, u, "DELETE", disciplinePath(outside)+"/1", nil), 404)
	}

	fin := env.CreateUser(t, "u-fin", 0, "finance")
	want(t, env.Do(t, fin, "GET", disciplinePath(inDept), nil), 403)
	want(t, env.Do(t, fin, "POST", disciplinePath(inDept), body), 403)
	want(t, env.Do(t, fin, "GET", attPath, nil), 403)

	// read without write
	roleWithScope(t, env, "t_disc_read", "all", "employee:view", "employee:view-discipline")
	rd := env.CreateUser(t, "u-disc-read", 0, "t_disc_read")
	want(t, env.Do(t, rd, "GET", disciplinePath(inDept), nil), 200)
	want(t, env.Do(t, rd, "GET", attPath, nil), 200)
	want(t, env.Do(t, rd, "POST", disciplinePath(inDept), body), 403)
	want(t, env.Do(t, rd, "DELETE", disciplinePath(inDept)+"/"+itoa(rid), nil), 403)
	want(t, env.DoMultipart(t, rd, "POST", attPath, nil, testutil.FormFile{Field: "file", Name: "a.pdf", Data: pdfBytes}), 403)

	// own scope never sees them
	roleWithScope(t, env, "t_disc_own", "all", "employee:view", "employee:view-discipline", "employee:edit-discipline")
	env.Exec(t, `UPDATE roles SET data_scope = 'own' WHERE code = 't_disc_own'`)
	own := env.CreateUser(t, "u-disc-own", inDept, "t_disc_own")
	want(t, env.Do(t, own, "GET", disciplinePath(inDept), nil), 404)
	want(t, env.Do(t, own, "POST", disciplinePath(inDept), body), 404)

	want(t, env.Do(t, testutil.Anonymous, "GET", disciplinePath(inDept), nil), 401)
	none := env.CreateUser(t, "u-none-disc", 0, "t_none")
	want(t, env.Do(t, none, "GET", disciplinePath(inDept), nil), 403)
}

// The employee detail and list never carry rewards or penalties.
func TestDisciplineNotInEmployeeResponses(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "详情不含奖惩")
	newDiscipline(t, env, testutil.Admin, emp)
	r := env.Do(t, testutil.Admin, "GET", "/api/employees/"+itoa(emp), nil)
	want(t, r, 200)
	if strings.Contains(string(r.Body), "迟到") || strings.Contains(string(r.Body), "discipline") {
		t.Fatalf("detail carries discipline data: %s", r.Body)
	}
}

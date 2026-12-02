//go:build integration

package apitest

import (
	"strconv"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A department WeCom removed and later brought back: the soft-deleted row still holds its
// wx_dept_id, the sync stages a fresh create because it only looks at live rows, and approving it
// collided with the plain UNIQUE on departments.wx_dept_id and answered 500 — for every such
// department, every time. Production reported six of them, all "unknown -> activated" links.
func TestWeComApprovingADepartmentWhoseDeletedRowHoldsItsID(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	root := env.Department(t, "公司", 0)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 1 WHERE id = $1`, root)
	// WeCom department 5 used to be linked to a row the organisation has since deleted.
	dead := env.Department(t, "华东", root)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 5, deleted_at = NOW() WHERE id = $1`, dead)

	svc := newDirectoryService(t, env, `[{"id":1,"name":"公司","parentid":0},{"id":5,"name":"华东","parentid":1}]`, nil)
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncDepartments: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "department", "5")
	resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil)
	if resp.Status != 200 {
		t.Fatalf("approving a department whose deleted row holds its WeCom id: status %d, body %s", resp.Status, resp.Body)
	}

	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE wx_dept_id = 5 AND deleted_at IS NULL`); n != 1 {
		t.Errorf("live rows holding wx_dept_id 5 = %d, want 1 (the approved department)", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND deleted_at IS NOT NULL`, dead); n != 1 {
		t.Error("approving the department resurrected the deleted row")
	}
}

// The same shape on a member: a deleted employee keeps the WeCom userid, and creating the member
// WeCom brought back used to collide with the UNIQUE on employees.wecom_userid and answer 500.
func TestWeComApprovingAMemberWhoseDeletedRowHoldsTheirUserID(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 1 WHERE id = $1`, dept)
	dead := env.Employee(t, "旧人", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'ghost', deleted_at = NOW() WHERE id = $1`, dead)

	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"ghost","name":"旧人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "employee", "ghost")
	resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil)
	if resp.Status != 200 {
		t.Fatalf("approving a member whose deleted row holds their userid: status %d, body %s", resp.Status, resp.Body)
	}

	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE wecom_userid = 'ghost' AND deleted_at IS NULL`); n != 1 {
		t.Errorf("live rows holding the userid = %d, want 1 (the approved member)", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND deleted_at IS NOT NULL`, dead); n != 1 {
		t.Error("approving the member resurrected the deleted row")
	}
}

//go:build integration

package apitest

import (
	"context"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func projectRow(t *testing.T, env *testutil.Env, id int) (owner *int, name, phone *string) {
	t.Helper()
	err := env.Pool.QueryRow(context.Background(),
		`SELECT owner_id, client_owner_name, client_owner_phone FROM projects WHERE id=$1`, id).Scan(&owner, &name, &phone)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func TestProjectOwnerAndClientOwner(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C1")
	emp := env.Employee(t, "owner")

	// create with invalid owner -> 400
	want(t, env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{"client_id": client, "name": "P", "owner_id": 99999}), 400)

	// create with valid owner + trimmed client owner
	r := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{
		"client_id": client, "name": "P", "code": "P-1", "owner_id": emp,
		"client_owner_name": "  王经理  ", "client_owner_phone": " 13800000000 "})
	want(t, r, 201)
	id := idOf(r.Map(t))
	o, n, p := projectRow(t, env, id)
	if o == nil || *o != emp || n == nil || *n != "王经理" || p == nil || *p != "13800000000" {
		t.Fatalf("stored owner/client owner wrong: %v %v %v", o, n, p)
	}

	// update: omitted fields unchanged
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{"name": "P renamed"}), 200)
	o, n, _ = projectRow(t, env, id)
	if o == nil || n == nil {
		t.Fatal("omitted owner/client owner must stay unchanged")
	}

	// invalid owner on update -> 400; length limits -> 400
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{"owner_id": 99999}), 400)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{"client_owner_name": strings.Repeat("名", 101)}), 400)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{"client_owner_phone": strings.Repeat("1", 51)}), 400)
	// exactly at the limit is accepted (rune-counted)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{"client_owner_name": strings.Repeat("名", 100)}), 200)

	// owner_id 0 clears; empty strings clear
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{"owner_id": 0, "client_owner_name": "", "client_owner_phone": "   "}), 200)
	o, n, p = projectRow(t, env, id)
	if o != nil || n != nil || p != nil {
		t.Fatalf("expected all cleared, got %v %v %v", o, n, p)
	}
}

func TestProjectStatusChangeLogged(t *testing.T) {
	env := testutil.New(t)
	pid := env.Project(t, env.Client(t, "C"), "P", "P-S") // starts active
	path := "/api/projects/" + itoa(pid) + "/status"
	statusOf := func() (s string) {
		_ = env.Pool.QueryRow(context.Background(), `SELECT status FROM projects WHERE id=$1`, pid).Scan(&s)
		return
	}
	logs := func() int {
		return env.QueryInt(t, `SELECT count(*) FROM project_status_logs WHERE project_id=$1`, pid)
	}

	// allowed: active -> on_hold -> active -> completed, each logged
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"status": "on_hold", "reason": "waiting"}), 204)
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"status": "active"}), 204)
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"status": "completed"}), 204)
	if s := statusOf(); s != "completed" {
		t.Fatalf("status = %s", s)
	}
	if n := logs(); n != 3 {
		t.Fatalf("want 3 log rows, got %d", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM project_status_logs WHERE project_id=$1 AND old_status='active' AND new_status='on_hold'`, pid); n != 1 {
		t.Fatal("log row old/new status missing")
	}
	r := env.Do(t, testutil.Admin, "GET", "/api/projects/"+itoa(pid)+"/logs", nil)
	want(t, r, 200)

	// disallowed: completed is terminal -> 400, unchanged, not logged
	for _, to := range []string{"active", "pending", "on_hold", "cancelled", "completed"} {
		want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"status": to}), 400)
	}
	if s := statusOf(); s != "completed" || logs() != 3 {
		t.Fatalf("rejected transition changed state: status=%s logs=%d", s, logs())
	}

	// unknown status -> 400 with a distinct message
	r = env.Do(t, testutil.Admin, "PUT", path, map[string]any{"status": "bogus"})
	want(t, r, 400)
	if !strings.Contains(r.String(), "invalid project status") || strings.Contains(r.String(), "transition") {
		t.Fatalf("unexpected unknown-status message: %s", r)
	}
	if logs() != 3 {
		t.Fatal("invalid change must not be logged")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/99999/status", map[string]any{"status": "active"}), 404)
}

func TestProjectStatusTransitionTable(t *testing.T) {
	env := testutil.New(t)
	cid := env.Client(t, "C")
	all := []string{"pending", "active", "on_hold", "completed", "cancelled"}
	allowed := map[string][]string{
		"pending":   {"active", "cancelled"},
		"active":    {"completed", "on_hold", "cancelled"},
		"on_hold":   {"active", "cancelled"},
		"completed": {},
		"cancelled": {"pending"},
	}
	for from, tos := range allowed {
		for _, to := range all {
			pid := env.Project(t, cid, "P-"+from+"-"+to, "")
			env.Exec(t, `UPDATE projects SET status=$1 WHERE id=$2`, from, pid)
			ok := false
			for _, a := range tos {
				ok = ok || a == to
			}
			code := 400
			if ok {
				code = 204
			}
			want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(pid)+"/status", map[string]any{"status": to}), code)
		}
	}
}

func TestProjectUpdateCannotChangeStatus(t *testing.T) {
	env := testutil.New(t)
	pid := env.Project(t, env.Client(t, "C"), "P", "P-U")
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(pid), map[string]any{"name": "P2", "status": "cancelled"}), 200)
	if s := env.QueryInt(t, `SELECT count(*) FROM projects WHERE id=$1 AND status='active'`, pid); s != 1 {
		t.Fatal("PUT /projects/:id must not change status")
	}
}

func TestProjectListMemberCount(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C1")
	proj := env.Project(t, client, "P-members", "PM-1")
	empty := env.Project(t, client, "P-empty", "PM-2")
	a, b, gone := env.Employee(t, "a"), env.Employee(t, "b"), env.Employee(t, "gone")
	env.Assignment(t, a, proj, 50, "2024-01-01", "")
	env.Assignment(t, b, proj, 50, "2024-01-01", "")
	left := env.Assignment(t, gone, proj, 100, "2023-01-01", "2023-12-31")
	env.Exec(t, `UPDATE project_assignments SET status='left' WHERE id=$1`, left)

	p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/projects", nil))
	got := map[int]int{}
	for _, it := range p.Items {
		got[idOf(it)] = int(it["member_count"].(float64))
	}
	// only people still on the project count; someone who left does not
	if got[proj] != 2 || got[empty] != 0 {
		t.Fatalf("member_count wrong: %v (want %d=2, %d=0)", got, proj, empty)
	}
}

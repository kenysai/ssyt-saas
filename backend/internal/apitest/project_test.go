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
		"client_id": client, "name": "P", "code": "P-1", "owner_id": emp, "bu_id": env.BU(t),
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

	// unknown status -> 400 with a code of its own (not the one of a disallowed transition)
	wantErr(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"status": "bogus"}), 400, "PROJECT_STATUS_INVALID")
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

func TestProjectDatesAndBilling(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C1")

	r := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{
		"client_id": client, "name": "P", "bu_id": env.BU(t), "start_date": "2024-02-01", "end_date": "2024-12-31",
		"estimated_end_date": "2024-11-30", "billing_type": "fixed_price", "billing_frequency": "milestone", "contract_amount": 1000})
	want(t, r, 201)
	id := idOf(r.Map(t))

	stored := func() (start, end, est, bt, bf string) {
		t.Helper()
		err := env.Pool.QueryRow(context.Background(), `
			SELECT start_date::text, end_date::text, estimated_end_date::text, billing_type, billing_frequency
			FROM projects WHERE id=$1`, id).Scan(&start, &end, &est, &bt, &bf)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if s, e, est, bt, bf := stored(); s != "2024-02-01" || e != "2024-12-31" || est != "2024-11-30" || bt != "fixed_price" || bf != "milestone" {
		t.Fatalf("create did not store everything: %s %s %s %s %s", s, e, est, bt, bf)
	}

	// update the new fields; the untouched ones stay
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{
		"estimated_end_date": "2025-01-31", "billing_type": "monthly", "billing_frequency": "quarterly"}), 200)
	if s, e, est, bt, bf := stored(); s != "2024-02-01" || e != "2024-12-31" || est != "2025-01-31" || bt != "monthly" || bf != "quarterly" {
		t.Fatalf("update result wrong: %s %s %s %s %s", s, e, est, bt, bf)
	}

	// a wrongly formatted date is the caller's mistake: 400, nothing changes (it used to be a 500)
	for _, field := range []string{"start_date", "end_date", "estimated_end_date"} {
		want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(id), map[string]any{field: "2024-02-01T00:00:00Z"}), 400)
		want(t, env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{"client_id": client, "name": "Q-" + field, "bu_id": env.BU(t), field: "next week"}), 400)
	}
	if s, e, est, _, _ := stored(); s != "2024-02-01" || e != "2024-12-31" || est != "2025-01-31" {
		t.Fatalf("a rejected update changed the dates: %s %s %s", s, e, est)
	}
}

func TestProjectManagerFieldAndDataScope(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C1")
	ownerEmp := env.Employee(t, "owner")
	pmEmp := env.Employee(t, "pm")
	otherEmp := env.Employee(t, "other")

	r := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{
		"client_id":          client,
		"name":               "P-Managed",
		"owner_id":           ownerEmp,
		"project_manager_id": pmEmp,
		"bu_id":              env.BU(t),
	})
	want(t, r, 201)
	projID := idOf(r.Map(t))

	// GET /api/projects/:id returns both owner and project_manager info
	got := env.Do(t, testutil.Admin, "GET", "/api/projects/"+itoa(projID), nil).Map(t)
	if int(got["owner_id"].(float64)) != ownerEmp || int(got["project_manager_id"].(float64)) != pmEmp {
		t.Fatalf("expected owner_id=%d and project_manager_id=%d, got %v", ownerEmp, pmEmp, got)
	}
	if got["project_manager"] == nil {
		t.Fatal("expected project_manager nested object in project response")
	}

	// Assign otherEmp (not in pmEmp's department) to this project
	env.Assignment(t, otherEmp, projID, 80, "2024-01-01", "")

	// Trigger mock_project_manager creation, then link it to pmEmp
	pmActor := testutil.Token("mock-dev-token:project_manager")
	want(t, env.Do(t, pmActor, "GET", "/api/auth/me", nil), 200)
	// the mock login's user is keyed by id, and it links an employee of its own choosing on first use
	env.Exec(t, `UPDATE users SET employee_id = $1 WHERE id = 'mock_project_manager'`, pmEmp)
	// the roles table outlives the test (the next test and the next run read it), so the scopes go back
	var beforePeople, beforeProjects string
	if err := env.Pool.QueryRow(t.Context(), `SELECT data_scope, project_data_scope FROM roles WHERE code = 'project_manager'`).
		Scan(&beforePeople, &beforeProjects); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		env.Exec(t, `UPDATE roles SET data_scope = $1, project_data_scope = $2 WHERE code = 'project_manager'`, beforePeople, beforeProjects)
	})
	// The project dimension is what keeps a PM on their own projects; the people dimension stays the department's,
	// which is what lets them staff. Both are separate on purpose (doc/data-scope-design.md).
	env.Exec(t, `UPDATE roles SET data_scope = 'department', project_data_scope = 'own' WHERE code = 'project_manager'`)

	// Unrelated project and department should not leak to the own-scoped PM
	otherProj := env.Project(t, client, "P-Other", "PO")
	pmDept := env.Department(t, "PM-Dept", 0)
	otherDept := env.Department(t, "Other-Dept", 0)
	env.Exec(t, `INSERT INTO employee_departments (employee_id, department_id, is_primary) VALUES ($1, $2, true)`, pmEmp, pmDept)

	// PM user can see the project and its member assignments via project_manager_id, and not P-Other
	pmProjects := listPage(t, env.Do(t, pmActor, "GET", "/api/projects", nil))
	if pmProjects.Total != 1 || idOf(pmProjects.Items[0]) != projID {
		t.Fatalf("expected PM user to see only managed project %d (not %d), got total=%d", projID, otherProj, pmProjects.Total)
	}
	pmAllocs := listPage(t, env.Do(t, pmActor, "GET", "/api/allocations/assignments?project_id="+itoa(projID), nil))
	if pmAllocs.Total != 1 {
		t.Fatalf("expected PM user to see 1 assignment on managed project, got %d", pmAllocs.Total)
	}

	// PM department list only includes departments in their scope (not otherDept)
	pmDepts := listPage(t, env.Do(t, pmActor, "GET", "/api/departments", nil))
	for _, d := range pmDepts.Items {
		if idOf(d) == otherDept {
			t.Fatalf("expected otherDept %d to be filtered out for PM", otherDept)
		}
	}

	// PM can add an employee of their own department to their managed project
	newMember := env.Employee(t, "new-member", pmDept)
	joinResp := env.Do(t, pmActor, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id":    newMember,
		"project_id":     projID,
		"allocation_pct": 50,
		"join_date":      "2024-02-01",
	})
	want(t, joinResp, 201)
	// and not one of another department: adding is a write on the person, so the person dimension decides
	stranger := env.Employee(t, "stranger", otherDept)
	want(t, env.Do(t, pmActor, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id":    stranger,
		"project_id":     projID,
		"allocation_pct": 50,
		"join_date":      "2024-02-01",
	}), 404)
}

func TestProjectStatusSortingAndBU(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C-SortBU")

	// Set up BU hierarchy: BU1 (root) -> TeamA (child), BU2 (root)
	bu1 := env.Department(t, "BU1", 0)
	teamA := env.Department(t, "TeamA", bu1)
	bu2 := env.Department(t, "BU2", 0)

	empInSub := env.Employee(t, "owner-sub", teamA)
	empInRoot := env.Employee(t, "owner-root", bu2)

	createWithStatus := func(name string, ownerID, buID int, status string) int {
		t.Helper()
		body := map[string]any{"client_id": client, "name": name, "bu_id": buID}
		if ownerID > 0 {
			body["owner_id"] = ownerID
		}
		r := env.Do(t, testutil.Admin, "POST", "/api/projects", body)
		want(t, r, 201)
		id := idOf(r.Map(t))
		env.Exec(t, `UPDATE projects SET status = $2 WHERE id = $1`, id, status)
		return id
	}

	pCompleted := createWithStatus("A-Completed", 0, bu1, "completed")
	pCancelled := createWithStatus("B-Cancelled", 0, bu2, "cancelled")
	pOnHold := createWithStatus("C-OnHold", 0, bu2, "on_hold")
	pPending := createWithStatus("D-Pending", 0, bu1, "pending")
	pActiveZ := createWithStatus("Z-Active", 0, bu1, "active")
	pActiveA := createWithStatus("A-Active", 0, bu2, "active")

	// 1. Default ordering: active (A-Active, Z-Active) -> pending -> on_hold -> completed -> cancelled
	page := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/projects?page_size=50", nil))
	wantOrder := []int{pActiveA, pActiveZ, pPending, pOnHold, pCompleted, pCancelled}
	if len(page.Items) != len(wantOrder) {
		t.Fatalf("expected %d projects, got %d", len(wantOrder), len(page.Items))
	}
	for i, wantID := range wantOrder {
		if gotID := idOf(page.Items[i]); gotID != wantID {
			t.Fatalf("at index %d: want project %d, got %d (status=%v, name=%v)", i, wantID, gotID, page.Items[i]["status"], page.Items[i]["name"])
		}
	}

	// 2. The BU is the one the project was created with.
	detailSub := env.Do(t, testutil.Admin, "GET", "/api/projects/"+itoa(pActiveZ), nil).Map(t)
	buMap, ok := detailSub["bu"].(map[string]any)
	if !ok || int(buMap["id"].(float64)) != bu1 || buMap["name"] != "BU1" {
		t.Fatalf("expected pActiveZ BU to be BU1 (%d), got %v", bu1, detailSub["bu"])
	}

	// 3. Filtering by bu_id returns exactly the projects attributed to it, in status order
	bu1Page := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/projects?bu_id="+itoa(bu1), nil))
	if bu1Page.Total != 3 || idOf(bu1Page.Items[0]) != pActiveZ || idOf(bu1Page.Items[1]) != pPending || idOf(bu1Page.Items[2]) != pCompleted {
		t.Fatalf("expected bu_id=%d to return [%d, %d, %d], got %v", bu1, pActiveZ, pPending, pCompleted, bu1Page.Items)
	}

	// 4. The owner's department no longer decides the BU: an owner in TeamA (under BU1) keeps a project in BU2.
	rExplicit := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{
		"client_id": client,
		"name":      "E-ExplicitBU2",
		"owner_id":  empInSub, // primary dept is under BU1
		"bu_id":     bu2,      // attributed to BU2
	})
	want(t, rExplicit, 201)
	explicitProj := rExplicit.Map(t)
	explicitID := idOf(explicitProj)
	explicitBu, ok := explicitProj["bu"].(map[string]any)
	if !ok || int(explicitBu["id"].(float64)) != bu2 {
		t.Fatalf("expected explicit bu_id=%d on create, got %v", bu2, explicitProj["bu"])
	}

	// Changing the owner does not move the project either
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(explicitID), map[string]any{
		"name": "E-ExplicitBU2", "owner_id": empInRoot,
	}), 200)
	if bu := env.Do(t, testutil.Admin, "GET", "/api/projects/"+itoa(explicitID), nil).Map(t)["bu"].(map[string]any); int(bu["id"].(float64)) != bu2 {
		t.Fatalf("changing the owner moved the project to BU %v", bu)
	}

	// Update BU from BU2 to BU1
	rUpdateBu := env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(explicitID), map[string]any{
		"name":  "E-ExplicitBU2",
		"bu_id": bu1,
	})
	want(t, rUpdateBu, 200)
	updatedDetail := env.Do(t, testutil.Admin, "GET", "/api/projects/"+itoa(explicitID), nil).Map(t)
	updatedBu, ok := updatedDetail["bu"].(map[string]any)
	if !ok || int(updatedBu["id"].(float64)) != bu1 {
		t.Fatalf("expected updated bu_id=%d, got %v", bu1, updatedDetail["bu"])
	}

	// A project is created with a BU and cannot lose it
	rNoBu := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{"client_id": client, "name": "NoBU"})
	want(t, rNoBu, 400)
	if !strings.Contains(rNoBu.String(), "REQUEST_FIELD_REQUIRED") || !strings.Contains(rNoBu.String(), "bu_id") {
		t.Fatalf("expected a missing bu_id to be a required-field error, got %s", rNoBu)
	}
	rClearBu := env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(explicitID), map[string]any{"name": "E-ExplicitBU2", "bu_id": 0})
	want(t, rClearBu, 400)
	if !strings.Contains(rClearBu.String(), "REQUEST_FIELD_REQUIRED") {
		t.Fatalf("expected clearing the bu_id to be refused, got %s", rClearBu)
	}

	// Non-root department (teamA) is rejected as bu_id with PROJECT_BU_NOT_FOUND
	rInvalidBu := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{
		"client_id": client,
		"name":      "InvalidBU",
		"bu_id":     teamA,
	})
	want(t, rInvalidBu, 400)
	if !strings.Contains(rInvalidBu.String(), "PROJECT_BU_NOT_FOUND") {
		t.Fatalf("expected PROJECT_BU_NOT_FOUND, got %s", rInvalidBu)
	}
}

func TestProjectImportPreservesInvoicePartyAndClientOwner(t *testing.T) {
	env := testutil.New(t)
	_ = env.Client(t, "C-Imp")
	_ = env.Department(t, "BU-Imp", 0)

	// 1. Import creates a project with client_owner_name and client_owner_phone
	r := env.Do(t, testutil.Admin, "POST", "/api/projects/import", map[string]any{
		"overwrite": false,
		"rows": []any{
			map[string]any{
				"name":               "P-Imp",
				"code":               "PI-1",
				"client_name":        "C-Imp",
				"bu_name":            "BU-Imp",
				"client_owner_name":  "Zhang",
				"client_owner_phone": "13800001111",
			},
		},
	})
	want(t, r, 200)
	var pid int
	_ = env.Pool.QueryRow(t.Context(), `SELECT id FROM projects WHERE code='PI-1'`).Scan(&pid)
	if pid == 0 {
		t.Fatal("expected project PI-1 to be created")
	}

	// Bind an invoice party to this project
	partyID := env.QueryInt(t, `INSERT INTO invoice_parties (name, created_by) VALUES ('Party-1', 'admin') RETURNING id`)
	env.Exec(t, `UPDATE projects SET invoice_party_id = $1 WHERE id = $2`, partyID, pid)

	// 2. Overwrite import without client_owner_name/phone preserves invoice_party_id and existing client_owner fields
	r2 := env.Do(t, testutil.Admin, "POST", "/api/projects/import", map[string]any{
		"overwrite": true,
		"rows": []any{
			map[string]any{
				"name":        "P-Imp",
				"code":        "PI-1",
				"client_name": "C-Imp",
				"bu_name":     "BU-Imp",
				"description": "Updated desc",
			},
		},
	})
	want(t, r2, 200)
	var gotParty int
	var gotOwnerName, gotOwnerPhone, gotDesc string
	_ = env.Pool.QueryRow(t.Context(), `SELECT COALESCE(invoice_party_id, 0), COALESCE(client_owner_name, ''), COALESCE(client_owner_phone, ''), COALESCE(description, '') FROM projects WHERE id = $1`, pid).Scan(&gotParty, &gotOwnerName, &gotOwnerPhone, &gotDesc)
	if gotParty != partyID || gotOwnerName != "Zhang" || gotOwnerPhone != "13800001111" || gotDesc != "Updated desc" {
		t.Fatalf("expected party=%d owner=Zhang/13800001111 desc='Updated desc', got party=%d owner=%s/%s desc=%q", partyID, gotParty, gotOwnerName, gotOwnerPhone, gotDesc)
	}
}

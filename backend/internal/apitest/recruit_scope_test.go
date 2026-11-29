//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/testutil"
)

// A user whose recruitment scope is "own" sees and touches only the candidates it entered: on every route that
// takes a candidate, somebody else's candidate is a 404 (never a 403, which would confirm it exists), and no
// list, bin or count shows it.
func TestRecruitOwnScopeHidesOthersCandidates(t *testing.T) {
	env := testutil.New(t)
	// a role like t_rec_own that may also purge
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
		VALUES ('t_own_purge', 'own+purge', '', false, 'all', 'own') ON CONFLICT (code) DO UPDATE SET data_scope=EXCLUDED.data_scope, recruit_data_scope=EXCLUDED.recruit_data_scope`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code = 't_own_purge' AND p.code IN ('recruit:view','recruit:edit','recruit:purge')
		ON CONFLICT DO NOTHING`)
	purger := env.CreateUser(t, "t-own-purge", 0, "t_own_purge")

	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	newCandidate(t, env, recA, "Mine", "13800000060", map[string]any{"job_id": job})
	theirs := newCandidate(t, env, recB, "Theirs", "13800000061", map[string]any{"job_id": job})
	adminCand := newCandidate(t, env, testutil.Admin, "AdminOwned", "13800000062", map[string]any{"job_id": job})
	binned := newCandidate(t, env, recB, "Binned", "13800000063", nil)
	want(t, env.Do(t, recB, "DELETE", cpath(binned, ""), nil), 204)
	pooled := newCandidate(t, env, recB, "Pooled", "13800000064", nil)
	want(t, env.Do(t, recB, "POST", cpath(pooled, "/to-pool"), map[string]any{}), 200)
	env.Exec(t, `UPDATE candidates SET current_status = '已入职' WHERE id = $1`, theirs)
	env.Exec(t, `UPDATE candidates SET current_status = '淘汰', rejection_reason = 'x', rejected_at = now() WHERE id = $1`, adminCand)

	// lists
	if got := listNames(t, env, recA, "?scope=all"); !sameStrings(got, []string{"Mine"}) {
		t.Fatalf("recA's list: %v", got)
	}
	if got := listNames(t, env, recA, "?creator_ids=t-rec-b&scope=all"); len(got) != 0 {
		t.Fatalf("a creator filter cannot widen the scope: %v", got)
	}
	if got := listNames(t, env, recB, "?scope=all"); !sameStrings(got, []string{"Pooled", "Theirs"}) {
		t.Fatalf("recB's list: %v", got)
	}
	if got := listNames(t, env, recView, "?scope=all"); len(got) != 4 {
		t.Fatalf("an all-scope user sees all four live candidates: %v", got)
	}
	if p := listPage(t, env.Do(t, recA, "GET", "/api/candidates/trash", nil)); p.Total != 0 {
		t.Fatalf("recA's bin shows somebody else's candidate: %v", names(p))
	}
	if p := listPage(t, env.Do(t, recB, "GET", "/api/candidates/trash", nil)); p.Total != 1 {
		t.Fatalf("recB's own bin: %v", names(p))
	}

	// counts follow the scope too
	counts := func(who testutil.Identity) (cand, onboarded float64) {
		var jobs []map[string]any
		r := env.Do(t, who, "GET", "/api/jobs", nil)
		want(t, r, 200)
		r.Decode(t, &jobs)
		return jobs[0]["candidate_count"].(float64), jobs[0]["onboarded_count"].(float64)
	}
	if c, o := counts(recA); c != 1 || o != 0 {
		t.Fatalf("recA's job counts: %v %v", c, o)
	}
	if c, o := counts(testutil.Admin); c != 3 || o != 1 {
		t.Fatalf("admin's job counts: %v %v", c, o)
	}
	var teams []map[string]any
	r := env.Do(t, recA, "GET", "/api/project-teams", nil)
	r.Decode(t, &teams)
	if teams[0]["candidate_count"].(float64) != 1 {
		t.Fatalf("team count under own scope: %v", teams[0])
	}

	// every route that names a candidate: 404 for one that is not yours, and nothing changed
	routes := []struct {
		method, suffix string
		body           any
	}{
		{"GET", "", nil},
		{"PUT", "", map[string]any{"name": "Hacked"}},
		{"DELETE", "", nil},
		{"POST", "/status", map[string]any{"status": "已入职"}},
		{"POST", "/to-pool", map[string]any{}},
		{"POST", "/recommend", map[string]any{"job_id": job}},
		{"GET", "/timeline", nil},
		{"POST", "/timeline", map[string]any{"content": "sneaky"}},
		{"DELETE", "/timeline/1", nil},
		{"POST", "/restore", nil},
		{"DELETE", "/purge", nil},
		// resume intake
		{"POST", "/rescore-stream", nil},
		{"POST", "/parse-structure-stream", nil},
		{"POST", "/reanalyze", nil},
		{"GET", "/resume-file", nil},
	}
	for _, id := range []int{theirs, adminCand, binned, pooled} {
		for _, rt := range routes {
			who := recA
			if rt.suffix == "/purge" {
				who = purger
			}
			r := env.Do(t, who, rt.method, cpath(id, rt.suffix), rt.body)
			if r.Status != 404 {
				t.Errorf("%s %s of candidate %d (not yours): want 404, got %s", rt.method, rt.suffix, id, r)
			}
		}
	}
	want(t, env.Do(t, recA, "POST", "/api/candidates/trash/restore", map[string]any{"ids": []int{binned}}), 200) // reported as failure, not an error
	want(t, env.Do(t, purger, "DELETE", "/api/candidates/trash/purge", map[string]any{"ids": []int{binned}}), 200)
	r = env.Do(t, purger, "DELETE", "/api/candidates/trash", nil)
	want(t, r, 200)
	if cstr(t, env, theirs, "name") != "Theirs" || cstr(t, env, theirs, "current_status") != "已入职" || cstr(t, env, theirs, "deleted_at") != "" ||
		cstr(t, env, binned, "deleted_at") == "" || cstr(t, env, pooled, "candidate_scope") != "pool" {
		t.Fatal("somebody else's candidates were changed")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, binned); n != 1 {
		t.Fatal("somebody else's bin entry was purged (single, batch or empty-the-bin)")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE content = 'sneaky'`); n != 0 {
		t.Fatal("a note was written on somebody else's candidate")
	}

	// the same candidate is fine for its owner, and for an all-scope writer
	want(t, env.Do(t, recB, "GET", cpath(theirs, ""), nil), 200)
	want(t, env.Do(t, full, "PUT", cpath(theirs, ""), map[string]any{"name": "Renamed"}), 200)
	want(t, env.Do(t, full, "POST", cpath(binned, "/restore"), nil), 200)
}

// The department scope: the candidates I entered, plus those entered by people of my departments (the
// sub-departments included); not those of other departments or of accounts without an employee.
func TestRecruitDepartmentScope(t *testing.T) {
	env := testutil.New(t)
	_, child, grand := env.DeptTree(t)
	other := env.Department(t, "Elsewhere", 0)
	inChild := env.Employee(t, "Boss", child)
	inGrand := env.Employee(t, "Peer", grand)
	inOther := env.Employee(t, "Stranger", other)

	me := env.CreateUser(t, "t-rec-dept", inChild, "t_rec_dept")
	peer := env.CreateUser(t, "u-peer", inGrand, "t_rec_own")
	stranger := env.CreateUser(t, "u-stranger", inOther, "t_rec_own")
	drifter := env.CreateUser(t, "u-drifter", 0, "t_rec_own") // no employee

	mineID := newCandidate(t, env, me, "Mine", "13800000070", nil)
	peerID := newCandidate(t, env, peer, "Peer's", "13800000071", nil)
	strangerID := newCandidate(t, env, stranger, "Stranger's", "13800000072", nil)
	driftID := newCandidate(t, env, drifter, "Drifter's", "13800000073", nil)
	adminID := newCandidate(t, env, testutil.Admin, "Admin's", "13800000074", nil)

	if got := listNames(t, env, me, ""); !sameStrings(got, []string{"Peer's", "Mine"}) {
		t.Fatalf("department list: %v", got)
	}
	want(t, env.Do(t, me, "GET", cpath(peerID, ""), nil), 200)
	want(t, env.Do(t, me, "PUT", cpath(peerID, ""), map[string]any{"name": "Edited"}), 200)
	want(t, env.Do(t, me, "POST", cpath(peerID, "/timeline"), map[string]any{"content": "n"}), 201)
	for _, id := range []int{strangerID, driftID, adminID} {
		want(t, env.Do(t, me, "GET", cpath(id, ""), nil), 404)
		want(t, env.Do(t, me, "PUT", cpath(id, ""), map[string]any{"name": "x"}), 404)
		want(t, env.Do(t, me, "POST", cpath(id, "/status"), map[string]any{"status": "已入职"}), 404)
	}
	// the peer (own scope) does not see the boss's candidate: the scope is not symmetric
	want(t, env.Do(t, peer, "GET", cpath(mineID, ""), nil), 404)

	// a department user without an employee still sees what it entered itself
	lone := env.CreateUser(t, "u-lone", 0, "t_rec_dept")
	loneID := newCandidate(t, env, lone, "Lone's", "13800000075", nil)
	if got := listNames(t, env, lone, ""); !sameStrings(got, []string{"Lone's"}) {
		t.Fatalf("department scope without departments: %v", got)
	}
	want(t, env.Do(t, lone, "GET", cpath(loneID, ""), nil), 200)
}

// roleWithScope creates a role whose recruit_data_scope is scope and that holds exactly the given permissions.
func roleWithScope(t *testing.T, env *testutil.Env, code, scope string, perms ...string) {
	t.Helper()
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
		VALUES ($1, $1, '', false, 'all', $2) ON CONFLICT (code) DO NOTHING`, code, scope)
	for _, p := range perms {
		env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
			WHERE r.code = $1 AND p.code = $2 ON CONFLICT DO NOTHING`, code, p)
	}
}

// A user with no recruitment role at all resolves to scope own (fail closed): the roles it holds may carry
// recruit_data_scope 'all' (the default of a new role), but that value only counts on a role that grants a
// recruit:* permission. The scope is resolved the way the middleware resolves it, and the routes stay shut.
func TestRecruitScopeFailsClosed(t *testing.T) {
	env := testutil.New(t)
	roleWithScope(t, env, "t_plain_all", "all", "employee:view")
	plain := env.CreateUser(t, "u-plain", 0, "t_plain_all")
	nobody := env.CreateUser(t, "u-no-roles", 0)
	env.Candidate(t, "Somebody", 0, "t-rec-b")

	repo := auth.NewRepository(env.Pool)
	for _, id := range []string{"u-plain", "u-no-roles", "t-none"} {
		got, err := repo.GetUserRecruitScope(t.Context(), id)
		if err != nil || got != "own" {
			t.Fatalf("%s: the recruit scope of a user without a recruitment role is own, got %q (%v)", id, got, err)
		}
	}
	// ...and the same user cannot read the candidates at all
	if r := env.Do(t, plain, "GET", "/api/candidates", nil); r.Status != 403 {
		t.Fatalf("a user without a recruit permission must get 403, got %s", r)
	}
	if r := env.Do(t, nobody, "GET", "/api/candidates", nil); r.Status != 401 { // no roles at all
		t.Fatalf("a user without roles must get 401, got %s", r)
	}
	// a custom role granted recruit:view keeps the default scope 'all' of a new role
	if got := listNames(t, env, recView, "?scope=all"); len(got) != 1 {
		t.Fatalf("all scope: %v", got)
	}
}

// A role that has no recruit:* permission does not widen the scope of the recruiting role, even though its
// recruit_data_scope is 'all': the user keeps scope own.
func TestRecruitScopeIgnoresRolesWithoutRecruitPermission(t *testing.T) {
	env := testutil.New(t)
	roleWithScope(t, env, "t_plain_all", "all", "employee:view")
	user := env.CreateUser(t, "u-two-roles", 0, "t_rec_own", "t_plain_all")
	mine := newCandidate(t, env, user, "Mine", "13800000161", nil)
	theirs := newCandidate(t, env, recB, "Theirs", "13800000162", nil)

	got, err := auth.NewRepository(env.Pool).GetUserRecruitScope(t.Context(), "u-two-roles")
	if err != nil || got != "own" {
		t.Fatalf("scope of own + a plain all role: %q (%v)", got, err)
	}
	if names := listNames(t, env, user, "?scope=all"); !sameStrings(names, []string{"Mine"}) {
		t.Fatalf("the plain role widened the list: %v", names)
	}
	want(t, env.Do(t, user, "GET", cpath(mine, ""), nil), 200)
	want(t, env.Do(t, user, "GET", cpath(theirs, ""), nil), 404)
}

// Between two recruitment roles the widest scope wins (all > department > own), whichever order they are
// granted in.
func TestRecruitScopeWidestRoleWins(t *testing.T) {
	env := testutil.New(t)
	_, child, grand := env.DeptTree(t)
	peer := env.CreateUser(t, "u-peer", env.Employee(t, "Peer", grand), "t_rec_own")
	stranger := newCandidate(t, env, recB, "Stranger's", "13800000171", nil)
	peers := newCandidate(t, env, peer, "Peer's", "13800000172", nil)

	boss := env.Employee(t, "Boss", child)
	ownAndDept := env.CreateUser(t, "u-own-dept", boss, "t_rec_own", "t_rec_dept")
	deptAndOwn := env.CreateUser(t, "u-dept-own", boss, "t_rec_dept", "t_rec_own")
	ownAndAll := env.CreateUser(t, "u-own-all", boss, "t_rec_own", "t_rec_view")
	allAndDept := env.CreateUser(t, "u-all-dept", boss, "t_rec_view", "t_rec_dept")

	for _, who := range []testutil.Identity{ownAndDept, deptAndOwn} {
		if got := listNames(t, env, who, "?scope=all"); !sameStrings(got, []string{"Peer's"}) {
			t.Fatalf("own + department is department: %v", got)
		}
		want(t, env.Do(t, who, "GET", cpath(peers, ""), nil), 200)
		want(t, env.Do(t, who, "GET", cpath(stranger, ""), nil), 404)
	}
	for _, who := range []testutil.Identity{ownAndAll, allAndDept} {
		if got := listNames(t, env, who, "?scope=all"); len(got) != 2 {
			t.Fatalf("anything + all is all: %v", got)
		}
		want(t, env.Do(t, who, "GET", cpath(stranger, ""), nil), 200)
	}
}

// A candidate keeps its department after the person who entered it left and their account was deleted: the
// manager of that department still sees it (list, detail, bin, restore, purge, empty the bin). A candidate with
// no recorded creator stays visible to scope all only.
func TestRecruitDepartmentScopeKeepsCandidatesOfDeletedCreators(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
		VALUES ('t_dept_purge', 'dept+purge', '', false, 'all', 'department') ON CONFLICT (code) DO UPDATE SET data_scope=EXCLUDED.data_scope, recruit_data_scope=EXCLUDED.recruit_data_scope`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code = 't_dept_purge' AND p.code IN ('recruit:view','recruit:edit','recruit:purge')
		ON CONFLICT DO NOTHING`)
	_, child, grand := env.DeptTree(t)
	other := env.Department(t, "Elsewhere", 0)
	manager := env.CreateUser(t, "u-manager", env.Employee(t, "Boss", child), "t_dept_purge")
	leaver := env.CreateUser(t, "u-leaver", env.Employee(t, "Leaver", grand), "t_rec_own")
	elsewhere := env.CreateUser(t, "u-elsewhere", env.Employee(t, "Away", other), "t_rec_own")

	live := newCandidate(t, env, leaver, "LeaverLive", "13800000131", nil)
	binned := newCandidate(t, env, leaver, "LeaverBinned", "13800000132", nil)
	binned2 := newCandidate(t, env, leaver, "LeaverBinned2", "13800000133", nil)
	away := newCandidate(t, env, elsewhere, "AwayLive", "13800000134", nil)
	awayBinned := newCandidate(t, env, elsewhere, "AwayBinned", "13800000135", nil)
	for _, id := range []int{binned, binned2} {
		want(t, env.Do(t, leaver, "DELETE", cpath(id, ""), nil), 204)
	}
	want(t, env.Do(t, elsewhere, "DELETE", cpath(awayBinned, ""), nil), 204)
	orphan := env.Candidate(t, "NoCreator", 0, "")
	// both accounts are deleted (the leaver's and the other department's)
	env.Exec(t, `UPDATE users SET deleted_at = now() WHERE id IN ('u-leaver', 'u-elsewhere')`)

	if got := listNames(t, env, manager, ""); !sameStrings(got, []string{"LeaverLive"}) {
		t.Fatalf("the manager's list: %v", got)
	}
	want(t, env.Do(t, manager, "GET", cpath(live, ""), nil), 200)
	want(t, env.Do(t, manager, "PUT", cpath(live, ""), map[string]any{"name": "Edited"}), 200)
	for _, id := range []int{away, orphan} {
		want(t, env.Do(t, manager, "GET", cpath(id, ""), nil), 404)
	}
	if got := names(listPage(t, env.Do(t, manager, "GET", "/api/candidates/trash", nil))); !sameStrings(got, []string{"LeaverBinned2", "LeaverBinned"}) {
		t.Fatalf("the manager's bin: %v", got)
	}
	want(t, env.Do(t, manager, "POST", cpath(binned, "/restore"), nil), 200)
	want(t, env.Do(t, manager, "DELETE", cpath(binned, ""), nil), 204)
	want(t, env.Do(t, manager, "DELETE", cpath(binned, "/purge"), nil), 204)
	r := env.Do(t, manager, "DELETE", "/api/candidates/trash", nil)
	want(t, r, 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id IN ($1, $2)`, binned, binned2); n != 0 {
		t.Fatalf("the manager could not purge the leaver's candidates: %d left", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, awayBinned); n != 1 {
		t.Fatal("the other department's bin entry was purged")
	}
	// only scope all sees a candidate without a creator
	want(t, env.Do(t, full, "GET", cpath(orphan, ""), nil), 200)
}

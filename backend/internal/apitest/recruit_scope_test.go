//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A user whose recruitment scope is "own" sees and touches only the candidates it entered: on every route that
// takes a candidate, somebody else's candidate is a 404 (never a 403, which would confirm it exists), and no
// list, bin or count shows it.
func TestRecruitOwnScopeHidesOthersCandidates(t *testing.T) {
	env := testutil.New(t)
	// a role like t_rec_own that may also purge
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
		VALUES ('t_own_purge', 'own+purge', '', false, 'all', 'own') ON CONFLICT (code) DO NOTHING`)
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

// A duplicate phone is a fact about the number, not about who may see the holder: the person entering it is
// told which candidate has it, even when that candidate is out of their scope.
func TestRecruitPhoneConflictIgnoresScope(t *testing.T) {
	env := testutil.New(t)
	theirs := newCandidate(t, env, recB, "Theirs", "13800000065", nil)
	r := env.Do(t, recA, "POST", "/api/candidates", map[string]any{"name": "Dup", "phone": "13800000065", "resume_text": "r"})
	wantErr(t, r, 409, "RECRUIT_PHONE_TAKEN")
	c, _ := errDetails(t, r)["conflict"].(map[string]any)
	if int(c["id"].(float64)) != theirs {
		t.Fatalf("conflict: %v", c)
	}
	// ...while that candidate stays unreadable for them
	want(t, env.Do(t, recA, "GET", cpath(theirs, ""), nil), 404)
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

// With no recruitment role at all, nothing is visible (fails closed): a user who only holds a permission
// through a role whose scope is all still gets all, but an unknown caller never gets an empty filter.
func TestRecruitScopeFailsClosed(t *testing.T) {
	env := testutil.New(t)
	env.Candidate(t, "Somebody", 0, "t-rec-b")
	if got := listNames(t, env, recA, "?scope=all"); len(got) != 0 {
		t.Fatalf("own scope sees: %v", got)
	}
	// a role granted recruit:view whose recruit scope is 'all' gives all; the default of a new role is all, so a
	// custom role keeps today's visibility
	if got := listNames(t, env, recView, "?scope=all"); len(got) != 1 {
		t.Fatalf("all scope: %v", got)
	}
}

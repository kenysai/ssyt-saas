//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

const (
	secretName   = "Zeta-Secret-Holder"
	genericTaken = "该手机号已被占用"
)

// phoneConflict is the conflict object of a RECRUIT_PHONE_TAKEN answer (nil when the answer carries none).
func phoneConflict(t *testing.T, r *testutil.Resp) map[string]any {
	t.Helper()
	wantErr(t, r, 409, "RECRUIT_PHONE_TAKEN")
	c, _ := errDetails(t, r)["conflict"].(map[string]any)
	return c
}

// wantNamesHolder checks the answer names the holder (id, name, phone) because the requester may see it.
func wantNamesHolder(t *testing.T, r *testutil.Resp, id int, name, phone string) {
	t.Helper()
	c := phoneConflict(t, r)
	if c == nil || int(c["id"].(float64)) != id || c["name"] != name || c["phone"] != phone {
		t.Fatalf("want the holder %d %s %s named, got %s", id, name, phone, r)
	}
}

// wantNoHolder checks the answer reveals nothing about the holder: same code, generic message, no details and
// neither the holder's name nor id anywhere in the body.
func wantNoHolder(t *testing.T, r *testutil.Resp, holderID int, message string) {
	t.Helper()
	if c := phoneConflict(t, r); c != nil {
		t.Fatalf("an out-of-scope holder must not be named: %s", r)
	}
	if d := errDetails(t, r); d != nil {
		t.Fatalf("an out-of-scope conflict must carry no details: %s", r)
	}
	if got := errMessage(t, r); got != message {
		t.Fatalf("message: want %q, got %q", message, got)
	}
	body := string(r.Body)
	if strings.Contains(body, secretName) || strings.Contains(body, "conflict") ||
		strings.Contains(body, `"id"`) || strings.Contains(body, itoa(holderID)+",") {
		t.Fatalf("the answer leaks the holder: %s", body)
	}
}

// Create and update: the 409 names the holder only when the requester may see it.
func TestRecruitPhoneConflictRespectsScope(t *testing.T) {
	env := testutil.New(t)
	mine := newCandidate(t, env, recA, "Mine", "13800000101", nil)
	theirs := newCandidate(t, env, recB, secretName, "13800000102", nil)
	pooled := newCandidate(t, env, recB, secretName+"2", "13800000103", nil)
	want(t, env.Do(t, recB, "POST", cpath(pooled, "/to-pool"), map[string]any{}), 200)
	create := func(who testutil.Identity, phone string) *testutil.Resp {
		return env.Do(t, who, "POST", "/api/candidates", map[string]any{"name": "Dup", "phone": phone, "resume_text": "r"})
	}

	// create: in scope -> named
	wantNamesHolder(t, create(recA, "13800000101"), mine, "Mine", "13800000101")
	// create: out of scope (a pipeline and a pool holder) -> generic
	wantNoHolder(t, create(recA, "13800000102"), theirs, genericTaken)
	wantNoHolder(t, create(recA, "13800000103"), pooled, genericTaken)
	// an all-scope user and an administrator see the holder
	wantNamesHolder(t, create(full, "13800000102"), theirs, secretName, "13800000102")
	wantNamesHolder(t, create(testutil.Admin, "13800000103"), pooled, secretName+"2", "13800000103")
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates`); n != 3 {
		t.Fatalf("refused creates left %d candidates", n)
	}

	// update
	other := newCandidate(t, env, recA, "Other", "13800000104", nil)
	upd := func(who testutil.Identity, phone string) *testutil.Resp {
		return env.Do(t, who, "PUT", cpath(other, ""), map[string]any{"phone": phone})
	}
	wantNamesHolder(t, upd(recA, "13800000101"), mine, "Mine", "13800000101")
	wantNoHolder(t, upd(recA, "13800000102"), theirs, genericTaken)
	wantNamesHolder(t, upd(full, "13800000102"), theirs, secretName, "13800000102")
	if cstr(t, env, other, "phone") != "13800000104" {
		t.Fatal("a refused update changed the phone")
	}
}

// The department scope decides the same way: the holder of a colleague is named, the holder of another
// department is not.
func TestRecruitPhoneConflictRespectsDepartmentScope(t *testing.T) {
	env := testutil.New(t)
	_, child, grand := env.DeptTree(t)
	other := env.Department(t, "Elsewhere", 0)
	me := env.CreateUser(t, "t-rec-dept", env.Employee(t, "Boss", child), "t_rec_dept")
	peer := env.CreateUser(t, "u-peer", env.Employee(t, "Peer", grand), "t_rec_own")
	stranger := env.CreateUser(t, "u-stranger", env.Employee(t, "Stranger", other), "t_rec_own")
	colleague := newCandidate(t, env, peer, "Colleague", "13800000111", nil)
	foreign := newCandidate(t, env, stranger, secretName, "13800000112", nil)

	create := func(phone string) *testutil.Resp {
		return env.Do(t, me, "POST", "/api/candidates", map[string]any{"name": "Dup", "phone": phone, "resume_text": "r"})
	}
	wantNamesHolder(t, create("13800000111"), colleague, "Colleague", "13800000111")
	wantNoHolder(t, create("13800000112"), foreign, genericTaken)
}

// Restore, restore-batch and the bin's duplicate flag follow the scope as well.
func TestRecruitRestoreAndBinDuplicateRespectScope(t *testing.T) {
	env := testutil.New(t)
	inScope := newCandidate(t, env, recA, "Old In", "13800000121", nil)
	outScope := newCandidate(t, env, recA, "Old Out", "13800000122", nil)
	for _, id := range []int{inScope, outScope} {
		want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
	}
	holderIn := newCandidate(t, env, recA, "Holder In", "13800000121", nil)
	holderOut := newCandidate(t, env, recB, secretName, "13800000122", nil)

	// the bin: the duplicate flag and the dup_only filter only count holders the requester may see
	p := listPage(t, env.Do(t, recA, "GET", "/api/candidates/trash", nil))
	dup := map[string]bool{}
	for _, it := range p.Items {
		dup[it["name"].(string)] = it["has_active_duplicate"].(bool)
	}
	if !dup["Old In"] || dup["Old Out"] {
		t.Fatalf("has_active_duplicate under own scope: %v", dup)
	}
	if got := names(listPage(t, env.Do(t, recA, "GET", "/api/candidates/trash?dup_only=true", nil))); !sameStrings(got, []string{"Old In"}) {
		t.Fatalf("dup_only under own scope: %v", got)
	}
	// an all-scope user sees both as duplicates
	dup = map[string]bool{}
	for _, it := range listPage(t, env.Do(t, full, "GET", "/api/candidates/trash", nil)).Items {
		dup[it["name"].(string)] = it["has_active_duplicate"].(bool)
	}
	if !dup["Old In"] || !dup["Old Out"] {
		t.Fatalf("has_active_duplicate under all scope: %v", dup)
	}

	// single restore
	wantNamesHolder(t, env.Do(t, recA, "POST", cpath(inScope, "/restore"), nil), holderIn, "Holder In", "13800000121")
	r := env.Do(t, recA, "POST", cpath(outScope, "/restore"), nil)
	wantNoHolder(t, r, holderOut, "还原失败："+genericTaken)

	// batch restore: the failure text follows the same rule
	r = env.Do(t, recA, "POST", "/api/candidates/trash/restore", map[string]any{"ids": []int{inScope, outScope}})
	want(t, r, 200)
	var res struct {
		Failures []struct {
			ID     int    `json:"id"`
			Reason string `json:"reason"`
		} `json:"failures"`
	}
	r.Decode(t, &res)
	if len(res.Failures) != 2 {
		t.Fatalf("failures: %s", r)
	}
	for _, f := range res.Failures {
		switch f.ID {
		case inScope:
			if !strings.Contains(f.Reason, "Holder In") {
				t.Errorf("an in-scope holder is named: %q", f.Reason)
			}
		case outScope:
			if f.Reason != "还原失败："+genericTaken {
				t.Errorf("an out-of-scope holder is not named: %q", f.Reason)
			}
		}
	}
	if strings.Contains(string(r.Body), secretName) {
		t.Fatalf("the batch answer leaks the holder's name: %s", r.Body)
	}
	if cstr(t, env, inScope, "deleted_at") == "" || cstr(t, env, outScope, "deleted_at") == "" {
		t.Fatal("a refused restore restored the candidate")
	}
}

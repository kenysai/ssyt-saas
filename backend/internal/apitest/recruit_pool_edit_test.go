//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func poolPath(id int) string { return cpath(id, "/pool") }

// poolRow is the reserve fields of a candidate as the database holds them.
func poolRow(t *testing.T, env *testutil.Env, id int) [7]string {
	t.Helper()
	var out [7]string
	for i, col := range []string{"reserve_reason", "reserve_direction", "reserve_tags", "reserve_note", "reserved_at", "reserved_by_user_id", "candidate_scope"} {
		out[i] = cstr(t, env, id, col)
	}
	return out
}

// Editing the reserve fields: the sent fields change (tags cleaned, null clears), the others stay, the time and the
// person of the reservation are never rewritten, and the change is written to the timeline.
func TestPoolEditChangesTheSentFieldsOnly(t *testing.T) {
	env := testutil.New(t)
	id := pooled(t, env, recA, "Edit Me", "13800000331", map[string]any{"reason": "薪资", "direction": "前端", "tags": []string{"React"}, "note": "旧备注"})
	// the reservation was made long ago by somebody else: the edit must not claim it
	env.Exec(t, `UPDATE candidates SET reserved_at = now() - interval '40 days', reserved_by_user_id = 't-rec-b' WHERE id = $1`, id)
	before := poolRow(t, env, id)
	nEvents := len(events(t, env, id))

	r := env.Do(t, recA, "PUT", poolPath(id), map[string]any{"direction": "后端", "tags": []string{" Go ", "Go", "K8s", ""}, "note": nil})
	want(t, r, 200)
	d := r.Map(t)
	if d["reserve_direction"] != "后端" || d["reserve_note"] != nil || d["reserve_reason"] != "薪资" || d["candidate_scope"] != "pool" {
		t.Fatalf("answer: %v", d)
	}
	after := poolRow(t, env, id)
	if after != [7]string{"薪资", "后端", `["Go", "K8s"]`, "", before[4], "t-rec-b", "pool"} {
		t.Fatalf("stored: %v (before %v)", after, before)
	}
	if after[4] != before[4] || after[5] != "t-rec-b" {
		t.Fatal("the edit rewrote reserved_at or reserved_by_user_id")
	}
	evs := events(t, env, id)
	if len(evs) != nEvents+1 {
		t.Fatalf("one event per edit: %v", eventTypes(evs))
	}
	last := evs[len(evs)-1]
	if last[0] != "基础信息修改" || last[4] != "t-rec-a" ||
		last[1] != "储备方向: 前端 → 后端；储备标签: React → Go、K8s；储备备注: 旧备注 → 空" {
		t.Fatalf("event: %v", last)
	}

	// null empties the tags and a text; sending the stored values again changes nothing and writes nothing
	want(t, env.Do(t, recA, "PUT", poolPath(id), map[string]any{"tags": nil, "reason": nil}), 200)
	if got := poolRow(t, env, id); got[0] != "" || got[2] != "[]" || got[1] != "后端" {
		t.Fatalf("cleared: %v", got)
	}
	n := len(events(t, env, id))
	want(t, env.Do(t, recA, "PUT", poolPath(id), map[string]any{"direction": "后端", "tags": []string{}}), 200)
	if len(events(t, env, id)) != n {
		t.Fatal("an edit that changes nothing wrote an event")
	}
}

// Anything that is not an editable pool candidate is refused, and what was refused stored nothing.
func TestPoolEditRefusals(t *testing.T) {
	env := testutil.New(t)
	pool := pooled(t, env, recA, "Pooled", "13800000341", map[string]any{"reason": "r", "direction": "前端", "tags": []string{"x"}, "note": "n"})
	pipeline := newCandidate(t, env, recA, "Pipeline", "13800000342", nil)
	binned := pooled(t, env, recA, "Binned", "13800000343", nil)
	want(t, env.Do(t, recA, "DELETE", cpath(binned, ""), nil), 204)
	snapshot := poolRow(t, env, pool)
	nEvents := len(events(t, env, pool))
	stays := func(what string) {
		t.Helper()
		if got := poolRow(t, env, pool); got != snapshot {
			t.Fatalf("%s changed the candidate: %v -> %v", what, snapshot, got)
		}
		if n := len(events(t, env, pool)); n != nEvents {
			t.Fatalf("%s wrote an event", what)
		}
	}

	wantErr(t, env.Do(t, recA, "PUT", poolPath(pipeline), map[string]any{"reason": "x"}), 400, "RECRUIT_NOT_IN_POOL")
	if cstr(t, env, pipeline, "reserve_reason") != "" || cstr(t, env, pipeline, "candidate_scope") != "pipeline" {
		t.Fatal("a pipeline candidate got reserve fields")
	}
	wantErr(t, env.Do(t, recA, "PUT", poolPath(binned), map[string]any{"reason": "x"}), 400, "RECRUIT_IN_TRASH")
	wantErr(t, env.Do(t, recA, "PUT", poolPath(99999), map[string]any{"reason": "x"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	// somebody else's pool candidate is out of recA's data scope for recB: a 404, never a 403
	wantErr(t, env.Do(t, recB, "PUT", poolPath(pool), map[string]any{"reason": "x"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	stays("a request out of scope")
	// no permission
	wantErr(t, env.Do(t, testutil.Anonymous, "PUT", poolPath(pool), map[string]any{"reason": "x"}), 401, "UNAUTHORIZED")
	if r := env.Do(t, recView, "PUT", poolPath(pool), map[string]any{"reason": "x"}); r.Status != 403 {
		t.Fatalf("view only: %s", r)
	}
	if r := env.Do(t, noPerm, "PUT", poolPath(pool), map[string]any{"reason": "x"}); r.Status != 403 {
		t.Fatalf("no permission: %s", r)
	}
	stays("a request without permission")

	// nothing sent
	wantErr(t, env.Do(t, recA, "PUT", poolPath(pool), map[string]any{}), 400, "RECRUIT_POOL_EDIT_EMPTY")
	// too long: the field is named, nothing is stored, even the valid fields sent with it
	for field, body := range map[string]map[string]any{
		"reason":    {"reason": strings.Repeat("a", 65), "note": "valid"},
		"direction": {"direction": strings.Repeat("a", 33), "note": "valid"},
		"note":      {"note": strings.Repeat("a", 2001)},
		"tags":      {"tags": []string{strings.Repeat("a", 33)}, "note": "valid"},
	} {
		r := env.Do(t, recA, "PUT", poolPath(pool), body)
		wantErr(t, r, 400, "RECRUIT_FIELD_TOO_LONG")
		if errDetails(t, r)["field"] != field {
			t.Fatalf("%s: details %v", field, errDetails(t, r))
		}
	}
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = "t" + itoa(i)
	}
	wantErr(t, env.Do(t, recA, "PUT", poolPath(pool), map[string]any{"tags": tooMany}), 400, "RECRUIT_FIELD_INVALID")
	// wrong types and a body that is not JSON
	wantErr(t, env.Do(t, recA, "PUT", poolPath(pool), map[string]any{"tags": "Go"}), 400, "REQUEST_FIELD_INVALID")
	wantErr(t, env.Do(t, recA, "PUT", poolPath(pool), "{bad"), 400, "REQUEST_BODY_INVALID")
	wantErr(t, env.Do(t, recA, "PUT", "/api/candidates/abc/pool", map[string]any{"reason": "x"}), 400, "REQUEST_PARAM_INVALID")
	stays("a refused edit")
}

// Editing is possible for a person in the pool whatever status they hold, and does not move them.
func TestPoolEditKeepsStatusAndScope(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Rejected", "13800000351", nil)
	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "薪资差距"}), 200)
	want(t, env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{"reason": "r"}), 200)
	want(t, env.Do(t, recA, "PUT", poolPath(id), map[string]any{"reason": "新原因"}), 200)
	if cstr(t, env, id, "current_status") != "淘汰" || cstr(t, env, id, "rejection_reason") != "薪资差距" || cstr(t, env, id, "candidate_scope") != "pool" {
		t.Fatal("the edit changed the status, the rejection or the scope")
	}
	if cstr(t, env, id, "reserve_reason") != "新原因" {
		t.Fatal("not edited")
	}
}

//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestRecruitTimeline(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Line", "13800000020", nil)

	r := env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": "  电话沟通，意向不错  "})
	want(t, r, 201)
	note := r.Map(t)
	if note["event_type"] != "沟通备注" || note["content"] != "电话沟通，意向不错" || note["operator_user_id"] != "t-rec-a" ||
		note["operator_name"] != "Test Recruit A" {
		t.Fatalf("note: %v", note)
	}
	want(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": "第二条"}), 201)

	r = env.Do(t, recView, "GET", cpath(id, "/timeline"), nil)
	// recView sees all candidates (scope all), newest event first
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	if len(items) != 3 || items[0]["content"] != "第二条" || items[2]["event_type"] != "候选人入库" {
		t.Fatalf("timeline: %v", items)
	}

	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": "   "}), 400, "RECRUIT_NOTE_REQUIRED")
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{}), 400, "RECRUIT_NOTE_REQUIRED")
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": strings.Repeat("字", 4001)}), 400, "RECRUIT_NOTE_TOO_LONG")
	want(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": strings.Repeat("字", 4000)}), 201)
	wantErr(t, env.Do(t, recA, "POST", cpath(999999, "/timeline"), map[string]any{"content": "x"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "GET", cpath(999999, "/timeline"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

func TestRecruitDeleteNote(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Line", "13800000021", nil)
	other := newCandidate(t, env, recA, "Other", "13800000022", nil)
	add := func(who testutil.Identity, cand int) int {
		r := env.Do(t, who, "POST", cpath(cand, "/timeline"), map[string]any{"content": "n"})
		want(t, r, 201)
		return idOf(r.Map(t))
	}
	mine, adminNote := add(recA, id), add(testutil.Admin, id)
	foreign := add(recA, other)
	created := env.QueryInt(t, `SELECT id FROM candidate_timeline_events WHERE candidate_id = $1 AND event_type = '候选人入库'`, id)
	del := func(who testutil.Identity, cand, ev int) *testutil.Resp {
		return env.Do(t, who, "DELETE", cpath(cand, "/timeline/"+itoa(ev)), nil)
	}

	// system events are not notes
	wantErr(t, del(recA, id, created), 403, "RECRUIT_NOT_A_NOTE")
	wantErr(t, del(testutil.Admin, id, created), 403, "RECRUIT_NOT_A_NOTE")
	// someone else's note: only an administrator may
	wantErr(t, del(recA, id, adminNote), 403, "RECRUIT_NOT_YOUR_NOTE")
	// an event of another candidate is not found under this one
	wantErr(t, del(recA, id, foreign), 404, "RECRUIT_EVENT_NOT_FOUND")
	wantErr(t, del(recA, id, 999999), 404, "RECRUIT_EVENT_NOT_FOUND")
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1`, id); n != 3 {
		t.Fatalf("refused deletions removed events (%d left)", n)
	}

	want(t, del(recA, id, mine), 204)
	want(t, del(testutil.Admin, id, adminNote), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1`, id); n != 1 {
		t.Fatalf("want only the created event left, got %d", n)
	}
	// an administrator can remove a note somebody else wrote
	n3 := add(recA, id)
	want(t, del(testutil.Admin, id, n3), 204)
	// a note of a system actor (no operator) is nobody's but an administrator's
	env.Exec(t, `INSERT INTO candidate_timeline_events (candidate_id, event_type, content) VALUES ($1, '沟通备注', 'system note')`, id)
	sys := env.QueryInt(t, `SELECT max(id) FROM candidate_timeline_events WHERE candidate_id = $1`, id)
	wantErr(t, del(recA, id, sys), 403, "RECRUIT_NOT_YOUR_NOTE")
	want(t, del(testutil.Admin, id, sys), 204)
	wantErr(t, env.Do(t, recA, "DELETE", cpath(id, "/timeline/abc"), nil), 400, "REQUEST_PARAM_INVALID")
}

// Like rims, the timeline of a candidate in the recycle bin can still be read and noted, and a note can be
// deleted; the owner scope still applies. Everything else on a trashed candidate keeps answering 404.
func TestRecruitTimelineOfTrashedCandidate(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Binned", "13800000151", nil)
	mine := env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": "before"})
	want(t, mine, 201)
	want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)

	// read: the history including the move to the bin
	r := env.Do(t, recView, "GET", cpath(id, "/timeline"), nil)
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	if len(items) != 3 || items[0]["event_type"] != "移入回收站" {
		t.Fatalf("timeline of a trashed candidate: %v", items)
	}
	// write a note, and delete notes under the usual rules
	r = env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": "  call later  "})
	want(t, r, 201)
	note := idOf(r.Map(t))
	if r.Map(t)["content"] != "call later" || r.Map(t)["operator_user_id"] != "t-rec-a" {
		t.Fatalf("note: %v", r.Map(t))
	}
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": " "}), 400, "RECRUIT_NOTE_REQUIRED")
	adminNote := env.Do(t, testutil.Admin, "POST", cpath(id, "/timeline"), map[string]any{"content": "admin"})
	want(t, adminNote, 201)
	wantErr(t, env.Do(t, recA, "DELETE", cpath(id, "/timeline/"+itoa(idOf(adminNote.Map(t)))), nil), 403, "RECRUIT_NOT_YOUR_NOTE")
	want(t, env.Do(t, recA, "DELETE", cpath(id, "/timeline/"+itoa(note)), nil), 204)
	if cstr(t, env, id, "deleted_at") == "" {
		t.Fatal("noting a trashed candidate must not restore it")
	}

	// the scope still applies: somebody else's trashed candidate stays invisible
	for _, rt := range []struct {
		method, suffix string
		body           any
	}{{"GET", "/timeline", nil}, {"POST", "/timeline", map[string]any{"content": "x"}}, {"DELETE", "/timeline/" + itoa(note), nil}} {
		wantErr(t, env.Do(t, recB, rt.method, cpath(id, rt.suffix), rt.body), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	}
	// and nothing else changed for a trashed candidate
	wantErr(t, env.Do(t, recA, "GET", cpath(id, ""), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{"name": "x"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "待审"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

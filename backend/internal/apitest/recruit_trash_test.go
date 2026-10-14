//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestRecruitSoftDelete(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Bye", "13800000030", nil)

	want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
	if cstr(t, env, id, "deleted_at") == "" {
		t.Fatal("not soft deleted")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, id); n != 1 {
		t.Fatal("the row must stay (soft delete)")
	}
	evs := events(t, env, id)
	if last := evs[len(evs)-1]; last[0] != "移入回收站" || last[1] != "由 Test Recruit A 移入回收站" || last[4] != "t-rec-a" {
		t.Fatalf("event: %v", last)
	}
	// gone from the list and the detail, and everything that hangs off it
	if got := listNames(t, env, recA, "?scope=all"); len(got) != 0 {
		t.Fatalf("list: %v", got)
	}
	wantErr(t, env.Do(t, recA, "GET", cpath(id, ""), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "GET", cpath(id, "/timeline"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{"name": "x"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "待审"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": "x"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": 1}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	// deleting twice, and deleting what does not exist
	wantErr(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 400, "RECRUIT_ALREADY_TRASHED")
	wantErr(t, env.Do(t, recA, "DELETE", cpath(999999, ""), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

func TestRecruitTrashList(t *testing.T) {
	env := testutil.New(t)
	a := newCandidate(t, env, recA, "Alice Old", "13800000031", nil)
	b := newCandidate(t, env, recA, "Bob Old", "13800000032", nil)
	c := newCandidate(t, env, recA, "Carol Old", "未识别", nil)
	other := newCandidate(t, env, recB, "Dave Other", "13800000033", nil)
	live := newCandidate(t, env, recA, "Live", "13800000034", nil)
	for _, id := range []int{a, b, c} {
		want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
		env.Exec(t, `UPDATE candidates SET deleted_at = now() + make_interval(secs => $2) WHERE id = $1`, id, id) // distinct, ordered
	}
	want(t, env.Do(t, recB, "DELETE", cpath(other, ""), nil), 204)
	// a live candidate re-entered Alice's number after she was deleted
	env.Exec(t, `UPDATE candidates SET phone = '13800000031' WHERE id = $1`, live)

	trash := func(who testutil.Identity, q string) page {
		return listPage(t, env.Do(t, who, "GET", "/api/candidates/trash"+q, nil))
	}
	p := trash(recA, "")
	if p.Total != 3 || !sameStrings(names(p), []string{"Carol Old", "Bob Old", "Alice Old"}) {
		t.Fatalf("recA's bin (own scope, newest deletion first): %v", names(p))
	}
	dup := map[string]bool{}
	for _, it := range p.Items {
		dup[it["name"].(string)] = it["has_active_duplicate"].(bool)
	}
	if !dup["Alice Old"] || dup["Bob Old"] || dup["Carol Old"] {
		t.Fatalf("has_active_duplicate: %v (the placeholder phone never counts)", dup)
	}
	if got := names(trash(recA, "?dup_only=true")); !sameStrings(got, []string{"Alice Old"}) {
		t.Fatalf("dup_only: %v", got)
	}
	if got := names(trash(recA, "?keyword=bob")); !sameStrings(got, []string{"Bob Old"}) {
		t.Fatalf("keyword: %v", got)
	}
	if got := names(trash(recA, "?keyword=13800000032")); !sameStrings(got, []string{"Bob Old"}) {
		t.Fatalf("keyword by phone: %v", got)
	}
	if p := trash(recA, "?page=2&page_size=2"); p.Total != 3 || len(p.Items) != 1 || p.Items[0]["name"] != "Alice Old" {
		t.Fatalf("page 2: %+v", p)
	}
	if p := trash(recA, "?page_size=1000"); p.PageSize != 100 {
		t.Fatalf("bin page size is capped at 100, got %d", p.PageSize)
	}
	if got := names(trash(testutil.Admin, "")); len(got) != 4 {
		t.Fatalf("an all-scope user sees every bin entry: %v", got)
	}
	want(t, env.Do(t, recA, "GET", "/api/candidates/trash?page=x", nil), 400)
}

func TestRecruitRestore(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Back", "13800000035", nil)

	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/restore"), nil), 400, "RECRUIT_NOT_IN_TRASH")
	want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
	r := env.Do(t, recA, "POST", cpath(id, "/restore"), nil)
	want(t, r, 200)
	if r.Map(t)["deleted_at"] != nil || cstr(t, env, id, "deleted_at") != "" {
		t.Fatal("not restored")
	}
	evs := events(t, env, id)
	if last := evs[len(evs)-1]; last[0] != "从回收站还原" || last[1] != "由 Test Recruit A 从回收站还原" {
		t.Fatalf("event: %v", last)
	}

	// somebody took the number meanwhile
	want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
	holder := newCandidate(t, env, recB, "New Holder", "13800000035", nil)
	r = env.Do(t, recA, "POST", cpath(id, "/restore"), nil)
	wantErr(t, r, 409, "RECRUIT_PHONE_TAKEN")
	c, _ := errDetails(t, r)["conflict"].(map[string]any)
	if int(c["id"].(float64)) != holder || c["name"] != "New Holder" || c["phone"] != "13800000035" {
		t.Fatalf("conflict: %v", c)
	}
	if !strings.HasPrefix(errMessage(t, r), "还原失败：手机号 13800000035 已被候选人 New Holder") {
		t.Fatalf("message: %s", errMessage(t, r))
	}
	if cstr(t, env, id, "deleted_at") == "" {
		t.Fatal("a refused restore restored the candidate")
	}
	wantErr(t, env.Do(t, recA, "POST", cpath(999999, "/restore"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")

	// the placeholder phone never conflicts
	p1 := newCandidate(t, env, recA, "NoPhone1", "未识别", nil)
	newCandidate(t, env, recA, "NoPhone2", "未识别", nil)
	want(t, env.Do(t, recA, "DELETE", cpath(p1, ""), nil), 204)
	want(t, env.Do(t, recA, "POST", cpath(p1, "/restore"), nil), 200)
}

func TestRecruitRestoreBatch(t *testing.T) {
	env := testutil.New(t)
	ok1 := newCandidate(t, env, recA, "Ok1", "13800000036", nil)
	ok2 := newCandidate(t, env, recA, "Ok2", "13800000037", nil)
	blocked := newCandidate(t, env, recA, "Blocked", "13800000038", nil)
	live := newCandidate(t, env, recA, "Live", "13800000039", nil)
	foreign := newCandidate(t, env, recB, "Foreign", "13800000040", nil)
	for _, id := range []int{ok1, ok2, blocked} {
		want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
	}
	want(t, env.Do(t, recB, "DELETE", cpath(foreign, ""), nil), 204)
	newCandidate(t, env, recA, "Squatter", "13800000038", nil)

	r := env.Do(t, recA, "POST", "/api/candidates/trash/restore", map[string]any{"ids": []int{ok1, blocked, ok1, live, 999999, foreign, ok2}})
	want(t, r, 200)
	var res struct {
		OK             bool `json:"ok"`
		RequestedCount int  `json:"requested_count"`
		Restored       int  `json:"restored"`
		Failed         int  `json:"failed"`
		Failures       []struct {
			ID     int     `json:"id"`
			Name   *string `json:"name"`
			Reason string  `json:"reason"`
		} `json:"failures"`
	}
	r.Decode(t, &res)
	if res.OK || res.RequestedCount != 6 || res.Restored != 2 || res.Failed != 4 || len(res.Failures) != 4 {
		t.Fatalf("result: %+v", res)
	}
	reasons := map[int]string{}
	for _, f := range res.Failures {
		reasons[f.ID] = f.Reason
		if f.ID == foreign && f.Name != nil {
			t.Error("the name of a candidate out of scope must not be shown")
		}
	}
	if !strings.Contains(reasons[blocked], "占用") || reasons[live] != "该候选人不在回收站" || reasons[999999] != "候选人不存在" || reasons[foreign] != "候选人不存在" {
		t.Fatalf("reasons: %v", reasons)
	}
	if cstr(t, env, ok1, "deleted_at") != "" || cstr(t, env, ok2, "deleted_at") != "" || cstr(t, env, blocked, "deleted_at") == "" || cstr(t, env, foreign, "deleted_at") == "" {
		t.Fatal("database state does not match the result")
	}
	evs := events(t, env, ok1)
	if last := evs[len(evs)-1]; last[1] != "由 Test Recruit A 从回收站批量还原" {
		t.Fatalf("batch event: %v", last)
	}
	if n := len(events(t, env, blocked)); n != 2 { // created + moved to the bin, no restore event
		t.Fatalf("a failed restore wrote an event (%d events)", n)
	}

	wantErr(t, env.Do(t, recA, "POST", "/api/candidates/trash/restore", map[string]any{"ids": []int{}}), 400, "RECRUIT_EMPTY_IDS")
	wantErr(t, env.Do(t, recA, "POST", "/api/candidates/trash/restore", map[string]any{}), 400, "RECRUIT_EMPTY_IDS")
	wantErr(t, env.Do(t, recA, "POST", "/api/candidates/trash/restore", map[string]any{"ids": make([]int, 1001)}), 400, "RECRUIT_FIELD_TOO_LONG")
}

func TestRecruitPurge(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Purge Me", "13800000041", nil)
	want(t, env.Do(t, recA, "POST", cpath(id, "/timeline"), map[string]any{"content": "n"}), 201)

	// not from the pipeline: it has to be in the bin first
	wantErr(t, env.Do(t, full, "DELETE", cpath(id, "/purge"), nil), 400, "RECRUIT_NEED_TRASH_FIRST")
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, id); n != 1 {
		t.Fatal("purge deleted a live candidate")
	}
	want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
	// the right is separate from deleting
	want(t, env.Do(t, recA, "DELETE", cpath(id, "/purge"), nil), 403)
	want(t, env.Do(t, full, "DELETE", cpath(id, "/purge"), nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, id); n != 0 {
		t.Fatal("not purged")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1`, id); n != 0 {
		t.Fatalf("the timeline survived the purge (%d events)", n)
	}
	wantErr(t, env.Do(t, full, "DELETE", cpath(id, "/purge"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

func TestRecruitPurgeBatchAndEmpty(t *testing.T) {
	env := testutil.New(t)
	var bin []int
	for i, n := range []string{"B1", "B2", "B3"} {
		id := newCandidate(t, env, recA, n, "1380000005"+itoa(i), nil)
		want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
		bin = append(bin, id)
	}
	live := newCandidate(t, env, recA, "Live", "13800000059", nil)

	r := env.Do(t, full, "DELETE", "/api/candidates/trash/purge", map[string]any{"ids": []int{bin[0], live, 999999, bin[0]}})
	want(t, r, 200)
	var res struct {
		OK             bool `json:"ok"`
		RequestedCount int  `json:"requested_count"`
		DeletedCount   int  `json:"deleted_count"`
		FailedCount    int  `json:"failed_count"`
		Failures       []struct {
			ID     int    `json:"id"`
			Reason string `json:"reason"`
		} `json:"failures"`
	}
	r.Decode(t, &res)
	if res.OK || res.RequestedCount != 3 || res.DeletedCount != 1 || res.FailedCount != 2 || len(res.Failures) != 2 {
		t.Fatalf("result: %+v", res)
	}
	if env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, live) != 1 {
		t.Fatal("a live candidate was purged")
	}
	want(t, env.Do(t, recA, "DELETE", "/api/candidates/trash/purge", map[string]any{"ids": []int{bin[1]}}), 403)
	wantErr(t, env.Do(t, full, "DELETE", "/api/candidates/trash/purge", map[string]any{"ids": []int{}}), 400, "RECRUIT_EMPTY_IDS")

	// emptying the bin leaves the live ones
	r = env.Do(t, full, "DELETE", "/api/candidates/trash", nil)
	want(t, r, 200)
	r.Decode(t, &res)
	if !res.OK || res.DeletedCount != 2 {
		t.Fatalf("empty: %+v", res)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates`); n != 1 {
		t.Fatalf("want only the live candidate left, got %d rows", n)
	}
	want(t, env.Do(t, recA, "DELETE", "/api/candidates/trash", nil), 403)
}

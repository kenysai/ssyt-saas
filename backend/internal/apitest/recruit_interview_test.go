//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Scheduling an interview: the candidate moves 待审 / 待约面 -> 面试中 and no other status moves; the timeline gets
// the interview event first and the status event after it (written by applyStatusChange, not by the interview code).
func TestInterviewScheduleMovesStatus(t *testing.T) {
	env := testutil.New(t)
	job := env.Job(t, "后端工程师", env.ProjectTeam(t, "A 项目组"))
	for _, st := range []string{"待审", "待约面", "面试中", "待录用", "待入职", "已入职", "淘汰"} {
		cid := candidateIn(t, env, "Sched-"+st, st, job)
		it := addInterview(t, env, recA, cid, nil)
		moves := st == "待审" || st == "待约面"
		want := st
		if moves {
			want = "面试中"
		}
		if got := statusOf(t, env, cid); got != want {
			t.Errorf("%s: status after scheduling is %s, want %s", st, got, want)
		}
		wantEv := [][5]string{{"面试已安排", "第 1 轮面试已安排 · " + apptBeijing + " · 面试官 王成龙", "", "", "t-rec-a"}}
		if moves {
			wantEv = append(wantEv, [5]string{"状态变更", "", st, "面试中", "t-rec-a"})
		}
		wantEvents(t, env, cid, wantEv)
		if st == "淘汰" && cstr(t, env, cid, "rejection_reason") != "先前淘汰" {
			t.Error("scheduling must not touch a rejection")
		}
		if it["result"] != "待面试" || it["round_number"] != float64(1) {
			t.Errorf("%s: %v", st, it)
		}
	}
}

func TestInterviewCreateAnswerAndSnapshot(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "A 项目组")
	jobA, jobB := env.Job(t, "后端工程师", team), env.Job(t, "前端工程师", team)
	cid := candidateIn(t, env, "Snap", "待审", jobA)
	acct := "t-none"

	it := addInterview(t, env, recA, cid, map[string]any{
		"interviewer_user_id": acct, "meeting_link": " https://meeting.tencent.com/dm/x ", "meeting_platform": "腾讯会议",
		"technical_feedback": "备注",
	})
	sameInstant(t, it["appointment_time"], apptUTC)
	for k, v := range map[string]any{
		"candidate_id": float64(cid), "round_number": float64(1), "interviewer_name": "王成龙", "interviewer_user_id": acct,
		"interviewer_user_name": nil, "result": "待面试", "technical_feedback": "备注",
		"meeting_link": "https://meeting.tencent.com/dm/x", "meeting_platform": "腾讯会议", "job_id": float64(jobA), "job_title": "后端工程师",
		"project_team_name": "A 项目组", "recorded_by_user_id": "t-rec-a", "recorded_by_name": "Test Recruit A",
		"has_feedback_token": false, "feedback_token_expiry": nil, "feedback_submitted_at": nil,
	} {
		if k == "interviewer_user_name" {
			continue // the name comes from the users table; checked below
		}
		if it[k] != v {
			t.Errorf("%s = %#v, want %#v", k, it[k], v)
		}
	}
	if it["interviewer_user_name"] == nil || it["interviewer_user_name"] == "" {
		t.Errorf("the linked account's name is part of the answer: %v", it["interviewer_user_name"])
	}
	for _, k := range []string{"token", "feedback_token"} {
		if _, ok := it[k]; ok {
			t.Errorf("the token itself must never be in an interview: key %s", k)
		}
	}
	if it["created_at"] == nil || it["updated_at"] == nil {
		t.Error("created_at and updated_at are part of the answer")
	}

	// the vacancy is the one the candidate was on when the interview was scheduled
	env.Exec(t, `UPDATE candidates SET job_id = $2 WHERE id = $1`, cid, jobB)
	second := addInterview(t, env, recA, cid, nil)
	if second["job_title"] != "前端工程师" || second["round_number"] != float64(2) {
		t.Errorf("second interview: %v", second)
	}
	list := decodeList(t, env.Do(t, recA, "GET", ipath(cid, ""), nil))
	if len(list) != 2 || list[0]["id"] != second["id"] || list[1]["id"] != it["id"] || list[1]["job_title"] != "后端工程师" {
		t.Errorf("list is latest first and each keeps its own vacancy: %v", list)
	}
}

func TestInterviewRoundNumbers(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Rounds", "待审", 0)
	round := func(extra map[string]any) float64 {
		return addInterview(t, env, recA, cid, extra)["round_number"].(float64)
	}
	if got := round(nil); got != 1 {
		t.Errorf("the first interview is round 1, got %v", got)
	}
	if got := round(nil); got != 2 {
		t.Errorf("the next is the highest + 1, got %v", got)
	}
	if got := round(map[string]any{"round_number": 5}); got != 5 {
		t.Errorf("an explicit round is kept, got %v", got)
	}
	if got := round(nil); got != 6 {
		t.Errorf("after round 5 comes 6, got %v", got)
	}
	// another candidate counts on its own
	other := candidateIn(t, env, "Rounds2", "待审", 0)
	if got := addInterview(t, env, recA, other, nil)["round_number"]; got != float64(1) {
		t.Errorf("rounds are per candidate, got %v", got)
	}
}

// Recording a result when creating: the candidate moves by the destination; the event of the interview comes
// first, the status event after it.
func TestInterviewCreateWithResult(t *testing.T) {
	env := testutil.New(t)
	type tc struct {
		name         string
		from, result string
		advance      any // nil = not sent
		wantStatus   string
	}
	cases := []tc{
		{"pass, default destination", "待审", "通过", nil, "面试中"},
		{"pass, next_round", "待约面", "通过", "next_round", "面试中"},
		{"pass, pending_offer", "面试中", "通过", "pending_offer", "待录用"},
		{"pass, keep", "待约面", "通过", "keep", "待约面"},
		{"pass, next_round pulls 待录用 back (as rims does)", "待录用", "通过", nil, "面试中"},
		{"pass, next_round pulls 已入职 back (as rims does)", "已入职", "通过", "next_round", "面试中"},
		{"pass, pending_offer from 淘汰 clears the rejection", "淘汰", "通过", "pending_offer", "待录用"},
		{"fail", "面试中", "未通过", nil, "淘汰"},
		{"fail ignores keep", "面试中", "未通过", "keep", "淘汰"},
		{"fail on a rejected candidate refreshes the reason", "淘汰", "未通过", nil, "淘汰"},
		{"no-show", "面试中", "爽约", nil, "面试中"},
		{"on hold", "待审", "待定", nil, "待审"},
		{"on hold, pending_offer is ignored", "待约面", "待定", "pending_offer", "待约面"},
	}
	for _, c := range cases {
		cid := candidateIn(t, env, "Res", c.from, 0)
		extra := map[string]any{"result": c.result, "interviewer_name": "林冠中"}
		if c.advance != nil {
			extra["advance_to"] = c.advance
		}
		it := addInterview(t, env, recA, cid, extra)
		if got := statusOf(t, env, cid); got != c.wantStatus {
			t.Errorf("%s: status %s, want %s", c.name, got, c.wantStatus)
		}
		if it["result"] != c.result {
			t.Errorf("%s: result %v", c.name, it["result"])
		}
		wantEv := [][5]string{{"面试结果录入", "第 1 轮 · 林冠中 · " + c.result, "", "", "t-rec-a"}}
		switch {
		case c.result == "未通过" && c.from != "淘汰":
			wantEv = append(wantEv, [5]string{"状态变更", "淘汰原因：面试未通过；备注：第1轮面试未通过", c.from, "淘汰", "t-rec-a"})
		case c.wantStatus != c.from:
			wantEv = append(wantEv, [5]string{"状态变更", "", c.from, c.wantStatus, "t-rec-a"})
		}
		wantEvents(t, env, cid, wantEv)
		if c.result == "未通过" {
			if cstr(t, env, cid, "rejection_reason") != "面试未通过" || cstr(t, env, cid, "rejection_note") != "第1轮面试未通过" ||
				cstr(t, env, cid, "rejected_by_user_id") != "t-rec-a" || cstr(t, env, cid, "rejected_at") == "" {
				t.Errorf("%s: the rejection is not recorded", c.name)
			}
		} else if c.wantStatus != "淘汰" && cstr(t, env, cid, "rejection_reason") != "" {
			t.Errorf("%s: leaving 淘汰 must clear the rejection", c.name)
		}
	}
}

func TestInterviewCreateValidation(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Valid", "待审", 0)
	env.Exec(t, `INSERT INTO users (id, name, status) VALUES ('t-inactive', 'Gone Inactive', 'inactive')`)
	env.Exec(t, `INSERT INTO users (id, name, status, deleted_at) VALUES ('t-removed', 'Gone Deleted', 'active', now())`)
	bad := func(name string, extra map[string]any, status int, code string, details map[string]any) coded {
		return coded{name: name, id: recA, method: "POST", path: ipath(cid, ""), body: interviewBody(extra), status: status, code: code, details: details}
	}
	field := func(f string) map[string]any { return map[string]any{"field": f} }
	runCoded(t, env, []coded{
		bad("no interviewer", map[string]any{"interviewer_name": ""}, 400, "RECRUIT_INTERVIEWER_REQUIRED", nil),
		bad("blank interviewer", map[string]any{"interviewer_name": "   "}, 400, "RECRUIT_INTERVIEWER_REQUIRED", nil),
		bad("interviewer too long", map[string]any{"interviewer_name": strings.Repeat("字", 65)}, 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "interviewer_name", "max": float64(64)}),
		{name: "no appointment", id: recA, method: "POST", path: ipath(cid, ""), body: map[string]any{"interviewer_name": "A"}, status: 400, code: "RECRUIT_APPOINTMENT_REQUIRED"},
		bad("blank appointment", map[string]any{"appointment_time": " "}, 400, "RECRUIT_APPOINTMENT_REQUIRED", nil),
		bad("appointment without a zone", map[string]any{"appointment_time": "2026-06-01T10:00:00"}, 400, "RECRUIT_FIELD_INVALID", field("appointment_time")),
		bad("appointment a date only", map[string]any{"appointment_time": "2026-06-01"}, 400, "RECRUIT_FIELD_INVALID", field("appointment_time")),
		bad("appointment garbage", map[string]any{"appointment_time": "tomorrow"}, 400, "RECRUIT_FIELD_INVALID", field("appointment_time")),
		bad("appointment in year 1", map[string]any{"appointment_time": "0001-06-01T10:00:00Z"}, 400, "RECRUIT_FIELD_INVALID", field("appointment_time")),
		bad("appointment far in the future", map[string]any{"appointment_time": "9999-06-01T10:00:00Z"}, 400, "RECRUIT_FIELD_INVALID", field("appointment_time")),
		bad("round 0", map[string]any{"round_number": 0}, 400, "RECRUIT_FIELD_INVALID", field("round_number")),
		bad("round negative", map[string]any{"round_number": -1}, 400, "RECRUIT_FIELD_INVALID", field("round_number")),
		bad("unknown result", map[string]any{"result": "保留"}, 400, "RECRUIT_FIELD_INVALID", field("result")),
		bad("unknown destination", map[string]any{"result": "通过", "advance_to": "offer"}, 400, "RECRUIT_FIELD_INVALID", field("advance_to")),
		bad("unknown destination on a pending interview is refused too", map[string]any{"advance_to": "x"}, 400, "RECRUIT_FIELD_INVALID", field("advance_to")),
		bad("javascript link", map[string]any{"meeting_link": "javascript:alert(1)"}, 400, "RECRUIT_FIELD_INVALID", field("meeting_link")),
		bad("data link", map[string]any{"meeting_link": "data:text/html;base64,AAAA"}, 400, "RECRUIT_FIELD_INVALID", field("meeting_link")),
		bad("link without a scheme", map[string]any{"meeting_link": "meeting.tencent.com/x"}, 400, "RECRUIT_FIELD_INVALID", field("meeting_link")),
		bad("link too long", map[string]any{"meeting_link": "https://a.example/" + strings.Repeat("a", 500)}, 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "meeting_link", "max": float64(512)}),
		bad("platform too long", map[string]any{"meeting_platform": strings.Repeat("a", 33)}, 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "meeting_platform", "max": float64(32)}),
		bad("feedback too long", map[string]any{"technical_feedback": strings.Repeat("字", 10001)}, 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "technical_feedback", "max": float64(10000)}),
		bad("unknown account", map[string]any{"interviewer_user_id": "nobody"}, 400, "RECRUIT_FIELD_INVALID", field("interviewer_user_id")),
		bad("inactive account", map[string]any{"interviewer_user_id": "t-inactive"}, 400, "RECRUIT_FIELD_INVALID", field("interviewer_user_id")),
		bad("deleted account", map[string]any{"interviewer_user_id": "t-removed"}, 400, "RECRUIT_FIELD_INVALID", field("interviewer_user_id")),
		bad("name as a number", map[string]any{"interviewer_name": 5}, 400, "REQUEST_FIELD_INVALID", field("interviewer_name")),
		{name: "not JSON", id: recA, method: "POST", path: ipath(cid, ""), body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "candidate id", id: recA, method: "POST", path: "/api/candidates/abc/interviews", body: interviewBody(nil), status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
	})
	if n := interviewCount(t, env, cid); n != 0 {
		t.Errorf("refused requests stored %d interviews", n)
	}
	if statusOf(t, env, cid) != "待审" {
		t.Error("a refused request moved the candidate")
	}
	if len(events(t, env, cid)) != 0 {
		t.Error("a refused request wrote to the timeline")
	}

	// what is accepted: an empty link or platform is none; a link in any case; a zone other than UTC
	ok := addInterview(t, env, recA, cid, map[string]any{"meeting_link": " ", "meeting_platform": "", "appointment_time": "2026-06-01T10:00:00+08:00", "interviewer_user_id": ""})
	sameInstant(t, ok["appointment_time"], apptUTC)
	if ok["meeting_link"] != nil || ok["meeting_platform"] != nil || ok["interviewer_user_id"] != nil {
		t.Errorf("empty means none: %v", ok)
	}
	addInterview(t, env, recA, cid, map[string]any{"meeting_link": "HTTPS://Meet.Example.com/x", "round_number": 9})
	// rims' override fields are accepted and ignored
	addInterview(t, env, recA, cid, map[string]any{"override_gate": true, "override_reason": "x"})
}

// An interview of a candidate in the talent pool is refused and nothing is stored.
func TestInterviewPoolCandidateCannotBeScheduled(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Pooled", "待审", 0)
	want(t, env.Do(t, recA, "POST", cpath(cid, "/to-pool"), map[string]any{}), 200)
	before := len(events(t, env, cid))
	wantErr(t, env.Do(t, recA, "POST", ipath(cid, ""), interviewBody(nil)), 400, "RECRUIT_POOL_NO_INTERVIEW")
	wantErr(t, env.Do(t, recA, "POST", ipath(cid, ""), interviewBody(map[string]any{"result": "通过"})), 400, "RECRUIT_POOL_NO_INTERVIEW")
	if interviewCount(t, env, cid) != 0 || len(events(t, env, cid)) != before || statusOf(t, env, cid) != "待审" {
		t.Error("a refused interview left something behind")
	}
}

// Editing: the result that really changes is written to the timeline, and the candidate moves only when the
// request or the pending -> concrete rule says so.
func TestInterviewUpdateBranches(t *testing.T) {
	env := testutil.New(t)
	newPending := func(status string) (cid, iid int) {
		cid = candidateIn(t, env, "Upd", status, 0)
		iid = idOf(addInterview(t, env, recA, cid, nil))
		setStatus(t, env, cid, status) // scheduling moved the candidate; start the edit from the status under test
		env.Exec(t, `DELETE FROM candidate_timeline_events WHERE candidate_id = $1`, cid)
		return
	}
	put := func(cid, iid int, body map[string]any) *testutil.Resp {
		return env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), body)
	}

	t.Run("pending to pass: next_round by default", func(t *testing.T) {
		cid, iid := newPending("待约面")
		r := put(cid, iid, map[string]any{"result": "通过", "technical_feedback": "很好"})
		want(t, r, 200)
		if m := r.Map(t); m["result"] != "通过" || m["technical_feedback"] != "很好" {
			t.Errorf("answer: %v", m)
		}
		if statusOf(t, env, cid) != "面试中" {
			t.Errorf("status %s", statusOf(t, env, cid))
		}
		wantEvents(t, env, cid, [][5]string{
			{"面试结果录入", "第 1 轮 · 王成龙 · 通过", "", "", "t-rec-a"},
			{"状态变更", "", "待约面", "面试中", "t-rec-a"},
		})
	})
	t.Run("pending to pass: pending_offer", func(t *testing.T) {
		cid, iid := newPending("面试中")
		want(t, put(cid, iid, map[string]any{"result": "通过", "advance_to": "pending_offer"}), 200)
		if statusOf(t, env, cid) != "待录用" {
			t.Errorf("status %s", statusOf(t, env, cid))
		}
	})
	t.Run("pending to pass: keep", func(t *testing.T) {
		cid, iid := newPending("待约面")
		want(t, put(cid, iid, map[string]any{"result": "通过", "advance_to": "keep"}), 200)
		if statusOf(t, env, cid) != "待约面" {
			t.Errorf("status %s", statusOf(t, env, cid))
		}
		wantEvents(t, env, cid, [][5]string{{"面试结果录入", "第 1 轮 · 王成龙 · 通过", "", "", "t-rec-a"}})
	})
	t.Run("pending to fail rejects", func(t *testing.T) {
		cid, iid := newPending("面试中")
		want(t, put(cid, iid, map[string]any{"result": "未通过"}), 200)
		if statusOf(t, env, cid) != "淘汰" || cstr(t, env, cid, "rejection_reason") != "面试未通过" || cstr(t, env, cid, "rejection_note") != "第1轮面试未通过" ||
			cstr(t, env, cid, "rejected_by_user_id") != "t-rec-a" {
			t.Error("the candidate is not rejected as an interview failure")
		}
		wantEvents(t, env, cid, [][5]string{
			{"面试结果录入", "第 1 轮 · 王成龙 · 未通过", "", "", "t-rec-a"},
			{"状态变更", "淘汰原因：面试未通过；备注：第1轮面试未通过", "面试中", "淘汰", "t-rec-a"},
		})
	})
	t.Run("pending to no-show or on hold: written, nobody moves", func(t *testing.T) {
		for _, res := range []string{"爽约", "待定"} {
			cid, iid := newPending("面试中")
			want(t, put(cid, iid, map[string]any{"result": res}), 200)
			if statusOf(t, env, cid) != "面试中" {
				t.Errorf("%s: status %s", res, statusOf(t, env, cid))
			}
			wantEvents(t, env, cid, [][5]string{{"面试结果录入", "第 1 轮 · 王成龙 · " + res, "", "", "t-rec-a"}})
		}
	})
	t.Run("one concrete result into another moves nobody without advance_to", func(t *testing.T) {
		cid, iid := newPending("面试中")
		want(t, put(cid, iid, map[string]any{"result": "通过", "advance_to": "pending_offer"}), 200)
		want(t, put(cid, iid, map[string]any{"result": "未通过"}), 200)
		if statusOf(t, env, cid) != "待录用" {
			t.Errorf("通过 -> 未通过 must not reject by itself: %s", statusOf(t, env, cid))
		}
		got := eventTypes(events(t, env, cid))
		if !sameStrings(got, []string{"面试结果录入", "状态变更", "面试结果录入"}) {
			t.Errorf("events %v", got)
		}
		// and with advance_to it does
		want(t, put(cid, iid, map[string]any{"result": "通过", "advance_to": "keep"}), 200)
		want(t, put(cid, iid, map[string]any{"result": "未通过", "advance_to": "next_round"}), 200)
		if statusOf(t, env, cid) != "淘汰" {
			t.Errorf("an explicit destination applies the result: %s", statusOf(t, env, cid))
		}
	})
	t.Run("the same result again writes nothing and moves nobody", func(t *testing.T) {
		cid, iid := newPending("面试中")
		want(t, put(cid, iid, map[string]any{"result": "通过", "advance_to": "keep"}), 200)
		before := len(events(t, env, cid))
		want(t, put(cid, iid, map[string]any{"result": "通过", "advance_to": "pending_offer", "technical_feedback": "补充"}), 200)
		if len(events(t, env, cid)) != before || statusOf(t, env, cid) != "面试中" {
			t.Error("an unchanged result is not an event")
		}
		if istr(t, env, iid, "technical_feedback") != "补充" {
			t.Error("the feedback text is still saved")
		}
	})
	t.Run("back to pending writes nothing", func(t *testing.T) {
		cid, iid := newPending("面试中")
		want(t, put(cid, iid, map[string]any{"result": "爽约"}), 200)
		before := len(events(t, env, cid))
		want(t, put(cid, iid, map[string]any{"result": "待面试"}), 200)
		if len(events(t, env, cid)) != before || istr(t, env, iid, "result") != "待面试" {
			t.Error("going back to 待面试 only changes the interview")
		}
	})
	t.Run("only the fields sent change; null clears; who recorded it is the editor", func(t *testing.T) {
		cid, iid := newPending("面试中")
		want(t, put(cid, iid, map[string]any{"meeting_link": "https://zoom.us/j/1", "meeting_platform": "Zoom", "technical_feedback": "keep me"}), 200)
		r := env.Do(t, testutil.Admin, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"interviewer_name": " 新面试官 ", "meeting_link": nil})
		want(t, r, 200)
		m := r.Map(t)
		if m["interviewer_name"] != "新面试官" || m["meeting_link"] != nil || m["meeting_platform"] != "Zoom" || m["technical_feedback"] != "keep me" {
			t.Errorf("partial update: %v", m)
		}
		if m["recorded_by_user_id"] != "dev_user" || m["round_number"] != float64(1) {
			t.Errorf("recorded_by is the editor, the round is untouched: %v", m)
		}
		sameInstant(t, m["appointment_time"], apptUTC)
		// a new time, round and result in one request; the event names the new interviewer and round
		want(t, put(cid, iid, map[string]any{"appointment_time": "2026-07-01T09:30:00+08:00", "round_number": 3, "result": "待定"}), 200)
		got := events(t, env, cid)
		if len(got) != 1 || got[0][1] != "第 3 轮 · 新面试官 · 待定" {
			t.Errorf("events %v", got)
		}
		if istr(t, env, iid, "appointment_time") == "" || istr(t, env, iid, "round_number") != "3" {
			t.Error("the new time and round are stored")
		}
	})
	t.Run("an empty edit still records the editor", func(t *testing.T) {
		cid, iid := newPending("面试中")
		env.Exec(t, `UPDATE interviews SET recorded_by_user_id = 'someone-else' WHERE id = $1`, iid)
		want(t, put(cid, iid, map[string]any{}), 200)
		if istr(t, env, iid, "recorded_by_user_id") != "t-rec-a" {
			t.Error("recorded_by follows the last editor")
		}
	})
	t.Run("the linked account", func(t *testing.T) {
		cid, iid := newPending("面试中")
		want(t, put(cid, iid, map[string]any{"interviewer_user_id": "t-none"}), 200)
		if istr(t, env, iid, "interviewer_user_id") != "t-none" {
			t.Error("account not stored")
		}
		// the user is deactivated later: sending the same account again is fine, a different dead one is not
		env.Exec(t, `UPDATE users SET status = 'inactive' WHERE id = 't-none'`)
		want(t, put(cid, iid, map[string]any{"interviewer_user_id": "t-none", "technical_feedback": "x"}), 200)
		env.Exec(t, `INSERT INTO users (id, name, status) VALUES ('t-inactive', 'Gone Inactive', 'inactive')`)
		wantErr(t, put(cid, iid, map[string]any{"interviewer_user_id": "t-inactive"}), 400, "RECRUIT_FIELD_INVALID")
		if istr(t, env, iid, "interviewer_user_id") != "t-none" {
			t.Error("a refused account must not be stored")
		}
		// null clears it
		want(t, put(cid, iid, map[string]any{"interviewer_user_id": nil}), 200)
		if istr(t, env, iid, "interviewer_user_id") != "" {
			t.Error("null clears the account")
		}
	})
}

func TestInterviewUpdateValidation(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "UpdValid", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, map[string]any{"meeting_link": "https://zoom.us/j/1"}))
	path := ipath(cid, "/"+itoa(iid))
	before := events(t, env, cid)
	field := func(f string) map[string]any { return map[string]any{"field": f} }
	bad := func(name string, body map[string]any, code string, details map[string]any) coded {
		return coded{name: name, id: recA, method: "PUT", path: path, body: body, status: 400, code: code, details: details}
	}
	runCoded(t, env, []coded{
		bad("blank interviewer", map[string]any{"interviewer_name": " "}, "RECRUIT_INTERVIEWER_REQUIRED", nil),
		bad("null interviewer", map[string]any{"interviewer_name": nil}, "RECRUIT_INTERVIEWER_REQUIRED", nil),
		bad("blank appointment", map[string]any{"appointment_time": ""}, "RECRUIT_APPOINTMENT_REQUIRED", nil),
		bad("null appointment", map[string]any{"appointment_time": nil}, "RECRUIT_APPOINTMENT_REQUIRED", nil),
		bad("appointment without a zone", map[string]any{"appointment_time": "2026-06-01 10:00:00"}, "RECRUIT_FIELD_INVALID", field("appointment_time")),
		bad("round 0", map[string]any{"round_number": 0}, "RECRUIT_FIELD_INVALID", field("round_number")),
		bad("null round", map[string]any{"round_number": nil}, "RECRUIT_FIELD_INVALID", field("round_number")),
		bad("unknown result", map[string]any{"result": "保留"}, "RECRUIT_FIELD_INVALID", field("result")),
		bad("null result", map[string]any{"result": nil}, "RECRUIT_FIELD_INVALID", field("result")),
		bad("unknown destination", map[string]any{"result": "通过", "advance_to": "x"}, "RECRUIT_FIELD_INVALID", field("advance_to")),
		bad("javascript link", map[string]any{"meeting_link": "javascript:alert(1)"}, "RECRUIT_FIELD_INVALID", field("meeting_link")),
		bad("link too long", map[string]any{"meeting_link": "https://a.example/" + strings.Repeat("a", 500)}, "RECRUIT_FIELD_TOO_LONG", field("meeting_link")),
		bad("platform too long", map[string]any{"meeting_platform": strings.Repeat("a", 33)}, "RECRUIT_FIELD_TOO_LONG", field("meeting_platform")),
		bad("feedback too long", map[string]any{"technical_feedback": strings.Repeat("a", 10001)}, "RECRUIT_FIELD_TOO_LONG", field("technical_feedback")),
		bad("unknown account", map[string]any{"interviewer_user_id": "nobody"}, "RECRUIT_FIELD_INVALID", field("interviewer_user_id")),
		bad("a good field next to a bad one changes nothing", map[string]any{"technical_feedback": "changed", "result": "保留"}, "RECRUIT_FIELD_INVALID", field("result")),
		{name: "not JSON", id: recA, method: "PUT", path: path, body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "interview id", id: recA, method: "PUT", path: ipath(cid, "/abc"), body: map[string]any{}, status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "iid"}},
	})
	if istr(t, env, iid, "technical_feedback") != "" || istr(t, env, iid, "result") != "待面试" || istr(t, env, iid, "meeting_link") != "https://zoom.us/j/1" {
		t.Error("a refused edit changed the interview")
	}
	if got := events(t, env, cid); len(got) != len(before) {
		t.Errorf("a refused edit wrote events: %v", got)
	}
}

func TestInterviewDelete(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Del", "面试中", 0)
	del := func(iid int) *testutil.Resp { return env.Do(t, recA, "DELETE", ipath(cid, "/"+itoa(iid)), nil) }
	exists := func(iid int) bool { return env.QueryInt(t, `SELECT count(*) FROM interviews WHERE id = $1`, iid) == 1 }
	setResult := func(iid int, result string) {
		want(t, env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"result": result, "advance_to": "keep"}), 200)
	}

	for _, res := range []string{"待面试", "爽约", "待定"} {
		iid := idOf(addInterview(t, env, recA, cid, nil))
		if res != "待面试" {
			setResult(iid, res)
		}
		before := len(events(t, env, cid))
		want(t, del(iid), 204)
		if exists(iid) {
			t.Errorf("%s: the interview is still there", res)
		}
		if len(events(t, env, cid)) != before {
			t.Errorf("%s: deleting writes no timeline event (the audit log has the request)", res)
		}
	}
	for _, res := range []string{"通过", "未通过"} {
		iid := idOf(addInterview(t, env, recA, cid, nil))
		setResult(iid, res)
		wantErr(t, del(iid), 400, "RECRUIT_INTERVIEW_LOCKED")
		if !exists(iid) {
			t.Errorf("%s: a locked interview was deleted", res)
		}
		// correcting it by an edit makes it deletable
		setResult(iid, "待定")
		want(t, del(iid), 204)
	}
	wantErr(t, del(999999), 404, "RECRUIT_INTERVIEW_NOT_FOUND")
	wantErr(t, del(999999), 404, "RECRUIT_INTERVIEW_NOT_FOUND")
}

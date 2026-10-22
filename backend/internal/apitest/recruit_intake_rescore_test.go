//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

func streamPost(t *testing.T, env *testutil.Env, who testutil.Identity, id int, suffix string) (*testutil.Resp, []sseEvent) {
	t.Helper()
	r := env.Do(t, who, "POST", cpath(id, suffix), nil)
	if r.Status != 200 {
		return r, nil
	}
	return r, parseSSE(t, r)
}

// snapshot of everything an analysis writes, to see that a failed rescore left it alone.
func analysisColumns(t *testing.T, env *testutil.Env, id int) string {
	t.Helper()
	return strings.Join([]string{cstr(t, env, id, "ai_match_score"), cstr(t, env, id, "ai_parsed_info"), cstr(t, env, id, "ai_mandatory_check"),
		cstr(t, env, id, "skill_assessment"), cstr(t, env, id, "analysis_status"), cstr(t, env, id, "analysis_error")}, "|")
}

// rescore-stream writes the score, the must-have verdict and the skills (rims' version overwrote the verdict with
// "all met"), shows its progress, and leaves the experience alone.
func TestRescoreStreamWritesScoreMandatoryAndSkills(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-4001")
	env.Exec(t, `UPDATE candidates SET ai_match_score = 40, ai_parsed_info = '{"total_score":40}', skill_assessment = '[]',
		ai_mandatory_check = '{"passed":false,"items":[{"requirement":"旧条件","met":false,"evidence":"旧证据"}],"summary":"旧结论"}' WHERE id = $1`, id)
	work := cstr(t, env, id, "work_experience")
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindAnalyze {
			return &fakeai.Reply{Content: `{"mandatory":{"passed":false,"items":[{"requirement":"本科以上学历","met":true,"evidence":"本科"},{"requirement":"3年以上 Go 经验","met":false,"evidence":"仅 1 年"}],"summary":"Go 年限不足"},
				"score":{"total_score":57,"dimensions":{"tech_match":50,"background_match":60,"stability_match":62},"core_advantages":["a"],"risk_warnings":["b"],"interview_suggestions":"1. x"},
				"skills":[{"skill":"Go","level":"了解"},{"skill":"Redis","level":"熟悉"}]}`}
		}
		return nil
	})

	r, evs := streamPost(t, env, recA, id, "/rescore-stream")
	if got := collapse(stagesOf(evs)); strings.Join(got, ",") != "open,init,calling,delta,parsing,done,saved" {
		t.Fatalf("events: %v (%s)", got, r.Body)
	}
	if o := firstEvent(evs, "open"); int(o["candidate_id"].(float64)) != id || o.str("candidate_name") != "张三" {
		t.Errorf("open: %v", o)
	}
	if c := firstEvent(evs, "calling"); c.str("model") != "fake-model" {
		t.Errorf("calling: %v", c)
	}
	res := firstEvent(evs, "done")["result"].(map[string]any)
	if res["score"].(map[string]any)["total_score"].(float64) != 57 || len(res["skills"].([]any)) != 2 {
		t.Errorf("done result: %v", res)
	}
	if s := firstEvent(evs, "saved"); s["total_score"].(float64) != 57 || s.str("msg") != "评分已写入数据库" {
		t.Errorf("saved: %v", s)
	}
	if cstr(t, env, id, "ai_match_score") != "57" || cstr(t, env, id, "ai_parsed_info->>'total_score'") != "57" || cstr(t, env, id, "analysis_status") != "done" {
		t.Errorf("%s", analysisState(t, env, id))
	}
	if cstr(t, env, id, "ai_mandatory_check->>'passed'") != "false" || !strings.Contains(cstr(t, env, id, "ai_mandatory_check"), "仅 1 年") || strings.Contains(cstr(t, env, id, "ai_mandatory_check"), "旧条件") {
		t.Errorf("the must-have verdict is the new one: %s", cstr(t, env, id, "ai_mandatory_check"))
	}
	if !strings.Contains(cstr(t, env, id, "skill_assessment"), "Redis") {
		t.Errorf("skills: %s", cstr(t, env, id, "skill_assessment"))
	}
	if cstr(t, env, id, "work_experience") != work {
		t.Error("a rescore does not touch the experience")
	}
	c := env.FakeAI.Calls()
	if last := c[len(c)-1]; last.Kind != fakeai.KindAnalyze || !last.Stream || !last.JSONMode {
		t.Errorf("a rescore streams the analysis master: %+v", last)
	}
}

// A failed rescore keeps what the candidate had: no random or made-up score, no wiped verdict.
func TestRescoreStreamFailureKeepsThePreviousResults(t *testing.T) {
	cases := map[string]struct {
		setup func(env *testutil.Env)
		code  string
	}{
		"empty skeleton": {func(env *testutil.Env) { env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeEmpty, 0) }, "RECRUIT_AI_EMPTY"},
		"provider error": {func(env *testutil.Env) { env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeError, 0) }, "RECRUIT_AI_FAILED"},
		"no total_score": {func(env *testutil.Env) {
			env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
				if r.Kind == fakeai.KindAnalyze {
					return &fakeai.Reply{Content: `{"mandatory":{"passed":true,"items":[]},"score":{"core_advantages":["x"]},"skills":[{"skill":"Go","level":"熟悉"}]}`}
				}
				return nil
			})
		}, "RECRUIT_AI_EMPTY"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := testutil.New(t)
			job := intakeJob(t, env, "后端工程师")
			id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-4011")
			before := analysisColumns(t, env, id)
			tc.setup(env)
			r, evs := streamPost(t, env, recA, id, "/rescore-stream")
			wantStreamError(t, evs, tc.code)
			if firstEvent(evs, "saved") != nil || firstEvent(evs, "done") != nil {
				t.Errorf("a failed rescore reports no result: %v", stagesOf(evs))
			}
			if strings.Contains(string(r.Body), "fake provider") {
				t.Error("the provider's text must not reach the client")
			}
			if after := analysisColumns(t, env, id); after != before {
				t.Errorf("a failed rescore must not change the results:\nbefore %s\nafter  %s", before, after)
			}
			if n := len(events(t, env, id)); n != 1 {
				t.Errorf("no failure note on a rescore: %d events", n)
			}
		})
	}
}

// While an analysis is queued or running the rescore is refused (409): two writers of the same results would
// overwrite each other.
func TestRescoreIsRefusedDuringAnAnalysis(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	r := env.Do(t, recA, "POST", cpath(id, "/rescore-stream"), nil)
	wantErr(t, r, 409, "RECRUIT_ANALYSIS_IN_PROGRESS")
	if ct := r.Header.Get("Content-Type"); strings.Contains(ct, "event-stream") {
		t.Error("a refusal before the stream opens is a JSON error, not a stream")
	}
	if len(env.FakeAI.Calls()) != 0 || cstr(t, env, id, "analysis_status") != "analyzing" {
		t.Error("nothing happened")
	}
	// a leased one too
	env.Exec(t, `UPDATE candidates SET analysis_lease_until = now() + interval '5 minutes' WHERE id = $1`, id)
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/rescore-stream"), nil), 409, "RECRUIT_ANALYSIS_IN_PROGRESS")
}

// A result that arrives after the candidate was queued afresh (a re-upload during the stream) is not stored.
func TestRescoreResultIsDroppedWhenTheCandidateChangedMeanwhile(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-4021")
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindAnalyze {
			env.Exec(t, `UPDATE candidates SET analysis_status = 'analyzing', analysis_generation = analysis_generation + 1, ai_match_score = 0, ai_parsed_info = '{}' WHERE id = $1`, id)
			return &fakeai.Reply{Content: analyzeReplyWith(99)}
		}
		return nil
	})
	_, evs := streamPost(t, env, recA, id, "/rescore-stream")
	wantStreamError(t, evs, "RECRUIT_ANALYSIS_IN_PROGRESS")
	if cstr(t, env, id, "ai_match_score") != "0" || cstr(t, env, id, "analysis_status") != "analyzing" {
		t.Errorf("the stale rescore (99) must not be stored: %s", analysisState(t, env, id))
	}
}

// parse-structure writes the work and project experience only.
func TestParseStructureStreamWritesTheExperienceOnly(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-4031")
	env.Exec(t, `UPDATE candidates SET work_experience = '[]', project_experience = '[]' WHERE id = $1`, id)
	scoreCols := analysisColumns(t, env, id)

	r, evs := streamPost(t, env, recA, id, "/parse-structure-stream")
	if got := collapse(stagesOf(evs)); strings.Join(got, ",") != "open,init,calling,delta,parsing,done,saved" {
		t.Fatalf("events: %v (%s)", got, r.Body)
	}
	s := firstEvent(evs, "saved")
	if s["work_count"].(float64) != 1 || s["project_count"].(float64) != 1 || s.str("msg") != "结构化数据已写入数据库" {
		t.Errorf("saved: %v", s)
	}
	if !strings.Contains(cstr(t, env, id, "work_experience"), "示例科技有限公司") || !strings.Contains(cstr(t, env, id, "project_experience"), "智能风控平台") {
		t.Errorf("work %s project %s", cstr(t, env, id, "work_experience"), cstr(t, env, id, "project_experience"))
	}
	if analysisColumns(t, env, id) != scoreCols {
		t.Error("parsing the structure does not touch the score, the verdict or the skills")
	}
	c := env.FakeAI.Calls()
	if last := c[len(c)-1]; last.Kind != fakeai.KindParse || *last.Temperature != 0.2 || last.MaxTokens != 4500 {
		t.Errorf("rims' fixed parameters: %+v", last)
	}
	// it may run while an analysis is queued: it writes the experience only
	q := queueCandidate(t, env, "李四", job, "t-rec-a")
	want(t, env.Do(t, recA, "POST", cpath(q, "/parse-structure-stream"), nil), 200)
}

// A failed parse no longer empties what is there (rims wrote the empty result over it).
func TestParseStructureFailureKeepsTheExperience(t *testing.T) {
	for name, setup := range map[string]func(env *testutil.Env){
		"empty twice":    func(env *testutil.Env) { env.FakeAI.SetMode(fakeai.KindParse, fakeai.ModeEmpty, 0) },
		"provider error": func(env *testutil.Env) { env.FakeAI.SetMode(fakeai.KindParse, fakeai.ModeError, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			env := testutil.New(t)
			job := intakeJob(t, env, "后端工程师")
			id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-4041")
			work, proj := cstr(t, env, id, "work_experience"), cstr(t, env, id, "project_experience")
			if work == "[]" {
				t.Fatal("setup: there should be experience to lose")
			}
			setup(env)
			_, evs := streamPost(t, env, recA, id, "/parse-structure-stream")
			last := lastEvent(evs)
			if last.stage() != "error" || firstEvent(evs, "saved") != nil || firstEvent(evs, "done") != nil {
				t.Fatalf("events: %v", stagesOf(evs))
			}
			if cstr(t, env, id, "work_experience") != work || cstr(t, env, id, "project_experience") != proj {
				t.Errorf("a failed parse must keep the experience: %s", cstr(t, env, id, "work_experience"))
			}
		})
	}
	// an empty first answer is retried
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-4042")
	env.Exec(t, `UPDATE candidates SET work_experience = '[]' WHERE id = $1`, id)
	env.FakeAI.SetMode(fakeai.KindParse, fakeai.ModeEmpty, 1)
	_, evs := streamPost(t, env, recA, id, "/parse-structure-stream")
	if firstEvent(evs, "retrying") == nil || firstEvent(evs, "saved") == nil || env.FakeAI.Count(fakeai.KindParse) != 2 {
		t.Errorf("events %v, %d calls", stagesOf(evs), env.FakeAI.Count(fakeai.KindParse))
	}
}

func TestRescoreAndParseAreRefusedWhereTheyShould(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-4051")
	theirs := uploadedAndScored(t, env, recB, job, "李四", "138-0000-4052")
	binned := uploadedAndScored(t, env, recA, job, "王五", "138-0000-4053")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, binned)
	blank := queueCandidate(t, env, "空白", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET resume_text = '', analysis_status = 'none' WHERE id = $1`, blank)
	env.FakeAI.Reset()

	for _, suffix := range []string{"/rescore-stream", "/parse-structure-stream"} {
		wantErr(t, env.Do(t, recA, "POST", cpath(theirs, suffix), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
		wantErr(t, env.Do(t, recA, "POST", cpath(binned, suffix), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
		wantErr(t, env.Do(t, recA, "POST", "/api/candidates/999999"+suffix, nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
		wantErr(t, env.Do(t, recA, "POST", cpath(blank, suffix), nil), 400, "RECRUIT_RESUME_TEXT_REQUIRED")
		wantCoded(t, env.Do(t, recA, "POST", "/api/candidates/x"+suffix, nil), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "id"})
		if r := env.Do(t, recView, "POST", cpath(id, suffix), nil); r.Status != 403 {
			t.Errorf("%s view only: %s", suffix, r)
		}
		if r := env.Do(t, testutil.Anonymous, "POST", cpath(id, suffix), nil); r.Status != 401 {
			t.Errorf("%s anonymous: %s", suffix, r)
		}
	}
	if len(env.FakeAI.Calls()) != 0 {
		t.Errorf("refused requests cost %d AI calls", len(env.FakeAI.Calls()))
	}
}

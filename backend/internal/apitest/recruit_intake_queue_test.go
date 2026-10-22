//go:build integration

package apitest

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

const failedNote = "分析大师分析失败（评分/结构化为空），可在详情页手动重试"

// An analysis that fails is a failed analysis: the status, the code, the system note, and no score in any column
// (never a made-up one).
func TestAnalysisFailureStoresNoScore(t *testing.T) {
	cases := map[string]struct {
		setup func(env *testutil.Env)
		code  string
		calls int
	}{
		"empty skeleton twice": {func(env *testutil.Env) { env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeEmpty, 0) }, "RECRUIT_AI_EMPTY", 2},
		"provider error":       {func(env *testutil.Env) { env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeError, 0) }, "RECRUIT_AI_FAILED", 1},
		"cut before the score": {func(env *testutil.Env) {
			env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
				if r.Kind == fakeai.KindAnalyze {
					return &fakeai.Reply{Content: fakeai.AnalyzeContent(true)[:30], FinishReason: "length"}
				}
				return nil
			})
		}, "RECRUIT_AI_EMPTY", 2},
		"no total_score": {func(env *testutil.Env) {
			env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
				if r.Kind == fakeai.KindAnalyze {
					return &fakeai.Reply{Content: `{"mandatory":{"passed":true,"items":[]},"score":{"dimensions":{"tech_match":70}},"skills":[{"skill":"Go","level":"熟悉"}]}`}
				}
				return nil
			})
		}, "RECRUIT_AI_EMPTY", 2},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := testutil.New(t)
			job := intakeJob(t, env, "后端工程师")
			id := queueCandidate(t, env, "张三", job, "t-rec-a")
			tc.setup(env)
			env.DrainRecruit(t)

			if got := cstr(t, env, id, "analysis_status"); got != "failed" {
				t.Fatalf("%s", analysisState(t, env, id))
			}
			if cstr(t, env, id, "analysis_error") != tc.code || cstr(t, env, id, "analysis_lease_until") != "" || cstr(t, env, id, "analysis_finished_at") == "" {
				t.Errorf("%s", analysisState(t, env, id))
			}
			// no analysis result in any column: not a zero that hides a default, not a leftover
			if cstr(t, env, id, "ai_match_score") != "0" || cstr(t, env, id, "ai_parsed_info") != "{}" || cstr(t, env, id, "ai_mandatory_check") != "{}" || cstr(t, env, id, "skill_assessment") != "[]" {
				t.Errorf("a failed analysis leaves no result: score %s parsed %s mandatory %s skills %s", cstr(t, env, id, "ai_match_score"),
					cstr(t, env, id, "ai_parsed_info"), cstr(t, env, id, "ai_mandatory_check"), cstr(t, env, id, "skill_assessment"))
			}
			if n := env.FakeAI.Count(fakeai.KindAnalyze); n != tc.calls {
				t.Errorf("analysis calls: %d, want %d", n, tc.calls)
			}
			ev := events(t, env, id)
			if len(ev) != 1 || ev[0][0] != "沟通备注" || ev[0][1] != failedNote || ev[0][4] != "" {
				t.Errorf("the system note without an operator: %v", ev)
			}
			// the API says why, in a code the screen words
			d := env.Do(t, recA, "GET", "/api/candidates/"+itoa(id), nil).Map(t)
			if d["analysis_status"] != "failed" || d["analysis_error"] != tc.code || d["ai_match_score"].(float64) != 0 {
				t.Errorf("detail: %v %v", d["analysis_status"], d["analysis_error"])
			}
		})
	}
}

// What is wrong with the first answer can be right in the second: one retry, then it is done.
func TestAnalysisRetriesAnEmptySkeletonOnce(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeEmpty, 1)
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "78" || env.FakeAI.Count(fakeai.KindAnalyze) != 2 {
		t.Errorf("%s, %d calls", analysisState(t, env, id), env.FakeAI.Count(fakeai.KindAnalyze))
	}
}

// A reply cut off by the token limit is repaired when what is missing is only the tail.
func TestAnalysisRepairsATruncatedReply(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind != fakeai.KindAnalyze {
			return nil
		}
		full := fakeai.AnalyzeContent(true)
		return &fakeai.Reply{Content: full[:len(full)-30], FinishReason: "length"}
	})
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "78" {
		t.Fatalf("%s", analysisState(t, env, id))
	}
	if env.FakeAI.Count(fakeai.KindAnalyze) != 1 {
		t.Errorf("repaired, so no retry: %d calls", env.FakeAI.Count(fakeai.KindAnalyze))
	}
}

// The result of a run that was overtaken (a new resume, a retry: the generation moved on) is dropped; it must never
// overwrite the newer analysis.
func TestAnalysisResultOfAnOlderGenerationIsDropped(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	var calls atomic.Int32
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind != fakeai.KindAnalyze {
			return nil
		}
		if calls.Add(1) == 1 {
			// while the first analysis runs, the candidate is queued afresh (what a re-upload or a retry does)
			env.Exec(t, `UPDATE candidates SET analysis_generation = analysis_generation + 1, analysis_lease_until = NULL WHERE id = $1`, id)
			return &fakeai.Reply{Content: analyzeReplyWith(11)}
		}
		return nil
	})
	env.DrainRecruit(t)
	if got := cstr(t, env, id, "ai_match_score"); got != "78" {
		t.Fatalf("the stale result (11) must not be stored; %s", analysisState(t, env, id))
	}
	if cstr(t, env, id, "analysis_status") != "done" || calls.Load() != 2 || cstr(t, env, id, "analysis_generation") != "2" {
		t.Errorf("%s, %d calls", analysisState(t, env, id), calls.Load())
	}
}

// A candidate deleted while it is analysed is not written to; it is analysed when it is restored.
func TestAnalysisDoesNotWriteToADeletedCandidate(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	var calls atomic.Int32
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindAnalyze && calls.Add(1) == 1 {
			env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, id)
		}
		return nil
	})
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "analyzing" || cstr(t, env, id, "ai_match_score") != "0" || cstr(t, env, id, "ai_parsed_info") != "{}" {
		t.Fatalf("nothing is written to a deleted candidate: %s", analysisState(t, env, id))
	}
	if cstr(t, env, id, "analysis_lease_until") != "" {
		t.Errorf("the claim is given back, so a restore does not wait for the lease: %s", analysisState(t, env, id))
	}
	env.DrainRecruit(t)
	if calls.Load() != 1 {
		t.Errorf("a deleted candidate is not analysed again: %d calls", calls.Load())
	}
	env.Exec(t, `UPDATE candidates SET deleted_at = NULL WHERE id = $1`, id)
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "78" {
		t.Errorf("restored and analysed: %s", analysisState(t, env, id))
	}
}

// A candidate deleted for good while it is analysed stays gone: the result has nowhere to go and nothing fails.
func TestAnalysisOfAPurgedCandidateIsDiscarded(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindAnalyze {
			env.Exec(t, `DELETE FROM candidates WHERE id = $1`, id)
		}
		return nil
	})
	env.DrainRecruit(t)
	if n := countCandidates(t, env); n != 0 {
		t.Errorf("%d candidates", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events`); n != 0 {
		t.Errorf("a failed write-back must not leave events behind: %d", n)
	}
}

// A claim that is not renewed runs out, and the work is taken again; one that is still held is left alone.
func TestAnalysisLeases(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	held := queueCandidate(t, env, "被占用", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET analysis_lease_until = now() + interval '5 minutes', analysis_attempts = 1 WHERE id = $1`, held)
	crashed := queueCandidate(t, env, "崩溃后", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET analysis_lease_until = now() - interval '1 minute', analysis_attempts = 1 WHERE id = $1`, crashed)

	env.DrainRecruit(t)
	if cstr(t, env, held, "analysis_status") != "analyzing" || env.FakeAI.Count(fakeai.KindAnalyze) != 1 {
		t.Errorf("a live lease is respected: %s, %d calls", analysisState(t, env, held), env.FakeAI.Count(fakeai.KindAnalyze))
	}
	if cstr(t, env, crashed, "analysis_status") != "done" || cstr(t, env, crashed, "analysis_attempts") != "2" {
		t.Errorf("an expired lease is taken again (and counts as an attempt): %s", analysisState(t, env, crashed))
	}

	// the lease runs out: now it is free
	env.Exec(t, `UPDATE candidates SET analysis_lease_until = now() - interval '1 second' WHERE id = $1`, held)
	env.DrainRecruit(t)
	if cstr(t, env, held, "analysis_status") != "done" {
		t.Errorf("%s", analysisState(t, env, held))
	}
}

// A candidate whose analysis was claimed three times without ever finishing is failed, not claimed for ever.
func TestAnalysisThatKeepsCrashingIsFailedAfterThreeAttempts(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "毒简历", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET analysis_lease_until = now() - interval '1 minute', analysis_attempts = 3 WHERE id = $1`, id)
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "failed" || cstr(t, env, id, "analysis_error") != "RECRUIT_AI_FAILED" || cstr(t, env, id, "ai_match_score") != "0" {
		t.Fatalf("%s", analysisState(t, env, id))
	}
	if len(env.FakeAI.Calls()) != 0 {
		t.Errorf("it is not tried a fourth time: %d AI calls", len(env.FakeAI.Calls()))
	}
	if ev := events(t, env, id); len(ev) != 1 || ev[0][1] != failedNote {
		t.Errorf("the note: %v", ev)
	}
	// a third claim that is still running is not failed under its feet
	live := queueCandidate(t, env, "还在跑", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET analysis_lease_until = now() + interval '5 minutes', analysis_attempts = 3 WHERE id = $1`, live)
	env.DrainRecruit(t)
	if cstr(t, env, live, "analysis_status") != "analyzing" {
		t.Errorf("%s", analysisState(t, env, live))
	}
}

// Several workers share the queue: every candidate is analysed once, never twice (the claim is FOR UPDATE SKIP
// LOCKED).
func TestConcurrentDrainsShareTheQueueWithoutDoubling(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	const n = 9
	var ids []int
	for i := 0; i < n; i++ {
		ids = append(ids, queueCandidate(t, env, "候选人"+itoa(i), job, "t-rec-a"))
	}
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindAnalyze {
			return &fakeai.Reply{Content: fakeai.AnalyzeContent(true), Delay: 120 * time.Millisecond}
		}
		return nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := env.RecruitWorker.Drain(t.Context()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := env.FakeAI.Count(fakeai.KindAnalyze); got != n {
		t.Errorf("%d candidates were analysed with %d calls: the same one was claimed twice", n, got)
	}
	for _, id := range ids {
		if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "analysis_attempts") != "1" {
			t.Errorf("%s", analysisState(t, env, id))
		}
	}
}

// The background loop picks up what is queued (Wake, or the poll), and a worker that is stopped gives its claim
// back instead of keeping the candidate locked until the lease runs out.
func TestWorkerLoopAndGracefulStop(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	env.RecruitWorker.Start()
	t.Cleanup(env.RecruitWorker.Stop)

	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	env.RecruitWorker.Wake()
	eventually(t, "the loop to analyse the candidate", func() bool { return cstr(t, env, id, "analysis_status") == "done" })

	// a hanging provider: the worker is in the middle of the call when it is stopped
	env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeHang, 0)
	id2 := queueCandidate(t, env, "李四", job, "t-rec-a")
	env.RecruitWorker.Wake()
	eventually(t, "the worker to call the provider", func() bool { return env.FakeAI.Count(fakeai.KindAnalyze) > 0 })
	eventually(t, "the claim to show", func() bool { return cstr(t, env, id2, "analysis_lease_until") != "" })
	env.RecruitWorker.Stop()
	if cstr(t, env, id2, "analysis_status") != "analyzing" || cstr(t, env, id2, "analysis_lease_until") != "" || cstr(t, env, id2, "analysis_attempts") != "0" {
		t.Fatalf("stopping gives the claim back and does not count as an attempt: %s", analysisState(t, env, id2))
	}
	if cstr(t, env, id2, "analysis_error") != "" {
		t.Error("an interrupted run is not a failure")
	}
	env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeOK, 0)
	env.DrainRecruit(t)
	if cstr(t, env, id2, "analysis_status") != "done" {
		t.Errorf("taken up again at once: %s", analysisState(t, env, id2))
	}
}

// The recovery step: a candidate with no work or project experience (an older record, or a re-upload whose
// cleaning failed) gets it read first, then the analysis runs.
func TestAnalysisReadsTheExperienceFirstWhenThereIsNone(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET work_experience = '[]', project_experience = '[]' WHERE id = $1`, id)
	env.DrainRecruit(t)
	if env.FakeAI.Count(fakeai.KindClean) != 1 || env.FakeAI.Count(fakeai.KindAnalyze) != 1 {
		t.Errorf("clean %d analyze %d", env.FakeAI.Count(fakeai.KindClean), env.FakeAI.Count(fakeai.KindAnalyze))
	}
	if !strings.Contains(cstr(t, env, id, "work_experience"), "示例科技有限公司") || !strings.Contains(cstr(t, env, id, "project_experience"), "智能风控平台") ||
		cstr(t, env, id, "analysis_status") != "done" {
		t.Errorf("experience read: work %s, %s", cstr(t, env, id, "work_experience"), analysisState(t, env, id))
	}

	// one that has its work history is not read again
	env.FakeAI.Reset()
	id2 := queueCandidate(t, env, "李四", job, "t-rec-a")
	env.DrainRecruit(t)
	if env.FakeAI.Count(fakeai.KindClean) != 0 || cstr(t, env, id2, "analysis_status") != "done" {
		t.Errorf("clean calls %d", env.FakeAI.Count(fakeai.KindClean))
	}

	// when the reading fails the analysis goes on
	env.FakeAI.SetMode(fakeai.KindClean, fakeai.ModeError, 0)
	id3 := queueCandidate(t, env, "王五", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET work_experience = '[]' WHERE id = $1`, id3)
	env.DrainRecruit(t)
	if cstr(t, env, id3, "analysis_status") != "done" || cstr(t, env, id3, "work_experience") != "[]" {
		t.Errorf("a failed reading does not stop the analysis: %s", analysisState(t, env, id3))
	}
}

// Activating a talent pool candidate on a vacancy is what asks for its match score.
func TestActivatingAPoolCandidateQueuesTheAnalysis(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "前端工程师")
	_, evs := intakeUpload(t, env, recA, map[string]string{"to_pool": "true"}, "a.txt", txtResume("张三", "138-0000-2020"))
	id := savedID(t, evs)
	if cstr(t, env, id, "analysis_status") != "none" {
		t.Fatal("a pool candidate waits for no analysis")
	}

	r := env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job})
	want(t, r, 200)
	if cstr(t, env, id, "analysis_status") != "analyzing" || cstr(t, env, id, "analysis_started_at") == "" || cstr(t, env, id, "analysis_generation") != "1" ||
		cstr(t, env, id, "candidate_scope") != "pipeline" || cstr(t, env, id, "job_id") != itoa(job) {
		t.Fatalf("queued with the activation: %s", analysisState(t, env, id))
	}
	if d := r.Map(t); d["analysis_status"] != "analyzing" || d["analysis_started_at"] == nil {
		t.Errorf("the answer shows it: %v", d["analysis_status"])
	}
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "78" {
		t.Errorf("%s", analysisState(t, env, id))
	}
	for _, c := range env.FakeAI.Calls() {
		if c.Kind == fakeai.KindAnalyze && !strings.Contains(c.User, "前端工程师") {
			t.Errorf("the analysis is against the vacancy it was activated on: %q", c.User)
		}
	}

	// a rejected candidate sent to another vacancy is not queued (it keeps what it has)
	rej := queueCandidate(t, env, "被淘汰的", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET analysis_status = 'done', ai_match_score = 66, current_status = '淘汰', rejection_reason = 'x', rejected_at = now() WHERE id = $1`, rej)
	job2 := intakeJob(t, env, "测试工程师")
	want(t, env.Do(t, recA, "POST", cpath(rej, "/recommend"), map[string]any{"job_id": job2}), 200)
	if cstr(t, env, rej, "analysis_status") != "done" || cstr(t, env, rej, "ai_match_score") != "66" {
		t.Errorf("a recommendation does not requeue: %s", analysisState(t, env, rej))
	}
}

// A candidate entered by hand is not analysed by itself (rims' default), but can be.
func TestManualCandidateIsNotQueued(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "手工录入", "13800000070", nil)
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "none" || len(env.FakeAI.Calls()) != 0 {
		t.Errorf("%s", analysisState(t, env, id))
	}
}

// Reanalyze: the retry of a failed analysis (and the first one of a candidate entered by hand). Asking twice does
// one analysis.
func TestReanalyze(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := queueCandidate(t, env, "张三", job, "t-rec-a")
	env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeError, 0)
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "failed" {
		t.Fatal("setup: the analysis should have failed")
	}
	env.FakeAI.Reset()

	r := env.Do(t, recA, "POST", cpath(id, "/reanalyze"), nil)
	want(t, r, 200)
	d := r.Map(t)
	if d["analysis_status"] != "analyzing" || d["analysis_error"] != nil || d["analysis_started_at"] == nil {
		t.Fatalf("answer: %v %v", d["analysis_status"], d["analysis_error"])
	}
	if cstr(t, env, id, "analysis_generation") != "2" || cstr(t, env, id, "analysis_attempts") != "0" || cstr(t, env, id, "analysis_error") != "" || cstr(t, env, id, "analysis_lease_until") != "" {
		t.Errorf("%s", analysisState(t, env, id))
	}
	// the second ask while it waits: the same state, no new generation
	r = env.Do(t, recA, "POST", cpath(id, "/reanalyze"), nil)
	want(t, r, 200)
	if r.Map(t)["analysis_status"] != "analyzing" || cstr(t, env, id, "analysis_generation") != "2" {
		t.Errorf("idempotent: %s", analysisState(t, env, id))
	}
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "78" || env.FakeAI.Count(fakeai.KindAnalyze) != 1 {
		t.Errorf("%s, %d calls", analysisState(t, env, id), env.FakeAI.Count(fakeai.KindAnalyze))
	}
	// a candidate whose analysis is done may be analysed again (the vacancy's description changed)
	want(t, env.Do(t, recA, "POST", cpath(id, "/reanalyze"), nil), 200)
	if cstr(t, env, id, "analysis_status") != "analyzing" || cstr(t, env, id, "analysis_generation") != "3" {
		t.Errorf("%s", analysisState(t, env, id))
	}

	// one entered by hand
	hand := newCandidate(t, env, recA, "手工", "13800000071", map[string]any{"resume_text": strings.Repeat("工作经历很长的简历。", 10)})
	want(t, env.Do(t, recA, "POST", cpath(hand, "/reanalyze"), nil), 200)
	if cstr(t, env, hand, "analysis_status") != "analyzing" || cstr(t, env, hand, "current_status") != "待审" {
		t.Errorf("%s", analysisState(t, env, hand))
	}

	// refused: no resume text, somebody else's, in the bin, not allowed, unknown
	blank := queueCandidate(t, env, "空白", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET resume_text = '  ', analysis_status = 'none' WHERE id = $1`, blank)
	wantErr(t, env.Do(t, recA, "POST", cpath(blank, "/reanalyze"), nil), 400, "RECRUIT_RESUME_TEXT_REQUIRED")
	theirs := queueCandidate(t, env, "别人的", job, "t-rec-b")
	env.Exec(t, `UPDATE candidates SET analysis_status = 'failed' WHERE id = $1`, theirs)
	wantErr(t, env.Do(t, recA, "POST", cpath(theirs, "/reanalyze"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if cstr(t, env, theirs, "analysis_status") != "failed" {
		t.Error("a refused retry changes nothing")
	}
	binned := queueCandidate(t, env, "回收站", job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET deleted_at = now(), analysis_status = 'failed' WHERE id = $1`, binned)
	wantErr(t, env.Do(t, recA, "POST", cpath(binned, "/reanalyze"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "POST", "/api/candidates/999999/reanalyze", nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if r := env.Do(t, recView, "POST", cpath(id, "/reanalyze"), nil); r.Status != 403 {
		t.Errorf("view only: %s", r)
	}
	if r := env.Do(t, testutil.Anonymous, "POST", cpath(id, "/reanalyze"), nil); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	wantCoded(t, env.Do(t, recA, "POST", "/api/candidates/abc/reanalyze", nil), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "id"})
}

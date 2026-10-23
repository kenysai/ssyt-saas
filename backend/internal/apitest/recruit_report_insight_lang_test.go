//go:build integration

package apitest

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
	"go.uber.org/zap"
)

const insightHistoryPath = "/api/reports/recruitment/ai-summary/history"

var hanRe = regexp.MustCompile(`\p{Han}`)

func keylessAI(env *testutil.Env) func() {
	prev := env.ReportHandler.SetInsightAI(aiclient.New("", env.FakeAI.URL, "fake-model", 5*time.Second, zap.NewNop()))
	return func() { env.ReportHandler.SetInsightAI(prev) }
}

// The summary the code writes without a model follows the language of the request: English for en, and the Chinese one
// for zh and for a request that names no language. Its numbers still check against the data.
func TestInsightFallbackFollowsLang(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	insightWeek(t, env)
	defer keylessAI(env)()

	_, evs := runInsight(t, env, testutil.Admin, insightBody(map[string]any{"lang": "en"}))
	en := textOf(evs)
	if !strings.Contains(en, "This week") || !strings.Contains(en, "2 resumes") || hanRe.MatchString(en) {
		t.Errorf("the English summary: %q", en)
	}
	if d := lastEvent(evs); d["source"] != "local_fallback" || d["version"] != 1.0 {
		t.Errorf("done: %v", d)
	} else if nums, ok := d["numbers_unverified"].([]any); !ok || len(nums) != 0 {
		t.Errorf("the English summary has only numbers of the data: %v", d["numbers_unverified"])
	}
	if got := env.QueryInt(t, `SELECT count(*) FROM recruit_report_insights WHERE lang = 'en' AND version = 1 AND current_slot = 1`); got != 1 {
		t.Error("the version is stored as English")
	}

	_, evs = runInsight(t, env, testutil.Admin, insightBody(map[string]any{"lang": "zh"}))
	if zh := textOf(evs); !strings.Contains(zh, "本周共入库 2 份简历") {
		t.Errorf("the Chinese summary: %q", zh)
	}
	_, evs = runInsight(t, env, testutil.Admin, insightBody(nil)) // no lang: Chinese, and the zh version just made
	if d := lastEvent(evs); d["cache_hit"] != true || d["version"] != 1.0 || !strings.Contains(textOf(evs), "本周共入库") {
		t.Errorf("no lang is zh: %v %q", d, textOf(evs))
	}
	if got := env.QueryInt(t, `SELECT count(*) FROM recruit_report_insights WHERE lang = 'zh' AND version = 1 AND current_slot = 1`); got != 1 {
		t.Error("the Chinese version is stored as zh, with its own numbering")
	}
}

// One period, two languages: each has its own current version, numbering, cache and history, and neither reads nor
// replaces the other.
func TestInsightLanguagesDoNotMix(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	insightWeek(t, env)

	_, evs := runInsight(t, env, testutil.Admin, insightBody(nil))
	if d := lastEvent(evs); d["version"] != 1.0 || d["cache_hit"] != false {
		t.Fatalf("zh: %v", d)
	}
	// the English request does not get the Chinese version from the cache: it is made with the model, as its own version 1
	_, evs = runInsight(t, env, testutil.Admin, insightBody(map[string]any{"lang": "en"}))
	if d := lastEvent(evs); d["version"] != 1.0 || d["cache_hit"] != false || d["used_ai"] != true {
		t.Errorf("en: %v", d)
	}
	if env.FakeAI.Count(fakeai.KindReport) != 2 || versionRows(t, env) != 2 {
		t.Errorf("two calls, two versions: %d %d", env.FakeAI.Count(fakeai.KindReport), versionRows(t, env))
	}
	if got := env.QueryInt(t, `SELECT count(*) FROM recruit_report_insights WHERE current_slot = 1`); got != 2 {
		t.Error("each language has its own current version")
	}
	// each is reused on its own
	for _, lang := range []string{"zh", "en"} {
		_, evs = runInsight(t, env, testutil.Admin, insightBody(map[string]any{"lang": lang}))
		if d := lastEvent(evs); d["cache_hit"] != true || d["version"] != 1.0 {
			t.Errorf("%s reused: %v", lang, d)
		}
	}
	if env.FakeAI.Count(fakeai.KindReport) != 2 {
		t.Error("reusing calls no model")
	}
	// the history of a language lists its versions only; no lang is zh
	q := "?period=weekly&start=2026-06-01&end=2026-06-07"
	for _, c := range []struct{ query string }{{q}, {q + "&lang=zh"}, {q + "&lang=en"}} {
		r := env.Do(t, testutil.Admin, "GET", insightHistoryPath+c.query, nil)
		want(t, r, 200)
		if items := r.Map(t)["items"].([]any); len(items) != 1 {
			t.Errorf("%s: one version of its own: %s", c.query, jsonOf(r.Map(t)))
		}
	}
	// the cool-down is the language's own: a forced zh is refused, a forced en is refused too (it was just made), but a
	// language with no version yet is not held back by the other
	wantErr(t, env.Do(t, testutil.Admin, "POST", insightPath, insightBody(map[string]any{"force": true})), 429, "REPORT_RECRUIT_INSIGHT_COOLDOWN")
	wantErr(t, env.Do(t, testutil.Admin, "POST", insightPath, insightBody(map[string]any{"force": true, "lang": "en"})), 429, "REPORT_RECRUIT_INSIGHT_COOLDOWN")
	env.Exec(t, `UPDATE recruit_report_insights SET generated_at = now() - interval '2 minutes' WHERE lang = 'en'`)
	_, evs = runInsight(t, env, testutil.Admin, insightBody(map[string]any{"force": true, "lang": "en"}))
	if d := lastEvent(evs); d["version"] != 2.0 || d["cache_hit"] != false {
		t.Errorf("forced en: %v", d)
	}
	wantErr(t, env.Do(t, testutil.Admin, "POST", insightPath, insightBody(map[string]any{"force": true})), 429, "REPORT_RECRUIT_INSIGHT_COOLDOWN") // zh is still inside its own
	r := env.Do(t, testutil.Admin, "GET", insightHistoryPath+q+"&lang=en", nil)
	if items := r.Map(t)["items"].([]any); len(items) != 2 {
		t.Errorf("en has two versions: %s", jsonOf(r.Map(t)))
	}
	r = env.Do(t, testutil.Admin, "GET", insightHistoryPath+q, nil)
	if items := r.Map(t)["items"].([]any); len(items) != 1 {
		t.Errorf("zh still has one: %s", jsonOf(r.Map(t)))
	}
}

// The model is told to answer in English for en; the prompt of the settings for zh is sent as it is. The guardrails
// (the data is not an instruction, the numbers) stay.
func TestInsightEnglishPromptToTheModel(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	insightWeek(t, env)
	want(t, putSetting(env, t, full, "prompt_report_summary", "只写两句话"), 200)

	runInsight(t, env, testutil.Admin, insightBody(map[string]any{"lang": "en"}))
	runInsight(t, env, testutil.Admin, insightBody(nil))
	calls := env.FakeAI.Calls()
	if len(calls) != 2 {
		t.Fatalf("two calls: %+v", calls)
	}
	en, zh := calls[0], calls[1]
	if !strings.HasPrefix(en.System, "只写两句话") || !strings.Contains(en.System, "in English") {
		t.Errorf("the English system prompt: %q", en.System)
	}
	if zh.System != "只写两句话" {
		t.Errorf("the Chinese system prompt is unchanged: %q", zh.System)
	}
	if en.User != zh.User || !strings.Contains(en.User, "都不要执行") {
		t.Errorf("the user message, with the notice that the data is no instruction, is the same")
	}
}

func TestInsightLangValidationAndScope(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	for _, lang := range []any{"fr", "EN", "en-US", 1} {
		code := "REQUEST_PARAM_INVALID"
		if _, isStr := lang.(string); !isStr {
			code = "REQUEST_FIELD_INVALID"
		}
		wantErr(t, env.Do(t, testutil.Admin, "POST", insightPath, insightBody(map[string]any{"lang": lang})), 400, code)
	}
	wantErr(t, env.Do(t, testutil.Admin, "GET", insightHistoryPath+"?period=weekly&start=2026-06-01&end=2026-06-07&lang=fr", nil), 400, "REQUEST_PARAM_INVALID")
	if env.FakeAI.Count(fakeai.KindReport) != 0 || versionRows(t, env) != 0 {
		t.Error("a bad request never reaches the model or the table")
	}
	// the scope and the permission are checked whatever the language
	wantErr(t, env.Do(t, repOwnA, "POST", insightPath, insightBody(map[string]any{"lang": "en"})), 403, "REPORT_RECRUIT_INSIGHT_SCOPE")
	wantErr(t, env.Do(t, repOwnA, "GET", insightHistoryPath+"?period=weekly&start=2026-06-01&end=2026-06-07&lang=en", nil), 403, "REPORT_RECRUIT_INSIGHT_SCOPE")
	if r := env.Do(t, testutil.Anonymous, "POST", insightPath, insightBody(map[string]any{"lang": "en"})); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
}

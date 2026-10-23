//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The exam's settings in the shared whitelist (GET/PUT/DELETE /api/recruit/settings).
var examSettingKeys = []string{"ai_exam_model", "ai_exam_generate_temperature", "ai_exam_generate_max_tokens", "ai_exam_grade_temperature",
	"ai_exam_grade_max_tokens", "prompt_exam_generate", "prompt_exam_grade", "exam_token_ttl_days", "exam_grader_mode", "exam_rec_hire_pct",
	"exam_rec_caution_pct"}

func TestExamSettingsDefaults(t *testing.T) {
	env := testutil.New(t)
	v := getSettings(t, env, full)
	for _, k := range examSettingKeys {
		if _, ok := v.Values[k]; !ok {
			t.Errorf("no value for %s", k)
		}
	}
	for k, want := range map[string]string{
		"ai_exam_model": "", "ai_exam_generate_temperature": "0.5", "ai_exam_generate_max_tokens": "6000", "ai_exam_grade_temperature": "0.3",
		"ai_exam_grade_max_tokens": "5000", "exam_token_ttl_days": "7", "exam_grader_mode": "0", "exam_rec_hire_pct": "70", "exam_rec_caution_pct": "50",
	} {
		if v.Values[k] != want {
			t.Errorf("%s defaults to %q, want %q", k, v.Values[k], want)
		}
	}
	if !strings.Contains(v.Values["prompt_exam_generate"], "笔试出题官") || !strings.Contains(v.Values["prompt_exam_grade"], "笔试判卷官") {
		t.Error("the prompts' defaults are the code's text")
	}
}

func TestExamSettingsAreValidatedAndNeedThePermission(t *testing.T) {
	env := testutil.New(t)
	for _, c := range []struct {
		key, value string
		ok         bool
	}{
		{"exam_token_ttl_days", "14", true},
		{"exam_token_ttl_days", "31", false},
		{"exam_grader_mode", "1", true},
		{"exam_grader_mode", "2", false},
		{"exam_rec_hire_pct", "80", true},
		{"exam_rec_hire_pct", "101", false},
		{"prompt_exam_grade", "没有那个词", false},
	} {
		r := putSetting(env, t, full, c.key, c.value)
		if c.ok {
			want(t, r, 200)
		} else {
			wantErr(t, r, 400, "RECRUIT_SETTING_INVALID")
		}
	}
	v := getSettings(t, env, full)
	if v.Values["exam_token_ttl_days"] != "14" || v.Values["exam_grader_mode"] != "1" || v.Values["exam_rec_hire_pct"] != "80" {
		t.Errorf("saved values: %v", v.Values)
	}
	want(t, env.Do(t, full, "DELETE", "/api/recruit/settings/exam_grader_mode", nil), 200)
	if getSettings(t, env, full).Values["exam_grader_mode"] != "0" {
		t.Error("a reset setting is the default again (TypeSafe off)")
	}
	wantStatus := func(r *testutil.Resp, code int) {
		t.Helper()
		if r.Status != code {
			t.Fatalf("want %d got %s", code, r)
		}
	}
	wantStatus(putSetting(env, t, recA, "exam_grader_mode", "1"), 403) // a recruiter without recruit:settings
	wantStatus(env.Do(t, testutil.Anonymous, "GET", "/api/recruit/settings", nil), 401)
}

// The two thresholds must not contradict each other: the grader would ignore both and use the defaults without telling.
func TestExamThresholdsMustStayInOrder(t *testing.T) {
	env := testutil.New(t)
	bad := func(key, value string) {
		t.Helper()
		r := putSetting(env, t, full, key, value)
		wantErr(t, r, 400, "RECRUIT_SETTING_INVALID")
		if errDetails(t, r)["key"] != key {
			t.Errorf("details %v", errDetails(t, r))
		}
	}
	bad("exam_rec_hire_pct", "40")    // caution is 50 (default)
	bad("exam_rec_hire_pct", "50")    // equal is not below
	bad("exam_rec_caution_pct", "70") // hire is 70 (default)
	bad("exam_rec_caution_pct", "99")
	if v := getSettings(t, env, full).Values; v["exam_rec_hire_pct"] != "70" || v["exam_rec_caution_pct"] != "50" {
		t.Errorf("a refused value is not stored: %v", v)
	}
	// lower the pair in the order that keeps it valid
	want(t, putSetting(env, t, full, "exam_rec_caution_pct", "30"), 200)
	want(t, putSetting(env, t, full, "exam_rec_hire_pct", "40"), 200)
	want(t, putSetting(env, t, full, "exam_rec_hire_pct", "31"), 200)
	bad("exam_rec_caution_pct", "31")
	// a reset to the default (70) is refused when it would leave the hiring bar not above the cautious one
	want(t, putSetting(env, t, full, "exam_rec_hire_pct", "95"), 200)
	want(t, putSetting(env, t, full, "exam_rec_caution_pct", "85"), 200)
	wantErr(t, env.Do(t, full, "DELETE", "/api/recruit/settings/exam_rec_hire_pct", nil), 400, "RECRUIT_SETTING_INVALID")
	if getSettings(t, env, full).Values["exam_rec_hire_pct"] != "95" {
		t.Error("a refused reset keeps the value")
	}
}

//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The four settings of the report insight are on the same whitelist and endpoints as the intake's, with rims'
// defaults; the prompt is plain text, so it need not mention JSON (the intake prompts must).
func TestReportInsightSettings(t *testing.T) {
	env := testutil.New(t)
	v := getSettings(t, env, full)
	if v.Values["ai_report_temperature"] != "0.4" || v.Values["ai_report_max_tokens"] != "600" || v.Values["ai_report_model"] != "" {
		t.Fatalf("rims' defaults: %v", v.Values)
	}
	if !strings.Contains(v.Values["prompt_report_summary"], "资深的招聘运营顾问") || v.Defaults["prompt_report_summary"] != v.Values["prompt_report_summary"] {
		t.Fatal("the default prompt is rims' text")
	}

	want(t, putSetting(env, t, full, "prompt_report_summary", "只写三句话，纯文本"), 200)
	want(t, putSetting(env, t, full, "ai_report_temperature", "0.7"), 200)
	want(t, putSetting(env, t, full, "ai_report_max_tokens", "900"), 200)
	want(t, putSetting(env, t, full, "ai_report_model", "report-model-x"), 200)
	v = getSettings(t, env, full)
	if v.Values["prompt_report_summary"] != "只写三句话，纯文本" || v.Values["ai_report_temperature"] != "0.7" ||
		v.Values["ai_report_max_tokens"] != "900" || v.Values["ai_report_model"] != "report-model-x" || len(v.Overridden) != 4 {
		t.Fatalf("saved: %v %v", v.Values, v.Overridden)
	}

	for key, bad := range map[string]string{"ai_report_temperature": "1.6", "ai_report_max_tokens": "199", "ai_report_model": "has space"} {
		wantErr(t, putSetting(env, t, full, key, bad), 400, "RECRUIT_SETTING_INVALID")
	}
	wantErr(t, putSetting(env, t, full, "prompt_report_summary", strings.Repeat("字", 20001)), 400, "RECRUIT_SETTING_INVALID")
	wantErr(t, putSetting(env, t, full, "prompt_clean_master", "没有那个词"), 400, "RECRUIT_SETTING_INVALID") // the intake prompts still must say JSON

	// an empty prompt takes the override away
	want(t, putSetting(env, t, full, "prompt_report_summary", ""), 200)
	if v = getSettings(t, env, full); v.Values["prompt_report_summary"] != v.Defaults["prompt_report_summary"] {
		t.Fatal("an empty report prompt means the default")
	}
}

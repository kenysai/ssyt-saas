package recruit

import (
	"context"
	"strings"
	"testing"
)

func TestReportConfigDefaultsAreRims(t *testing.T) {
	s := &SettingsStore{envModel: "env-model", load: func(context.Context) (map[string]string, error) { return map[string]string{}, nil }}
	c, err := s.ReportConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c.Temperature != 0.4 || c.MaxTokens != 600 || c.Model != "" || c.EnvModel != "env-model" || c.EffectiveModel() != "env-model" {
		t.Fatalf("rims' defaults (temperature 0.4, 600 tokens, the environment's model): %+v", c)
	}
	for _, want := range []string{"资深的招聘运营顾问", "180-220 字", `"1. ", "2. ", "3. "`, "每条 ≤30 字", "纯文本"} {
		if !strings.Contains(c.Prompt, want) {
			t.Errorf("the default prompt lost %q of rims' text", want)
		}
	}
}

func TestReportConfigOverridesAndBadRows(t *testing.T) {
	rows := map[string]string{
		SettingReportModel: "report-model", SettingReportTemperature: "0.9", SettingReportMaxTokens: "900", SettingReportPrompt: "我的提示词，纯文本",
	}
	s := &SettingsStore{envModel: "env-model", load: func(context.Context) (map[string]string, error) { return rows, nil }}
	c, _ := s.ReportConfig(context.Background())
	if c.Model != "report-model" || c.EffectiveModel() != "report-model" || c.Temperature != 0.9 || c.MaxTokens != 900 || c.Prompt != "我的提示词，纯文本" {
		t.Fatalf("overrides are used: %+v", c)
	}
	rows[SettingReportTemperature] = "7"    // out of range
	rows[SettingReportMaxTokens] = "plenty" // not a number
	rows[SettingReportPrompt] = "   "       // blank
	c, _ = s.ReportConfig(context.Background())
	if c.Temperature != 0.4 || c.MaxTokens != 600 || c.Prompt != reportSummaryPrompt {
		t.Fatalf("bad rows fall back to the default: %+v", c)
	}
}

func TestReportSettingsValidation(t *testing.T) {
	prompt, _ := settingDefOf(SettingReportPrompt)
	if _, err := validateSetting(prompt, "没有提到那个词的提示词"); err != nil {
		t.Errorf("the report prompt asks for plain text: it need not mention JSON: %v", err)
	}
	if _, err := validateSetting(prompt, strings.Repeat("字", maxPromptLen+1)); err == nil {
		t.Error("a prompt over the limit is refused")
	}
	clean, _ := settingDefOf(SettingCleanPrompt)
	if _, err := validateSetting(clean, "不要求结构化输出"); err == nil {
		t.Error("the intake prompts must still say JSON")
	}
	temp, _ := settingDefOf(SettingReportTemperature)
	for _, bad := range []string{"-0.1", "1.6", "abc"} {
		if _, err := validateSetting(temp, bad); err == nil {
			t.Errorf("temperature %q is refused", bad)
		}
	}
	tokens, _ := settingDefOf(SettingReportMaxTokens)
	for _, bad := range []string{"199", "2001", "600.5"} {
		if _, err := validateSetting(tokens, bad); err == nil {
			t.Errorf("max tokens %q is refused", bad)
		}
	}
}

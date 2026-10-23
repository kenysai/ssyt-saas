package recruit

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func settingBad(t *testing.T, key, value string) *SettingInvalidError {
	t.Helper()
	d, ok := settingDefOf(key)
	if !ok {
		t.Fatalf("no such setting %s", key)
	}
	_, err := validateSetting(d, value)
	var bad *SettingInvalidError
	if !errors.As(err, &bad) {
		t.Fatalf("%s=%q was accepted (err %v)", key, value, err)
	}
	if bad.Key != key {
		t.Errorf("error names key %q, want %q", bad.Key, key)
	}
	return bad
}

func settingOK(t *testing.T, key, value string) string {
	t.Helper()
	d, _ := settingDefOf(key)
	v, err := validateSetting(d, value)
	if err != nil {
		t.Fatalf("%s=%q refused: %v", key, value, err)
	}
	return v
}

func TestSettingNumbersHaveRanges(t *testing.T) {
	for _, k := range []string{SettingCleanTemperature, SettingAnalyzeTemp} {
		settingBad(t, k, "1.6")
		settingBad(t, k, "-0.1")
		settingBad(t, k, "hot")
		if v := settingOK(t, k, " 0 "); v != "0" {
			t.Errorf("a temperature of 0 is allowed and stored as 0, got %q", v)
		}
		if v := settingOK(t, k, "1.5"); v != "1.5" {
			t.Errorf("1.5 is the top of the range: %q", v)
		}
	}
	for _, k := range []string{SettingCleanMaxTokens, SettingAnalyzeMaxTokens} {
		b := settingBad(t, k, "999")
		if b.Min == nil || b.Max == nil || *b.Min != 1000 || *b.Max != 16000 {
			t.Errorf("the error carries the range: %+v", b)
		}
		settingBad(t, k, "16001")
		settingBad(t, k, "2500.5")
		if v := settingOK(t, k, "8000"); v != "8000" {
			t.Errorf("%q", v)
		}
	}
}

func TestSettingModelsAndPrompts(t *testing.T) {
	for _, k := range []string{SettingCleanModel, SettingAnalyzeModel, SettingVisionModel} {
		settingBad(t, k, strings.Repeat("m", 129))
		settingBad(t, k, "two words")
		if v := settingOK(t, k, ""); v != "" {
			t.Errorf("an empty model is allowed (the environment's, for vision too): %q", v)
		}
		if v := settingOK(t, k, " deepseek-chat "); v != "deepseek-chat" {
			t.Errorf("trimmed: %q", v)
		}
	}
	for _, k := range []string{SettingCleanPrompt, SettingAnalyzePrompt} {
		settingBad(t, k, strings.Repeat("JSON ", 5000)) // 25000 characters
		bad := settingBad(t, k, "没有提到那个格式的提示词")
		if bad.Max != nil {
			t.Errorf("the missing-JSON refusal is not about length: %+v", bad)
		}
		if v := settingOK(t, k, "请只输出 json"); v == "" {
			t.Error("a prompt that asks for json (any case) is accepted")
		}
		if v := settingOK(t, k, "   "); v != "" {
			t.Errorf("a blank prompt is empty (the default applies): %q", v)
		}
	}
}

func TestSettingsConfigUsesDefaultsAndOverridesAndIgnoresBadRows(t *testing.T) {
	rows := map[string]string{}
	s := &SettingsStore{load: func(context.Context) (map[string]string, error) { return rows, nil }}
	cfg, err := s.Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Clean.Prompt != cleanMasterPrompt || cfg.Analyze.Prompt != analyzeMasterPrompt {
		t.Error("no rows => the prompts of the code")
	}
	if cfg.Clean.Temperature != 0.2 || cfg.Clean.MaxTokens != 6000 || cfg.Analyze.Temperature != 0.3 || cfg.Analyze.MaxTokens != 5000 {
		t.Errorf("rims' defaults: %+v %+v", cfg.Clean, cfg.Analyze)
	}
	if cfg.Clean.Model != "" || cfg.Analyze.Model != "" || cfg.VisionModel != "" {
		t.Errorf("no model by default (the environment's AI_MODEL applies, the vision model too): %+v", cfg)
	}

	rows[SettingCleanModel] = "fast-model"
	rows[SettingAnalyzeTemp] = "0.9"
	rows[SettingAnalyzePrompt] = "我的 JSON 提示词"
	rows[SettingVisionModel] = "vision-x"
	rows[SettingCleanMaxTokens] = "not a number" // a bad row falls back to the default
	rows[SettingCleanTemperature] = "9"          // out of range likewise
	rows[SettingCleanPrompt] = "   "             // blank prompt: the default
	cfg, _ = s.Config(context.Background())
	if cfg.Clean.Model != "fast-model" || cfg.Analyze.Temperature != 0.9 || cfg.Analyze.Prompt != "我的 JSON 提示词" || cfg.VisionModel != "vision-x" {
		t.Errorf("overrides are used: %+v", cfg)
	}
	if cfg.Clean.MaxTokens != 6000 || cfg.Clean.Temperature != 0.2 || cfg.Clean.Prompt != cleanMasterPrompt {
		t.Errorf("bad rows fall back to the default: %+v", cfg.Clean)
	}
}

func TestEveryDefaultIsValid(t *testing.T) {
	for _, d := range settingDefs {
		if _, err := validateSetting(d, d.def); err != nil {
			t.Errorf("the default of %s does not pass its own validation: %v", d.key, err)
		}
	}
}

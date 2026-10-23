package recruit

import (
	"context"
	"errors"
	"testing"
)

func examStore(rows map[string]string) *SettingsStore {
	return &SettingsStore{load: func(context.Context) (map[string]string, error) { return rows, nil }}
}

func TestExamConfigDefaultsAreRimsAndTypeSafeIsOff(t *testing.T) {
	cfg, err := examStore(map[string]string{}).ExamConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Generate.Temperature != 0.5 || cfg.Generate.MaxTokens != 6000 || cfg.Grade.Temperature != 0.3 || cfg.Grade.MaxTokens != 5000 {
		t.Errorf("rims' defaults: %+v %+v", cfg.Generate, cfg.Grade)
	}
	if cfg.Generate.Prompt != examGeneratePrompt || cfg.Grade.Prompt != examGradePrompt || cfg.Generate.Model != "" {
		t.Errorf("the prompts of the code and no model of its own: %+v", cfg)
	}
	if cfg.TokenTTLDays != 7 {
		t.Errorf("a link lasts 7 days, got %d", cfg.TokenTTLDays)
	}
	if cfg.GraderMode != examGraderOff {
		t.Fatalf("TypeSafe must be off until an administrator switches it on, got mode %d", cfg.GraderMode)
	}
	if cfg.HirePct != 70 || cfg.CautionPct != 50 {
		t.Errorf("thresholds %d/%d, want 70/50", cfg.HirePct, cfg.CautionPct)
	}
}

func TestExamConfigOverridesAndBadRows(t *testing.T) {
	rows := map[string]string{
		keyExamModel:          "exam-model",
		keyExamGenTemp:        "0.9",
		keyExamGradeMaxTokens: "not a number",
		keyExamTokenTTLDays:   "14",
		keyExamGraderMode:     "1",
		keyExamGenPrompt:      "   ",
		keyExamGradePrompt:    "我的 JSON 判卷提示词",
	}
	cfg, _ := examStore(rows).ExamConfig(context.Background())
	if cfg.Generate.Model != "exam-model" || cfg.Grade.Model != "exam-model" || cfg.Generate.Temperature != 0.9 || cfg.TokenTTLDays != 14 || cfg.GraderMode != examGraderShadow {
		t.Errorf("overrides are used: %+v", cfg)
	}
	if cfg.Grade.MaxTokens != 5000 || cfg.Generate.Prompt != examGeneratePrompt || cfg.Grade.Prompt != "我的 JSON 判卷提示词" {
		t.Errorf("a bad row and a blank prompt fall back to the default: %+v", cfg)
	}
	rows[keyExamTokenTTLDays] = "31"
	rows[keyExamGraderMode] = "2"
	cfg, _ = examStore(rows).ExamConfig(context.Background())
	if cfg.TokenTTLDays != 7 || cfg.GraderMode != examGraderOff {
		t.Errorf("an out-of-range row falls back to the default: %+v", cfg)
	}
}

func TestExamConfigThresholdsThatContradictAreBothIgnored(t *testing.T) {
	for _, c := range []struct {
		hire, caution string
		wantH, wantC  int
	}{
		{"80", "60", 80, 60},
		{"60", "60", 70, 50},
		{"50", "70", 70, 50},
		{"100", "99", 100, 99},
		{"1", "0", 1, 0},
	} {
		cfg, _ := examStore(map[string]string{keyExamRecHirePct: c.hire, keyExamRecCautionPct: c.caution}).ExamConfig(context.Background())
		if cfg.HirePct != c.wantH || cfg.CautionPct != c.wantC {
			t.Errorf("hire %s caution %s: got %d/%d, want %d/%d", c.hire, c.caution, cfg.HirePct, cfg.CautionPct, c.wantH, c.wantC)
		}
	}
}

func TestExamSettingRanges(t *testing.T) {
	for _, c := range []struct {
		key, value string
		ok         bool
	}{
		{keyExamTokenTTLDays, "1", true},
		{keyExamTokenTTLDays, "30", true},
		{keyExamTokenTTLDays, "0", false},
		{keyExamTokenTTLDays, "31", false},
		{keyExamTokenTTLDays, "7.5", false},
		{keyExamGraderMode, "0", true},
		{keyExamGraderMode, "1", true},
		{keyExamGraderMode, "2", false},
		{keyExamGraderMode, "-1", false},
		{keyExamRecHirePct, "100", true},
		{keyExamRecHirePct, "0", false},
		{keyExamRecHirePct, "101", false},
		{keyExamRecCautionPct, "0", true},
		{keyExamRecCautionPct, "99", true},
		{keyExamRecCautionPct, "100", false},
		{keyExamGenTemp, "1.5", true},
		{keyExamGenTemp, "1.6", false},
		{keyExamGenMaxTokens, "999", false},
		{keyExamGradeMaxTokens, "16000", true},
		{keyExamModel, "a b", false},
		{keyExamGenPrompt, "没有那个词", false},
		{keyExamGradePrompt, "输出 JSON", true},
	} {
		d, ok := settingDefOf(c.key)
		if !ok {
			t.Fatalf("%s is not in the whitelist", c.key)
		}
		_, err := validateSetting(d, c.value)
		var se *SettingInvalidError
		if c.ok && err != nil {
			t.Errorf("%s=%s should be accepted: %v", c.key, c.value, err)
		}
		if !c.ok && !errors.As(err, &se) {
			t.Errorf("%s=%s should be refused, got %v", c.key, c.value, err)
		}
	}
}

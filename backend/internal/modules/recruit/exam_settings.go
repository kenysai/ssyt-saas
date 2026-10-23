package recruit

import (
	"context"
	"strconv"
	"strings"
)

// The settings of the written exam, in the same recruit_settings table and whitelist as the intake's (they are added
// to it in init, so that ai_settings.go stays untouched). rims' eight keys keep rims' names and defaults; three are
// new.
const (
	SettingExamModel          = "ai_exam_model"
	SettingExamGenTemp        = "ai_exam_generate_temperature"
	SettingExamGenMaxTokens   = "ai_exam_generate_max_tokens"
	SettingExamGradeTemp      = "ai_exam_grade_temperature"
	SettingExamGradeMaxTokens = "ai_exam_grade_max_tokens"
	SettingExamGenPrompt      = "prompt_exam_generate"
	SettingExamGradePrompt    = "prompt_exam_grade"
	SettingExamTokenTTLDays   = "exam_token_ttl_days"
	// SettingExamGraderMode: 0 (the default) grades with the generation model only and sends nothing to TypeSafe; 1 also
	// lets TypeSafe grade the short answers point by point, in the shadow: what it says is recorded next to the
	// result (grade_result.shadow) and never changes a score or a recommendation.
	SettingExamGraderMode    = "exam_grader_mode"
	SettingExamRecHirePct    = "exam_rec_hire_pct"
	SettingExamRecCautionPct = "exam_rec_caution_pct"
)

// The values of exam_grader_mode.
const (
	examGraderOff    = 0
	examGraderShadow = 1
)

func init() {
	settingDefs = append(settingDefs,
		settingDef{key: SettingExamModel, kind: kindModel},
		settingDef{key: SettingExamGenTemp, kind: kindFloat, def: "0.5", min: 0, max: 1.5},
		settingDef{key: SettingExamGenMaxTokens, kind: kindInt, def: "6000", min: 1000, max: 16000},
		settingDef{key: SettingExamGradeTemp, kind: kindFloat, def: "0.3", min: 0, max: 1.5},
		settingDef{key: SettingExamGradeMaxTokens, kind: kindInt, def: "5000", min: 1000, max: 16000},
		settingDef{key: SettingExamGenPrompt, kind: kindPrompt, def: examGeneratePrompt},
		settingDef{key: SettingExamGradePrompt, kind: kindPrompt, def: examGradePrompt},
		settingDef{key: SettingExamTokenTTLDays, kind: kindInt, def: "7", min: 1, max: 30},
		settingDef{key: SettingExamGraderMode, kind: kindInt, def: "0", min: examGraderOff, max: examGraderShadow},
		settingDef{key: SettingExamRecHirePct, kind: kindInt, def: strconv.Itoa(defaultRecHirePct), min: 1, max: 100},
		settingDef{key: SettingExamRecCautionPct, kind: kindInt, def: strconv.Itoa(defaultRecCautionPct), min: 0, max: 99},
	)
}

// ExamConfig is the exam settings in force for one call, read once at its start.
type ExamConfig struct {
	Generate     MasterConfig
	Grade        MasterConfig
	TokenTTLDays int
	GraderMode   int
	HirePct      int
	CautionPct   int // both already checked: examThresholds
}

// ExamConfig reads the exam settings. A missing or unreadable value is the default, like Config.
func (s *SettingsStore) ExamConfig(ctx context.Context) (ExamConfig, error) {
	rows, err := s.stored(ctx)
	if err != nil {
		return ExamConfig{}, err
	}
	str := func(key string) string {
		d, _ := settingDefOf(key)
		if v, ok := rows[key]; ok && (d.kind != kindPrompt || strings.TrimSpace(v) != "") {
			return strings.TrimSpace(v)
		}
		return d.def
	}
	num := func(key string) float64 {
		d, _ := settingDefOf(key)
		if f, err := strconv.ParseFloat(str(key), 64); err == nil && f >= d.min && f <= d.max {
			return f
		}
		f, _ := strconv.ParseFloat(d.def, 64)
		return f
	}
	hire, caution := examThresholds(int(num(SettingExamRecHirePct)), int(num(SettingExamRecCautionPct)))
	return ExamConfig{
		Generate:     MasterConfig{Prompt: str(SettingExamGenPrompt), Model: str(SettingExamModel), Temperature: num(SettingExamGenTemp), MaxTokens: int(num(SettingExamGenMaxTokens))},
		Grade:        MasterConfig{Prompt: str(SettingExamGradePrompt), Model: str(SettingExamModel), Temperature: num(SettingExamGradeTemp), MaxTokens: int(num(SettingExamGradeMaxTokens))},
		TokenTTLDays: int(num(SettingExamTokenTTLDays)),
		GraderMode:   int(num(SettingExamGraderMode)),
		HirePct:      hire,
		CautionPct:   caution,
	}, nil
}

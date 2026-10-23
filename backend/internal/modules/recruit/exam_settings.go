package recruit

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// The settings of the written exam live in the same recruit_settings table and whitelist as the intake's (init adds them,
// so that ai_settings.go stays untouched). rims' eight keys keep rims' names and defaults; three are new. The constants
// avoid the word "Setting" in their names on purpose: a frontend test reads the Go source for the keys of the settings
// page, and the exam's settings have a card of their own.
const (
	keyExamModel          = "ai_exam_model"
	keyExamGenTemp        = "ai_exam_generate_temperature"
	keyExamGenMaxTokens   = "ai_exam_generate_max_tokens"
	keyExamGradeTemp      = "ai_exam_grade_temperature"
	keyExamGradeMaxTokens = "ai_exam_grade_max_tokens"
	keyExamGenPrompt      = "prompt_exam_generate"
	keyExamGradePrompt    = "prompt_exam_grade"
	keyExamTokenTTLDays   = "exam_token_ttl_days"
	// keyExamGraderMode: 0 (the default) grades with the generation model only and sends nothing to TypeSafe; 1 also
	// lets TypeSafe grade the short answers point by point, in the shadow: what it says is recorded next to the
	// result (grade_result.shadow) and never changes a score or a recommendation.
	keyExamGraderMode    = "exam_grader_mode"
	keyExamRecHirePct    = "exam_rec_hire_pct"
	keyExamRecCautionPct = "exam_rec_caution_pct"
)

// The values of exam_grader_mode.
const (
	examGraderOff    = 0
	examGraderShadow = 1
)

func init() {
	settingDefs = append(settingDefs,
		settingDef{key: keyExamModel, kind: kindModel},
		settingDef{key: keyExamGenTemp, kind: kindFloat, def: "0.5", min: 0, max: 1.5},
		settingDef{key: keyExamGenMaxTokens, kind: kindInt, def: "6000", min: 1000, max: 16000},
		settingDef{key: keyExamGradeTemp, kind: kindFloat, def: "0.3", min: 0, max: 1.5},
		settingDef{key: keyExamGradeMaxTokens, kind: kindInt, def: "5000", min: 1000, max: 16000},
		settingDef{key: keyExamGenPrompt, kind: kindPrompt, def: examGeneratePrompt},
		settingDef{key: keyExamGradePrompt, kind: kindPrompt, def: examGradePrompt},
		settingDef{key: keyExamTokenTTLDays, kind: kindInt, def: "7", min: 1, max: 30},
		settingDef{key: keyExamGraderMode, kind: kindInt, def: "0", min: examGraderOff, max: examGraderShadow},
		settingDef{key: keyExamRecHirePct, kind: kindInt, def: strconv.Itoa(defaultRecHirePct), min: 1, max: 100},
		settingDef{key: keyExamRecCautionPct, kind: kindInt, def: strconv.Itoa(defaultRecCautionPct), min: 0, max: 99},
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
	hire, caution := examThresholds(int(num(keyExamRecHirePct)), int(num(keyExamRecCautionPct)))
	return ExamConfig{
		Generate:     MasterConfig{Prompt: str(keyExamGenPrompt), Model: str(keyExamModel), Temperature: num(keyExamGenTemp), MaxTokens: int(num(keyExamGenMaxTokens))},
		Grade:        MasterConfig{Prompt: str(keyExamGradePrompt), Model: str(keyExamModel), Temperature: num(keyExamGradeTemp), MaxTokens: int(num(keyExamGradeMaxTokens))},
		TokenTTLDays: int(num(keyExamTokenTTLDays)),
		GraderMode:   int(num(keyExamGraderMode)),
		HirePct:      hire,
		CautionPct:   caution,
	}, nil
}

// checkExamThresholds refuses a recommendation threshold that would leave the pair contradicting itself (the cautious
// one not below the hiring one): examThresholds would then ignore both and grade with the defaults, silently. The
// other threshold is the stored one, or its default.
func (s *SettingsStore) checkExamThresholds(ctx context.Context, key string, v string) error {
	if key != keyExamRecHirePct && key != keyExamRecCautionPct {
		return nil
	}
	rows, err := s.stored(ctx)
	if err != nil {
		return err
	}
	other := func(k string, def int) int {
		if n, err := strconv.Atoi(strings.TrimSpace(rows[k])); err == nil {
			return n
		}
		return def
	}
	n, _ := strconv.Atoi(v) // validated already
	var lo, hi float64
	switch {
	case key == keyExamRecHirePct && n <= other(keyExamRecCautionPct, defaultRecCautionPct):
		lo, hi = float64(other(keyExamRecCautionPct, defaultRecCautionPct)+1), 100
	case key == keyExamRecCautionPct && n >= other(keyExamRecHirePct, defaultRecHirePct):
		lo, hi = 0, float64(other(keyExamRecHirePct, defaultRecHirePct)-1)
	default:
		return nil
	}
	return &SettingInvalidError{Key: key, Min: &lo, Max: &hi, Message: fmt.Sprintf("谨慎阈值必须低于推荐进面阈值，当前可取 %v 到 %v", lo, hi)}
}

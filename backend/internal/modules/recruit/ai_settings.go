package recruit

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The AI settings of the intake: the models, temperatures and token limits of the two masters and their prompts,
// plus the optional vision model. They live in recruit_settings (key, value). A key without a row has its default;
// the API key and the base URL are not settings at all, they stay in the environment (AI_API_KEY, AI_BASE_URL).

// Setting keys.
const (
	SettingCleanModel       = "ai_clean_model"
	SettingCleanTemperature = "ai_clean_temperature"
	SettingCleanMaxTokens   = "ai_clean_max_tokens"
	SettingAnalyzeModel     = "ai_analyze_model"
	SettingAnalyzeTemp      = "ai_analyze_master_temperature"
	SettingAnalyzeMaxTokens = "ai_analyze_master_max_tokens"
	SettingCleanPrompt      = "prompt_clean_master"
	SettingAnalyzePrompt    = "prompt_analyze_master"
	// SettingVisionModel names a vision-capable model that reads scanned PDFs and picture resumes; empty (the
	// default) means the environment's AI_MODEL, so the path is off only when that is empty too.
	SettingVisionModel = "ai_vision_model"
)

type settingKind int

const (
	kindModel settingKind = iota
	kindFloat
	kindInt
	kindPrompt
)

type settingDef struct {
	key      string
	kind     settingKind
	def      string // the default shown and used (a prompt's is the code's text)
	min, max float64
	plain    bool // a prompt that asks for plain text: it need not mention JSON (the report insight's)
}

const (
	maxModelNameLen = 128
	maxPromptLen    = 20000
)

// settingDefs is the whitelist, in the order the settings page lists them. The defaults are rims': the cleaning
// master at temperature 0.2 and 6000 tokens, the analysis master at 0.3 and 5000; an empty model means the
// environment's AI_MODEL.
var settingDefs = []settingDef{
	{key: SettingCleanModel, kind: kindModel},
	{key: SettingCleanTemperature, kind: kindFloat, def: "0.2", min: 0, max: 1.5},
	{key: SettingCleanMaxTokens, kind: kindInt, def: "6000", min: 1000, max: 16000},
	{key: SettingAnalyzeModel, kind: kindModel},
	{key: SettingAnalyzeTemp, kind: kindFloat, def: "0.3", min: 0, max: 1.5},
	{key: SettingAnalyzeMaxTokens, kind: kindInt, def: "5000", min: 1000, max: 16000},
	{key: SettingCleanPrompt, kind: kindPrompt, def: cleanMasterPrompt},
	{key: SettingAnalyzePrompt, kind: kindPrompt, def: analyzeMasterPrompt},
	{key: SettingVisionModel, kind: kindModel},
}

func settingDefOf(key string) (settingDef, bool) {
	for _, d := range settingDefs {
		if d.key == key {
			return d, true
		}
	}
	return settingDef{}, false
}

// SettingsView is the answer of the settings endpoints: the effective value of every key, the defaults, and which
// keys carry an administrator's value. EnvModel is the model that an empty model setting falls back to (the
// environment's AI_MODEL, not a secret), AIConfigured whether an API key is set at all.
type SettingsView struct {
	Values       map[string]string `json:"values"`
	Defaults     map[string]string `json:"defaults"`
	Overridden   []string          `json:"overridden"`
	EnvModel     string            `json:"env_model"`
	AIConfigured bool              `json:"ai_configured"`
}

// SettingInvalidError is a value the settings refuse (RECRUIT_SETTING_INVALID, details {key, min, max}; min and
// max only for the numbers, max also for the texts).
type SettingInvalidError struct {
	Key      string
	Min, Max *float64
	Message  string
}

func (e *SettingInvalidError) Error() string { return e.Message }

// SettingsStore reads and writes the AI settings.
type SettingsStore struct {
	pool     *pgxpool.Pool
	envModel string
	aiReady  bool
	// load reads the stored rows; the pool's query unless a test replaces it.
	load func(ctx context.Context) (map[string]string, error)
}

// NewSettingsStore creates the store; envModel is AI_MODEL, aiReady whether an API key is set.
func NewSettingsStore(pool *pgxpool.Pool, envModel string, aiReady bool) *SettingsStore {
	s := &SettingsStore{pool: pool, envModel: envModel, aiReady: aiReady}
	s.load = s.loadRows
	return s
}

func (s *SettingsStore) stored(ctx context.Context) (map[string]string, error) { return s.load(ctx) }

// loadRows reads every row of the whitelisted keys.
func (s *SettingsStore) loadRows(ctx context.Context) (map[string]string, error) {
	keys := make([]string, len(settingDefs))
	for i, d := range settingDefs {
		keys[i] = d.key
	}
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM recruit_settings WHERE key = ANY($1)`, keys)
	if err != nil {
		return nil, fmt.Errorf("read recruit settings: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// View is every setting with its default and whether it is overridden.
func (s *SettingsStore) View(ctx context.Context) (*SettingsView, error) {
	rows, err := s.stored(ctx)
	if err != nil {
		return nil, err
	}
	v := &SettingsView{Values: map[string]string{}, Defaults: map[string]string{}, Overridden: []string{},
		EnvModel: s.envModel, AIConfigured: s.aiReady}
	for _, d := range settingDefs {
		v.Defaults[d.key] = d.def
		v.Values[d.key] = d.def
		if val, ok := rows[d.key]; ok {
			v.Values[d.key] = val
			v.Overridden = append(v.Overridden, d.key)
		}
	}
	return v, nil
}

// validate cleans a value for its key. Texts are trimmed; a prompt must say JSON (the models are asked for a
// JSON object, which providers refuse unless the prompt mentions it) and an empty prompt means the default.
func validateSetting(d settingDef, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	bad := func(msg string) error { return &SettingInvalidError{Key: d.key, Message: msg} }
	switch d.kind {
	case kindModel:
		if utf8.RuneCountInString(v) > maxModelNameLen {
			m := float64(maxModelNameLen)
			return "", &SettingInvalidError{Key: d.key, Max: &m, Message: fmt.Sprintf("模型名称不能超过 %d 个字符", maxModelNameLen)}
		}
		if strings.ContainsAny(v, " \t\r\n") {
			return "", bad("模型名称不能包含空白字符")
		}
	case kindFloat, kindInt:
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < d.min || f > d.max || (d.kind == kindInt && f != float64(int64(f))) {
			lo, hi := d.min, d.max
			return "", &SettingInvalidError{Key: d.key, Min: &lo, Max: &hi, Message: fmt.Sprintf("取值范围 %v 到 %v", d.min, d.max)}
		}
		if d.kind == kindInt {
			v = strconv.FormatInt(int64(f), 10)
		} else {
			v = strconv.FormatFloat(f, 'f', -1, 64)
		}
	case kindPrompt:
		if utf8.RuneCountInString(v) > maxPromptLen {
			m := float64(maxPromptLen)
			return "", &SettingInvalidError{Key: d.key, Max: &m, Message: fmt.Sprintf("提示词不能超过 %d 个字符", maxPromptLen)}
		}
		if v != "" && !d.plain && !strings.Contains(strings.ToLower(v), "json") {
			return "", bad("提示词必须要求输出 JSON")
		}
	}
	return v, nil
}

// Set saves a value and returns the new view. An empty prompt is no prompt: it takes the override away, like Reset,
// so that the editor shows the default that is in use.
func (s *SettingsStore) Set(ctx context.Context, key, value, userID string) (*SettingsView, error) {
	d, ok := settingDefOf(key)
	if !ok {
		return nil, ErrSettingUnknown
	}
	v, err := validateSetting(d, value)
	if err != nil {
		return nil, err
	}
	if d.kind == kindPrompt && v == "" {
		return s.Reset(ctx, key)
	}
	if err := s.checkExamThresholds(ctx, key, v); err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO recruit_settings (key, value, updated_by_user_id, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by_user_id = EXCLUDED.updated_by_user_id, updated_at = now()`,
		key, v, nullable(userID)); err != nil {
		return nil, fmt.Errorf("save recruit setting: %w", err)
	}
	return s.View(ctx)
}

// Reset removes the administrator's value of a key, so the default applies again.
func (s *SettingsStore) Reset(ctx context.Context, key string) (*SettingsView, error) {
	d, ok := settingDefOf(key)
	if !ok {
		return nil, ErrSettingUnknown
	}
	if err := s.checkExamThresholds(ctx, key, d.def); err != nil { // the default may contradict the other threshold
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM recruit_settings WHERE key = $1`, key); err != nil {
		return nil, fmt.Errorf("reset recruit setting: %w", err)
	}
	return s.View(ctx)
}

// MasterConfig is what one AI call of a master needs.
type MasterConfig struct {
	Prompt      string
	Model       string // "" = the environment's AI_MODEL
	Temperature float64
	MaxTokens   int
}

// AIConfig is the settings in force for one call, read once at its start.
type AIConfig struct {
	Clean       MasterConfig
	Analyze     MasterConfig
	VisionModel string // "" = the environment's AI_MODEL
}

// Config reads the settings in force. A missing or unreadable value is the default, so a bad row (it cannot be
// written through the API, but the table is open to SQL) never stops the intake.
func (s *SettingsStore) Config(ctx context.Context) (AIConfig, error) {
	rows, err := s.stored(ctx)
	if err != nil {
		return AIConfig{}, err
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
	return AIConfig{
		Clean:       MasterConfig{Prompt: str(SettingCleanPrompt), Model: str(SettingCleanModel), Temperature: num(SettingCleanTemperature), MaxTokens: int(num(SettingCleanMaxTokens))},
		Analyze:     MasterConfig{Prompt: str(SettingAnalyzePrompt), Model: str(SettingAnalyzeModel), Temperature: num(SettingAnalyzeTemp), MaxTokens: int(num(SettingAnalyzeMaxTokens))},
		VisionModel: str(SettingVisionModel),
	}, nil
}

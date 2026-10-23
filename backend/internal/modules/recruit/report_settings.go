package recruit

import (
	"context"
	"strconv"
	"strings"
)

// The settings of the AI insight of the recruitment reports (the weekly and monthly report banner). They are rows
// of recruit_settings like the intake's, added to the same whitelist; the API key and the base URL are not
// settings (they stay in the environment).
const (
	SettingReportModel       = "ai_report_model"
	SettingReportTemperature = "ai_report_temperature"
	SettingReportMaxTokens   = "ai_report_max_tokens"
	SettingReportPrompt      = "prompt_report_summary"
)

// reportSummaryPrompt is rims' system prompt of the insight (its _AI_SYSTEM) word for word. It asks for plain
// text, so unlike the intake prompts it does not have to mention JSON (settingDef.plain).
const reportSummaryPrompt = `你是一位资深的招聘运营顾问。基于提供的招聘数据指标，给出一段 180-220 字的洞察总结，
结构必须是：
1. 一句话点出本周/本月的核心进展或主要瓶颈；
2. 用具体数字解释问题原因（漏斗哪一环卡住、哪个项目组拖后腿、哪类薪资段命中率低等）；
3. 给出 3 条下周/下月可执行的优化建议，**必须用 "1. ", "2. ", "3. " 编号**且每条 ≤30 字。

输出为纯文本，不要 Markdown，不要 JSON。`

func init() {
	settingDefs = append(settingDefs,
		settingDef{key: SettingReportModel, kind: kindModel},
		settingDef{key: SettingReportTemperature, kind: kindFloat, def: "0.4", min: 0, max: 1.5},
		settingDef{key: SettingReportMaxTokens, kind: kindInt, def: "600", min: 200, max: 2000},
		settingDef{key: SettingReportPrompt, kind: kindPrompt, def: reportSummaryPrompt, plain: true},
	)
}

// ReportAIConfig is what one generation of the report insight needs.
type ReportAIConfig struct {
	Prompt      string
	Model       string // "" = the environment's AI_MODEL
	EnvModel    string // AI_MODEL, what an empty Model falls back to
	Temperature float64
	MaxTokens   int
}

// EffectiveModel is the model the call uses.
func (c ReportAIConfig) EffectiveModel() string {
	if c.Model != "" {
		return c.Model
	}
	return c.EnvModel
}

// ReportConfig reads the report insight settings in force. A missing or unreadable value is the default, so a bad
// row (it cannot be written through the API, but the table is open to SQL) never stops a report.
func (s *SettingsStore) ReportConfig(ctx context.Context) (ReportAIConfig, error) {
	rows, err := s.stored(ctx)
	if err != nil {
		return ReportAIConfig{}, err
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
	return ReportAIConfig{
		Prompt: str(SettingReportPrompt), Model: str(SettingReportModel), EnvModel: s.envModel,
		Temperature: num(SettingReportTemperature), MaxTokens: int(num(SettingReportMaxTokens)),
	}, nil
}

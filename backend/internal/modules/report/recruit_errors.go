package report

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Errors of the recruitment reports. The wording is the zh.json text of errors.<CODE>. A date or month that is not
// one is {param}; a number out of range, an option that is not on the list (group_by, stage, period ...) is the
// shared REQUEST_PARAM_INVALID with {param}.
var (
	ErrRecruitDateInvalid  = apperrors.Def(http.StatusBadRequest, "REPORT_RECRUIT_DATE_INVALID", "“{{param}}”的日期格式应为 YYYY-MM-DD")
	ErrRecruitMonthInvalid = apperrors.Def(http.StatusBadRequest, "REPORT_RECRUIT_MONTH_INVALID", "月份格式应为 YYYY-MM")
	ErrRecruitRangeOrder   = apperrors.Def(http.StatusBadRequest, "REPORT_RECRUIT_RANGE_ORDER", "开始日期不能晚于结束日期")
	ErrRecruitRangeTooLong = apperrors.Def(http.StatusBadRequest, "REPORT_RECRUIT_RANGE_TOO_LONG", "日期范围不能超过 366 天")
	ErrRecruitNumberRange  = apperrors.Def(http.StatusBadRequest, "REPORT_RECRUIT_NUMBER_OUT_OF_RANGE", "“{{param}}”必须在 {{min}} 到 {{max}} 之间")

	// The AI insight of the weekly and monthly report.
	ErrInsightPeriodInvalid = apperrors.Def(http.StatusBadRequest, "REPORT_RECRUIT_INSIGHT_PERIOD_INVALID", "周报需要从周一开始的整周，月报需要整个月")
	ErrInsightScope         = apperrors.Def(http.StatusForbidden, "REPORT_RECRUIT_INSIGHT_SCOPE", "AI 洞察仅对可查看全部招聘数据的账号开放")
	ErrInsightCooldown      = apperrors.Def(http.StatusTooManyRequests, "REPORT_RECRUIT_INSIGHT_COOLDOWN", "刚刚已经生成过，请一分钟后再重新生成")
	ErrInsightBusy          = apperrors.Def(http.StatusConflict, "REPORT_RECRUIT_INSIGHT_BUSY", "洞察正在生成，请稍后重试")
	ErrInsightSaveFailed    = apperrors.Def(http.StatusInternalServerError, "REPORT_RECRUIT_INSIGHT_SAVE_FAILED", "洞察保存失败，请重试")
	ErrInsightAIFailed      = apperrors.Def(http.StatusBadGateway, "REPORT_RECRUIT_INSIGHT_AI_FAILED", "AI 暂时无法生成洞察，已显示本地摘要")
	ErrInsightAIEmpty       = apperrors.Def(http.StatusBadGateway, "REPORT_RECRUIT_INSIGHT_AI_EMPTY", "AI 没有返回完整的内容，已显示本地摘要")
)

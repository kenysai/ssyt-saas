package settlement

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

var (
	ErrLevelInvalid = apperrors.Def(http.StatusBadRequest, "RATE_CARD_LEVEL_INVALID", "职级不正确")
	ErrRateInvalid  = apperrors.Def(http.StatusBadRequest, "RATE_CARD_RATE_INVALID", "单价必须大于 0")
	// ErrBackdated carries the newest date of the level: a price only ever starts later than the last one.
	ErrBackdated = apperrors.Def(http.StatusConflict, "RATE_CARD_BACKDATED", "只能追加比 {{latest}} 更晚生效的单价")
	ErrExists    = apperrors.Def(http.StatusConflict, "RATE_CARD_EXISTS", "该职级在这一天已有单价")

	ErrMonthInvalid  = apperrors.Def(http.StatusBadRequest, "SETTLEMENT_MONTH_INVALID", "月份格式应为 YYYY-MM")
	ErrAlreadyClosed = apperrors.Def(http.StatusConflict, "SETTLEMENT_ALREADY_CLOSED", "{{month}} 已关账，不能再次关账")
	ErrOutOfOrder    = apperrors.Def(http.StatusConflict, "SETTLEMENT_OUT_OF_ORDER", "只能按月份顺序关账，下一个可关账的月份是 {{month}}")
	ErrCannotClose   = apperrors.Def(http.StatusConflict, "SETTLEMENT_CANNOT_CLOSE", "{{month}} 还有 {{count}} 条异常，处理后才能关账")
	// ErrBeforeLaunch refuses a month older than the feature: it was never priced, and closing it would write a debt
	// nobody owed. first is the earliest month a close may write.
	ErrBeforeLaunch = apperrors.Def(http.StatusConflict, "SETTLEMENT_BEFORE_LAUNCH", "{{month}} 早于内部结算开始月份，最早可从 {{first}} 关账")
)

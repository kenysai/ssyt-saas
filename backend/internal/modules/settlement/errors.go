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
)

package asset

import (
	"errors"
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/jackc/pgx/v5/pgconn"
)

// Errors of the asset module.
var (
	ErrAssetNotFound        = apperrors.Def(http.StatusNotFound, "ASSET_NOT_FOUND", "资产不存在")
	ErrCategoryNotFound     = apperrors.Def(http.StatusNotFound, "ASSET_CATEGORY_NOT_FOUND", "资产分类不存在")
	ErrCategoryNameRequired = apperrors.Def(http.StatusBadRequest, "ASSET_CATEGORY_NAME_REQUIRED", "分类名称不能为空")
	ErrInvalidTransition    = apperrors.Def(http.StatusBadRequest, "ASSET_INVALID_TRANSITION", "资产当前状态不能执行此操作") // {action, status}
	ErrAssetNoTaken         = apperrors.Def(http.StatusConflict, "ASSET_NO_TAKEN", "资产编号已存在")
	ErrSerialNumberTaken    = apperrors.Def(http.StatusConflict, "ASSET_SERIAL_TAKEN", "序列号已存在")
)

// The unique constraints of assets (migrations 000015 and 000016); both also count deleted assets.
const (
	constraintAssetNo      = "idx_assets_asset_no"
	constraintSerialNumber = "assets_serial_number_key"
)

// takenError turns a unique violation of the asset number or the serial number into its error; any other error is
// returned as it is.
func takenError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case constraintAssetNo:
			return ErrAssetNoTaken
		case constraintSerialNumber:
			return ErrSerialNumberTaken
		}
	}
	return err
}

package asset

import (
	"errors"
	"net/http"
	"time"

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

	ErrInvalidAssetType      = apperrors.Def(http.StatusBadRequest, "ASSET_TYPE_INVALID", "资产类型不正确")
	ErrInvalidOwnership      = apperrors.Def(http.StatusBadRequest, "ASSET_OWNERSHIP_INVALID", "归属只能是 company、didi、client 或 supplier")
	ErrInvalidStatus         = apperrors.Def(http.StatusBadRequest, "ASSET_STATUS_INVALID", "资产状态不正确")
	ErrAssigneeAmbiguous     = apperrors.Def(http.StatusBadRequest, "ASSET_ASSIGNEE_AMBIGUOUS", "使用人「{{name}}」对应多名员工，请改用员工编号") // {name}
	ErrAssigneeRequired      = apperrors.Def(http.StatusBadRequest, "ASSET_ASSIGNEE_REQUIRED", "在用资产需要填写使用人或外部持有人")
	ErrHolderNeedsAssigned   = apperrors.Def(http.StatusBadRequest, "ASSET_HOLDER_NEEDS_ASSIGNED", "只有在用资产可以填写使用人或外部持有人")
	ErrDepartmentAmbiguous   = apperrors.Def(http.StatusBadRequest, "ASSET_DEPARTMENT_AMBIGUOUS", "部门名称「{{name}}」对应多个部门，请填写 BU 名称") // {name}
	ErrInvalidDate           = apperrors.Def(http.StatusBadRequest, "ASSET_DATE_INVALID", "{{field}}格式应为 YYYY-MM-DD")               // {field}: the JSON name
	ErrInvalidAssignType     = apperrors.Def(http.StatusBadRequest, "ASSET_ASSIGN_TYPE_INVALID", "领用方式只能是领用或借用")
	ErrInvalidOutboundReason = apperrors.Def(http.StatusBadRequest, "ASSET_OUTBOUND_REASON_INVALID", "出库原因不正确")
	ErrEmployeeNotFound      = apperrors.Def(http.StatusBadRequest, "ASSET_EMPLOYEE_NOT_FOUND", "所选员工不存在")
	ErrReferenceNotFound     = apperrors.Def(http.StatusBadRequest, "ASSET_REFERENCE_NOT_FOUND", "所选的{{field}}不存在") // {field}: the JSON name
)

// invalidDate is ASSET_DATE_INVALID for the JSON name of the date field.
func invalidDate(field string) error { return ErrInvalidDate.With("field", field) }

// checkDate accepts "" (no date) and a YYYY-MM-DD date.
func checkDate(field, v string) error {
	if v == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return invalidDate(field)
	}
	return nil
}

// checkAssetType accepts the asset types of the form ("" only where the caller allows it: an update keeps the type).
func checkAssetType(t AssetType) error {
	switch t {
	case AssetTypeLaptop, AssetTypeDesktop, AssetTypeMonitor, AssetTypePhone, AssetTypeTablet, AssetTypePeripheral,
		AssetTypeServer, AssetTypeOther:
		return nil
	}
	return ErrInvalidAssetType
}

// checkOwnership accepts "" (company) and the ownerships of the form.
func checkOwnership(o AssetOwnership) error {
	switch o {
	case "", OwnershipCompany, OwnershipDidi, OwnershipClient, OwnershipSupplier:
		return nil
	}
	return ErrInvalidOwnership
}

// checkStatus accepts "" (the caller decides) and the statuses of the form.
func checkStatus(s AssetStatus) error {
	switch s {
	case "", AssetStatusInStock, AssetStatusAssigned, AssetStatusUnderRepair, AssetStatusPendingRetire, AssetStatusRetired:
		return nil
	}
	return ErrInvalidStatus
}

// The foreign keys of assets, by the JSON name of the field that sets them.
var referenceFields = map[string]string{
	"assets_category_id_fkey":   "category_id",
	"assets_department_id_fkey": "department_id",
	"assets_manager_id_fkey":    "manager_id",
	"assets_assigned_to_fkey":   "employee_id",
}

// referenceError turns a foreign key violation of assets into ASSET_REFERENCE_NOT_FOUND {field}; any other error is
// returned as it is.
func referenceError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		if field, ok := referenceFields[pgErr.ConstraintName]; ok {
			return ErrReferenceNotFound.With("field", field)
		}
	}
	return err
}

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

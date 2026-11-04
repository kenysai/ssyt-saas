package project

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Errors of the client and project module.
var (
	ErrClientNotFound          = apperrors.ClientNotFound
	ErrProjectNotFound         = apperrors.ProjectNotFound
	ErrClientNameRequired      = apperrors.Def(http.StatusBadRequest, "CLIENT_NAME_REQUIRED", "客户名称不能为空")
	ErrClientHasActiveProjects = apperrors.Def(http.StatusConflict, "CLIENT_HAS_ACTIVE_PROJECTS", "客户下还有进行中的项目，不能删除")
	ErrProjectNameRequired     = apperrors.Def(http.StatusBadRequest, "PROJECT_NAME_REQUIRED", "项目名称不能为空")
	ErrProjectClientNotFound   = apperrors.Def(http.StatusBadRequest, "PROJECT_CLIENT_NOT_FOUND", "所选客户不存在")
	ErrOwnerNotFound           = apperrors.Def(http.StatusBadRequest, "PROJECT_OWNER_NOT_FOUND", "所选负责人不存在")
	ErrBUNotFound              = apperrors.Def(http.StatusBadRequest, "PROJECT_BU_NOT_FOUND", "所选所属BU不存在")
	ErrClientOwnerNameTooLong  = apperrors.Def(http.StatusBadRequest, "PROJECT_CLIENT_OWNER_NAME_TOO_LONG", "客户负责人姓名不能超过 100 个字符").With("max", maxClientOwnerName)
	ErrClientOwnerPhoneTooLong = apperrors.Def(http.StatusBadRequest, "PROJECT_CLIENT_OWNER_PHONE_TOO_LONG", "客户负责人电话不能超过 50 个字符").With("max", maxClientOwnerPhone)
	ErrInvalidDate             = apperrors.Def(http.StatusBadRequest, "PROJECT_DATE_INVALID", "{{field}}格式应为 YYYY-MM-DD") // {field}: the JSON name
	ErrInvalidProjectStatus    = apperrors.Def(http.StatusBadRequest, "PROJECT_STATUS_INVALID", "无效的项目状态")
	ErrInvalidStatusTransition = apperrors.Def(http.StatusBadRequest, "PROJECT_STATUS_TRANSITION_INVALID", "当前状态下不能执行这个状态变更") // {from, to}
	ErrAttachmentNotFound      = apperrors.Def(http.StatusNotFound, "PROJECT_ATTACHMENT_NOT_FOUND", "附件不存在")
	ErrImportClientRequired    = apperrors.Def(http.StatusBadRequest, "PROJECT_IMPORT_CLIENT_REQUIRED", "客户名称不能为空")
	ErrImportClientNotFound    = apperrors.Def(http.StatusBadRequest, "PROJECT_IMPORT_CLIENT_NOT_FOUND", "找不到客户“{{client}}”")
	ErrImportOwnerNotFound     = apperrors.Def(http.StatusBadRequest, "PROJECT_IMPORT_OWNER_NOT_FOUND", "找不到工号为“{{employee_no}}”的负责人")
	ErrImportBUNotFound        = apperrors.Def(http.StatusBadRequest, "PROJECT_IMPORT_BU_NOT_FOUND", "找不到所属BU“{{bu}}”")
	ErrImportBURequired        = apperrors.Def(http.StatusBadRequest, "PROJECT_IMPORT_BU_REQUIRED", "所属BU不能为空")
	ErrInvalidBillingType      = apperrors.Def(http.StatusBadRequest, "PROJECT_BILLING_TYPE_INVALID", "计费方式不正确")
	ErrInvalidBillingFrequency = apperrors.Def(http.StatusBadRequest, "PROJECT_BILLING_FREQUENCY_INVALID", "结算周期不正确")
	ErrInvalidClientStatus     = apperrors.Def(http.StatusBadRequest, "PROJECT_CLIENT_STATUS_INVALID", "客户状态不正确")
	ErrInvoicePartyNotFound    = apperrors.Def(http.StatusBadRequest, "PROJECT_INVOICE_PARTY_NOT_FOUND", "所选开票抬头不存在")
	ErrInvoicePartyNameMissing = apperrors.Def(http.StatusBadRequest, "PROJECT_INVOICE_PARTY_NAME_REQUIRED", "开票抬头名称不能为空")
	ErrInvoicePartyFieldLong   = apperrors.Def(http.StatusBadRequest, "PROJECT_INVOICE_PARTY_FIELD_TOO_LONG", "{{field}}不能超过 {{max}} 个字符") // {field}: the JSON name
)

// checkBilling accepts "" (not given) and the billing types and frequencies of the project form (BILLING_TYPES and
// BILLING_FREQUENCIES of ProjectListPage).
func checkBilling(billingType, frequency string) error {
	switch billingType {
	case "", "fixed_price", "time_materials", "monthly":
	default:
		return ErrInvalidBillingType
	}
	switch frequency {
	case "", "monthly", "quarterly", "milestone":
	default:
		return ErrInvalidBillingFrequency
	}
	return nil
}

// invalidDate is PROJECT_DATE_INVALID for the JSON name of the date field.
func invalidDate(field string) error { return ErrInvalidDate.With("field", field) }

// invoicePartyFieldTooLong is PROJECT_INVOICE_PARTY_FIELD_TOO_LONG for the JSON name of the field and its limit.
func invoicePartyFieldTooLong(field string, max int) error {
	return ErrInvoicePartyFieldLong.With("field", field, "max", max)
}

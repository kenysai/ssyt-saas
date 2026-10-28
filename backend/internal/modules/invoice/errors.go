package invoice

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Errors of the invoice module. Field names in details are the JSON names; a nested one is joined with "_"
// (bill_to_name), and a line item is named by its number ({item}).
var (
	ErrSellerNotFound      = apperrors.Def(http.StatusNotFound, "INVOICE_SELLER_NOT_FOUND", "开票方不存在")
	ErrInvoiceNotFound     = apperrors.Def(http.StatusNotFound, "INVOICE_NOT_FOUND", "发票不存在")
	ErrPartyNotFound       = apperrors.Def(http.StatusNotFound, "INVOICE_PARTY_NOT_FOUND", "已保存的客户不存在")
	ErrSellerNameRequired  = apperrors.Def(http.StatusBadRequest, "INVOICE_SELLER_NAME_REQUIRED", "开票方名称不能为空")
	ErrInvalidSuffix       = apperrors.Def(http.StatusBadRequest, "INVOICE_SUFFIX_INVALID", "发票后缀只能是 1–10 位字母或数字")
	ErrFieldTooLong        = apperrors.Def(http.StatusBadRequest, "INVOICE_FIELD_TOO_LONG", "{{field}}不能超过 {{max}} 个字符")
	ErrDateInvalid         = apperrors.Def(http.StatusBadRequest, "INVOICE_DATE_INVALID", "{{field}}格式应为 2026-08-07 这样的日期")
	ErrCurrency            = apperrors.Def(http.StatusBadRequest, "INVOICE_CURRENCY_UNSUPPORTED", "不支持币种“{{currency}}”")
	ErrBillToNameRequired  = apperrors.Def(http.StatusBadRequest, "INVOICE_BILL_TO_NAME_REQUIRED", "请填写收票方名称")
	ErrItemsRequired       = apperrors.Def(http.StatusBadRequest, "INVOICE_ITEMS_REQUIRED", "至少需要一条明细")
	ErrItemsTooMany        = apperrors.Def(http.StatusBadRequest, "INVOICE_ITEMS_TOO_MANY", "一张发票最多 {{max}} 条明细")
	ErrItemDescription     = apperrors.Def(http.StatusBadRequest, "INVOICE_ITEM_DESCRIPTION_REQUIRED", "第 {{item}} 行缺少描述")
	ErrItemQuantity        = apperrors.Def(http.StatusBadRequest, "INVOICE_ITEM_QUANTITY_INVALID", "第 {{item}} 行数量必须是正数，最多两位小数，不超过 {{max}}")
	ErrItemPrice           = apperrors.Def(http.StatusBadRequest, "INVOICE_ITEM_PRICE_INVALID", "第 {{item}} 行单价不能为负，最多两位小数")
	ErrTaxRate             = apperrors.Def(http.StatusBadRequest, "INVOICE_TAX_RATE_INVALID", "税率必须在 0–100 之间，最多两位小数")
	ErrShipping            = apperrors.Def(http.StatusBadRequest, "INVOICE_SHIPPING_INVALID", "运费不能为负，最多两位小数")
	ErrSellerInvalid       = apperrors.Def(http.StatusBadRequest, "INVOICE_SELLER_INVALID", "所选开票方不存在")
	ErrVoidReasonRequired  = apperrors.Def(http.StatusBadRequest, "INVOICE_VOID_REASON_REQUIRED", "作废发票必须填写原因")
	ErrPartyNameRequired   = apperrors.Def(http.StatusBadRequest, "INVOICE_PARTY_NAME_REQUIRED", "客户名称不能为空")
	ErrDeleteDefaultSeller = apperrors.Def(http.StatusConflict, "INVOICE_DEFAULT_SELLER_UNDELETABLE", "默认开票方不能删除，请先把其他开票方设为默认")
	ErrUnsetDefaultSeller  = apperrors.Def(http.StatusConflict, "INVOICE_DEFAULT_SELLER_REQUIRED", "不能取消默认开票方，请把其他开票方设为默认")
	ErrInvoiceAlreadyVoid  = apperrors.Def(http.StatusConflict, "INVOICE_ALREADY_VOID", "该发票已作废")
	ErrPartyExists         = apperrors.Def(http.StatusConflict, "INVOICE_PARTY_TAKEN", "已存在同名同地址的客户")
	ErrPartyInUse          = apperrors.Def(http.StatusConflict, "INVOICE_PARTY_IN_USE", "该抬头已被项目或发票使用，不能删除")
)

// fieldTooLong is INVOICE_FIELD_TOO_LONG for the field and its limit.
func fieldTooLong(field string, max int) *apperrors.AppError {
	return ErrFieldTooLong.With("field", field, "max", max)
}

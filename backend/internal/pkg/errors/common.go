package errors

import (
	"net/http"
	"unicode/utf8"
)

// Errors every module can answer with. The messages are the zh.json texts of errors.<CODE>.
var (
	Internal        = Def(http.StatusInternalServerError, "INTERNAL_ERROR", "服务器出错了，请稍后重试")
	Unauthorized    = Def(http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
	Forbidden       = Def(http.StatusForbidden, "FORBIDDEN", "没有权限执行此操作")
	NotFound        = Def(http.StatusNotFound, "NOT_FOUND", "记录不存在或已被删除")
	RouteNotFound   = Def(http.StatusNotFound, "ROUTE_NOT_FOUND", "请求的接口不存在")
	TooManyRequests = Def(http.StatusTooManyRequests, "TOO_MANY_REQUESTS", "操作太频繁，请稍后再试")

	// The request itself: a body that is not JSON of the right shape, a missing or wrong field ({field}: the
	// JSON name), a path or query parameter that is missing or not what it should be ({param}).
	BodyInvalid   = Def(http.StatusBadRequest, "REQUEST_BODY_INVALID", "请求内容格式不正确")
	FieldRequired = Def(http.StatusBadRequest, "REQUEST_FIELD_REQUIRED", "请填写{{field}}")
	FieldInvalid  = Def(http.StatusBadRequest, "REQUEST_FIELD_INVALID", "{{field}}的值不正确")
	FieldTooLong  = Def(http.StatusBadRequest, "REQUEST_FIELD_TOO_LONG", "{{field}}不能超过 {{max}} 个字符")
	ParamInvalid  = Def(http.StatusBadRequest, "REQUEST_PARAM_INVALID", "参数“{{param}}”缺失或不正确")

	ReorderNoItems  = Def(http.StatusBadRequest, "REORDER_NO_ITEMS", "没有需要排序的项目")
	ImportNoRows    = Def(http.StatusBadRequest, "IMPORT_NO_ROWS", "没有可导入的数据")
	ImportRowFailed = Def(http.StatusBadRequest, "IMPORT_ROW_FAILED", "该行导入失败") // only ever a row of an import result
)

// Required is REQUEST_FIELD_REQUIRED for the JSON field name.
func Required(field string) *AppError { return FieldRequired.With("field", field) }

// Invalid is REQUEST_FIELD_INVALID for the JSON field name: a value the field does not accept.
func Invalid(field string) *AppError { return FieldInvalid.With("field", field) }

// TooLong is REQUEST_FIELD_TOO_LONG for the JSON field name and its limit in characters.
func TooLong(field string, max int) *AppError { return FieldTooLong.With("field", field, "max", max) }

// CheckLen is TooLong when value has more than max characters (what a VARCHAR(max) column holds), else nil.
func CheckLen(field, value string, max int) error {
	if utf8.RuneCountInString(value) > max {
		return TooLong(field, max)
	}
	return nil
}

// FirstErr is the first error that is not nil (several checks of one input, reported one at a time).
func FirstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// Param is REQUEST_PARAM_INVALID for the path or query parameter name.
func Param(name string) *AppError { return ParamInvalid.With("param", name) }

// What the database refuses of a value that passed the request checks: a number outside its column (or outside
// int4 before it even leaves the driver), or text holding a NUL character. See FromDatabase.
var (
	ValueOutOfRange = Def(http.StatusBadRequest, "REQUEST_VALUE_OUT_OF_RANGE", "数值超出允许范围")
	TextInvalid     = Def(http.StatusBadRequest, "REQUEST_TEXT_INVALID", "内容含有无法保存的字符")
)

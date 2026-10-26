package allocation

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Errors of the allocation module (assignments, adjustments, certifications and the month filters the reports share).
var (
	// Month filters (also used by the report module).
	ErrMonthRequired = apperrors.Def(http.StatusBadRequest, "ALLOCATION_MONTH_REQUIRED", "请选择月份（YYYY-MM）")
	ErrMonthFormat   = apperrors.Def(http.StatusBadRequest, "ALLOCATION_MONTH_INVALID", "月份格式不正确，应为 YYYY-MM")
	ErrRangeRequired = apperrors.Def(http.StatusBadRequest, "ALLOCATION_RANGE_REQUIRED", "请同时选择开始和结束月份")
	ErrRangeFormat   = apperrors.Def(http.StatusBadRequest, "ALLOCATION_RANGE_INVALID", "开始和结束月份格式应为 YYYY-MM")
	ErrRangeOrder    = apperrors.Def(http.StatusBadRequest, "ALLOCATION_RANGE_ORDER", "结束月份不能早于开始月份")
	ErrRangeTooLong  = apperrors.Def(http.StatusBadRequest, "ALLOCATION_RANGE_TOO_LONG", "时间范围不能超过 12 个月").With("max", MaxRangeMonths)

	// Dates and percentages of a request.
	ErrJoinDateFormat        = apperrors.Def(http.StatusBadRequest, "ALLOCATION_JOIN_DATE_INVALID", "加入日期格式不正确，应为 YYYY-MM-DD")
	ErrLeaveDateFormat       = apperrors.Def(http.StatusBadRequest, "ALLOCATION_LEAVE_DATE_INVALID", "离开日期格式不正确，应为 YYYY-MM-DD")
	ErrPlannedLeaveFormat    = apperrors.Def(http.StatusBadRequest, "ALLOCATION_PLANNED_LEAVE_INVALID", "计划离开日期格式不正确，应为 YYYY-MM-DD")
	ErrLeaveBeforeJoin       = apperrors.Def(http.StatusBadRequest, "ALLOCATION_LEAVE_BEFORE_JOIN", "离开日期不能早于加入日期")
	ErrAllocationPctRange    = apperrors.Def(http.StatusBadRequest, "ALLOCATION_PCT_OUT_OF_RANGE", "占比必须在 0 到 100 之间")
	ErrAdjustedPctRange      = apperrors.Def(http.StatusBadRequest, "ALLOCATION_ADJUSTED_PCT_OUT_OF_RANGE", "调整后占比必须在 0 到 100 之间")
	ErrAdjustmentMonthFormat = apperrors.Def(http.StatusBadRequest, "ALLOCATION_ADJUSTMENT_MONTH_INVALID", "调整月份格式不正确，应为 YYYY-MM-DD")
	ErrCertifiedAtFormat     = apperrors.Def(http.StatusBadRequest, "ALLOCATION_CERTIFIED_AT_INVALID", "认证日期格式不正确，应为 YYYY-MM-DD")

	// Splitting an employee's 100% across parallel assignments. ErrSharesRange carries {max}: 100, or 99 for the
	// share of a new assignment that runs next to others; ErrSharesSum carries the {total} that was sent.
	ErrSharesMismatch = apperrors.Def(http.StatusBadRequest, "ALLOCATION_SHARES_MISMATCH", "占比需覆盖所有重叠的分配")
	ErrSharesRange    = apperrors.Def(http.StatusBadRequest, "ALLOCATION_SHARE_OUT_OF_RANGE", "每项占比必须在 1 到 {{max}} 之间")
	ErrSharesSum      = apperrors.Def(http.StatusBadRequest, "ALLOCATION_SHARES_SUM", "占比合计必须为 100%")
	ErrUseRebalance   = apperrors.Def(http.StatusBadRequest, "ALLOCATION_USE_REBALANCE", "该分配与其他分配并行，请通过“调整占比”修改")

	// The life of an assignment.
	ErrAlreadyAssigned        = apperrors.Def(http.StatusBadRequest, "ALLOCATION_ALREADY_ASSIGNED", "该员工已在此项目中")
	ErrLeftImmutable          = apperrors.Def(http.StatusBadRequest, "ALLOCATION_LEFT_IMMUTABLE", "已离开的分配不能修改")
	ErrAssignmentAlreadyLeft  = apperrors.Def(http.StatusBadRequest, "ALLOCATION_ALREADY_LEFT", "该员工已离开此项目")
	ErrWithdrawReasonRequired = apperrors.Def(http.StatusBadRequest, "ALLOCATION_WITHDRAW_REASON_REQUIRED", "撤回分配必须填写原因")
	// ErrReasonTooLong: the reason of a withdrawal or a leave is kept in the change log, whose remarks hold 500.
	ErrReasonTooLong         = apperrors.Def(http.StatusBadRequest, "ALLOCATION_REASON_TOO_LONG", "原因不能超过 500 个字符").With("max", 500)
	ErrWithdrawReasonTooLong = ErrReasonTooLong
	ErrLeaveReasonTooLong    = ErrReasonTooLong
	ErrTransferDateFormat    = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRANSFER_DATE_INVALID", "生效日期和计划离开日期格式应为 YYYY-MM-DD")
	ErrTransferSameProject   = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRANSFER_SAME_PROJECT", "目标项目不能与当前项目相同")
	ErrTransferDate          = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRANSFER_DATE_OUT_OF_RANGE", "生效日期必须晚于加入日期并早于计划离开日期")
	ErrTransferShare         = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRANSFER_SHARE_INVALID", "转出占比必须在 1 到当前占比之间") // {max}: the current share
	// ErrOverlapsEnded: the new period shares days with an assignment of the person that has ended, so both would
	// count for those days. details: reason "overlaps_ended_assignment" (the screen reads it), project, join_date, end_date.
	ErrOverlapsEnded = apperrors.Def(http.StatusConflict, "ALLOCATION_OVERLAPS_ENDED", "新的时间段与已结束的分配“{{project}}”（{{join_date}} ~ {{end_date}}）重叠")

	// Adjustments.
	ErrAdjustmentNotFound = apperrors.Def(http.StatusNotFound, "ALLOCATION_ADJUSTMENT_NOT_FOUND", "调整记录不存在")
	ErrAdjustmentApproved = apperrors.Def(http.StatusConflict, "ALLOCATION_ADJUSTMENT_APPROVED", "该调整已审批")

	// Certifications.
	ErrCertFilterRequired       = apperrors.Def(http.StatusBadRequest, "ALLOCATION_CERT_FILTER_REQUIRED", "请指定员工或项目")
	ErrClientCertFilterRequired = apperrors.Def(http.StatusBadRequest, "ALLOCATION_CLIENT_CERT_FILTER_REQUIRED", "请指定员工或客户")
	ErrCertNotFound             = apperrors.Def(http.StatusNotFound, "ALLOCATION_CERT_NOT_FOUND", "认证记录不存在")
	ErrClientCertNotFound       = apperrors.Def(http.StatusNotFound, "ALLOCATION_CLIENT_CERT_NOT_FOUND", "客户认证记录不存在")
	ErrCertTaken                = apperrors.Def(http.StatusConflict, "ALLOCATION_CERT_TAKEN", "该员工在此项目已有同级认证")
	ErrClientCertTaken          = apperrors.Def(http.StatusConflict, "ALLOCATION_CLIENT_CERT_TAKEN", "该员工在此客户已有同级认证")

	// Tracking notes.
	ErrTrackingNoteFilterRequired  = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRACKING_FILTER_REQUIRED", "请指定员工、项目或分配记录")
	ErrTrackingNoteContentRequired = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRACKING_CONTENT_REQUIRED", "请填写追踪记录内容")
	ErrTrackingNoteContentTooLong  = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRACKING_CONTENT_TOO_LONG", "追踪记录内容不能超过 2000 个字符").With("max", 2000)
	ErrTrackingNoteDateFormat      = apperrors.Def(http.StatusBadRequest, "ALLOCATION_TRACKING_DATE_INVALID", "日期格式不正确，应为 YYYY-MM-DD")
	ErrTrackingNoteNotFound        = apperrors.Def(http.StatusNotFound, "ALLOCATION_TRACKING_NOT_FOUND", "追踪记录不存在")
)

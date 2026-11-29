package wecom

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Errors of the WeCom module: approvals, calendar, notifications, the organization sync and its callback.
var (
	// ErrApprovalNotFound: also what HandleCallback returns for an approval this system did not start (the
	// callback acknowledges it; only the API answers it as a 404).
	ErrApprovalNotFound         = apperrors.Def(http.StatusNotFound, "WECOM_APPROVAL_NOT_FOUND", "审批不存在")
	ErrApprovalNotPending       = apperrors.Def(http.StatusConflict, "WECOM_APPROVAL_NOT_PENDING", "只能撤销待审批的申请")
	ErrInitiatorNotFound        = apperrors.Def(http.StatusBadRequest, "WECOM_INITIATOR_NOT_FOUND", "发起人不存在")
	ErrInitiatorNotBound        = apperrors.Def(http.StatusBadRequest, "WECOM_INITIATOR_NOT_BOUND", "发起人没有绑定企业微信账号")
	ErrEventNotFound            = apperrors.Def(http.StatusNotFound, "WECOM_EVENT_NOT_FOUND", "日程不存在")
	ErrEventCompleted           = apperrors.Def(http.StatusConflict, "WECOM_EVENT_COMPLETED", "已完成的日程不能修改或取消")
	ErrEventTimeInvalid         = apperrors.Def(http.StatusBadRequest, "WECOM_EVENT_TIME_INVALID", "{{field}}格式应为 RFC3339 时间，例如 2026-01-01T09:00:00Z")
	ErrEventOrganizerNotFound   = apperrors.Def(http.StatusBadRequest, "WECOM_EVENT_ORGANIZER_NOT_FOUND", "日程的组织者不存在")
	ErrEventAttendeeNotFound    = apperrors.Def(http.StatusBadRequest, "WECOM_EVENT_ATTENDEE_NOT_FOUND", "参会人不存在") // details: {id}
	ErrNotificationNoRecipients = apperrors.Def(http.StatusBadRequest, "WECOM_NOTIFICATION_NO_RECIPIENTS", "请至少选择一个接收人、部门或标签")
	ErrNotificationTypeInvalid  = apperrors.Def(http.StatusBadRequest, "WECOM_NOTIFICATION_TYPE_INVALID", "消息类型只能是文本、Markdown 或卡片")
	ErrApprovalTypeInvalid      = apperrors.Def(http.StatusBadRequest, "WECOM_APPROVAL_TYPE_INVALID", "审批类型不正确")
	ErrNotificationNotFound     = apperrors.Def(http.StatusNotFound, "WECOM_NOTIFICATION_NOT_FOUND", "通知不存在")
	ErrSyncRecordNotFound       = apperrors.Def(http.StatusNotFound, "WECOM_SYNC_RECORD_NOT_FOUND", "同步记录不存在")
	ErrChangeNotFound           = apperrors.Def(http.StatusNotFound, "WECOM_CHANGE_NOT_FOUND", "待审核变更不存在")
	ErrChangeReviewed           = apperrors.Def(http.StatusConflict, "WECOM_CHANGE_ALREADY_REVIEWED", "该变更已处理")
	// ErrChangeNotLinkable: only a staged "new member" can be pointed at an existing employee.
	ErrChangeNotLinkable = apperrors.Def(http.StatusConflict, "WECOM_CHANGE_NOT_LINKABLE", "只有待审核的新增员工可以关联到已有员工")
	// ErrLinkTargetNotFound: the employee picked to link to does not exist (or was deleted).
	ErrLinkTargetNotFound = apperrors.Def(http.StatusNotFound, "WECOM_LINK_TARGET_NOT_FOUND", "要关联的员工不存在")

	// ErrSyncTargetDeleted: approving a staged change whose local department/employee was soft-deleted after
	// staging. The change is left pending (the transaction rolls back) rather than reviving the deleted row.
	ErrSyncTargetDeleted = apperrors.Def(http.StatusConflict, "WECOM_SYNC_TARGET_DELETED", "目标记录已被删除")
	// ErrSyncTargetChanged: approving a removal whose local record is no longer linked to the WeCom id it was
	// proposed for, i.e. it changed since staging.
	ErrSyncTargetChanged = apperrors.Def(http.StatusConflict, "WECOM_SYNC_TARGET_CHANGED", "提出变更后目标记录已改变，请重新同步")
	// ErrSyncTargetTaken: approving a proposal to link a local record that has since been linked to a different
	// WeCom record.
	ErrSyncTargetTaken = apperrors.Def(http.StatusConflict, "WECOM_SYNC_TARGET_TAKEN", "目标记录已关联其他企业微信记录")
	ErrNoSyncedCompany = apperrors.Def(http.StatusConflict, "WECOM_NO_SYNCED_COMPANY", "尚未配置企业微信同步的公司")

	// ErrOutboundNoSelection: an apply request without employees (the page sent an empty selection).
	ErrOutboundNoSelection = apperrors.Def(http.StatusBadRequest, "WECOM_OUTBOUND_NO_SELECTION", "请先选择要推送的员工")

	ErrAccessDenied      = apperrors.Def(http.StatusBadRequest, "WECOM_ACCESS_DENIED", "企业微信拒绝了通讯录读取，请联系管理员检查企业微信应用的可见范围、权限和可信 IP")
	ErrSyncNoDepartments = apperrors.Def(http.StatusBadRequest, "WECOM_SYNC_NO_DEPARTMENTS", "企业微信没有返回任何部门")
	ErrSyncNoMembers     = apperrors.Def(http.StatusBadRequest, "WECOM_SYNC_NO_MEMBERS", "企业微信没有返回任何成员，请检查应用的可见范围和通讯录权限")

	ErrUnknownLocalDepartment = apperrors.Def(http.StatusBadRequest, "WECOM_LOCAL_DEPARTMENT_NOT_FOUND", "要映射到的部门不存在")
	ErrDepartmentInvalid      = apperrors.Def(http.StatusBadRequest, "WECOM_DEPARTMENT_INVALID", "企业微信部门 {{id}} 无效")

	// The callback is answered to WeCom's servers, not to a person.
	ErrCallbackInvalid  = apperrors.Def(http.StatusBadRequest, "WECOM_CALLBACK_INVALID", "回调内容无效")
	ErrCallbackRejected = apperrors.Def(http.StatusForbidden, "WECOM_CALLBACK_REJECTED", "回调校验失败")
)

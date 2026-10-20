package auth

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// The errors of sign-in, the own account and user/role management. Each has a status and a stable code; the
// handlers answer with response.Error.
var (
	// Authentication of a request (middleware)
	ErrMockRoleInvalid = apperrors.Def(http.StatusUnauthorized, "AUTH_MOCK_ROLE_INVALID", "模拟身份不可用")
	ErrNoRoles         = apperrors.Def(http.StatusUnauthorized, "AUTH_NO_ROLES", "账号未分配任何角色，请联系管理员")

	// Sign-in
	ErrInvalidLogin          = apperrors.Def(http.StatusUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误")
	ErrWeComNotConfigured    = apperrors.Def(http.StatusBadRequest, "AUTH_WECOM_NOT_CONFIGURED", "企业微信登录未配置")
	ErrRefreshUnavailable    = apperrors.Def(http.StatusUnauthorized, "AUTH_REFRESH_UNAVAILABLE", "登录续期不可用，请重新登录")
	ErrWeComNotBound         = apperrors.Def(http.StatusUnauthorized, "AUTH_WECOM_NOT_BOUND", "该企业微信账号尚未绑定系统账号，请先用账号密码登录，并在个人设置里绑定企业微信")
	ErrWeComCodeInvalid      = apperrors.Def(http.StatusUnauthorized, "AUTH_WECOM_CODE_INVALID", "企业微信登录已失效，请重新扫码登录")
	ErrWeComUnavailable      = apperrors.Def(http.StatusBadGateway, "AUTH_WECOM_UNAVAILABLE", "暂时无法连接企业微信，请稍后重试")
	ErrRedirectURIInvalid    = apperrors.Def(http.StatusBadRequest, "AUTH_REDIRECT_URI_INVALID", "回调地址缺失或不在允许列表中")
	ErrPasskeyBeginFailed    = apperrors.Def(http.StatusBadRequest, "AUTH_PASSKEY_BEGIN_FAILED", "无法开始通行密钥注册")
	ErrPasskeyRegisterFailed = apperrors.Def(http.StatusBadRequest, "AUTH_PASSKEY_REGISTER_FAILED", "通行密钥注册失败，请重试")
	ErrPasskeyLoginFailed    = apperrors.Def(http.StatusUnauthorized, "AUTH_PASSKEY_LOGIN_FAILED", "通行密钥登录失败")
	// ErrInvitationInvalid covers every way a link can be unusable (unknown, expired, used, revoked, or its account
	// gone). The caller must not tell them apart: a distinct answer for "expired" versus "never existed" lets
	// someone probe tokens.
	ErrInvitationInvalid = apperrors.Def(http.StatusNotFound, "AUTH_INVITATION_INVALID", "激活链接无效或已过期")

	// The own account
	ErrWeakPassword         = apperrors.Def(http.StatusBadRequest, "AUTH_WEAK_PASSWORD", "密码至少 8 位，且需包含大写字母、小写字母和数字")
	ErrNotLocalAccount      = apperrors.Def(http.StatusBadRequest, "AUTH_NOT_LOCAL_ACCOUNT", "只有账号密码登录的账户才能修改密码")
	ErrCurrentPasswordWrong = apperrors.Def(http.StatusBadRequest, "AUTH_CURRENT_PASSWORD_WRONG", "当前密码不正确")
	ErrWeComVerifyFailed    = apperrors.Def(http.StatusBadRequest, "AUTH_WECOM_VERIFY_FAILED", "无法验证企业微信身份，请重试")
	ErrWeComUserNotInOrg    = apperrors.Def(http.StatusBadRequest, "AUTH_WECOM_USER_NOT_IN_ORG", "该企业微信账号不在本企业通讯录中")
	ErrWeComAlreadyBound    = apperrors.Def(http.StatusConflict, "AUTH_WECOM_ALREADY_BOUND", "该企业微信账号已绑定其他用户")

	// Users
	ErrUserNotFound           = apperrors.Def(http.StatusNotFound, "AUTH_USER_NOT_FOUND", "用户不存在")
	ErrUsernameExists         = apperrors.Def(http.StatusConflict, "AUTH_USERNAME_TAKEN", "用户名已存在")
	ErrUserAlreadyExists      = apperrors.Def(http.StatusConflict, "AUTH_USER_EXISTS", "该用户已存在")
	ErrInvalidStatus          = apperrors.Def(http.StatusBadRequest, "AUTH_INVALID_USER_STATUS", "无效的用户状态")
	ErrUserNotActive          = apperrors.Def(http.StatusBadRequest, "AUTH_USER_NOT_ACTIVE", "该账户未启用")
	ErrCannotDeleteSelf       = apperrors.Def(http.StatusForbidden, "AUTH_CANNOT_DELETE_SELF", "不能删除自己的账户")
	ErrInvitationsUnavailable = apperrors.Def(http.StatusBadRequest, "AUTH_INVITATIONS_UNAVAILABLE", "激活链接功能未启用")
	ErrAssignedRoleNotFound   = apperrors.Def(http.StatusBadRequest, "AUTH_ASSIGNED_ROLE_NOT_FOUND", "所选角色不存在") // details: {id}
	ErrUserEmployeeNotFound   = apperrors.Def(http.StatusBadRequest, "AUTH_USER_EMPLOYEE_NOT_FOUND", "所选员工不存在")

	// Roles
	ErrRoleNotFound            = apperrors.Def(http.StatusNotFound, "AUTH_ROLE_NOT_FOUND", "角色不存在")
	ErrRoleCodeExists          = apperrors.Def(http.StatusConflict, "AUTH_ROLE_CODE_TAKEN", "角色编码已存在")
	ErrInvalidDataScope        = apperrors.Def(http.StatusBadRequest, "AUTH_INVALID_DATA_SCOPE", "数据范围只能是“全部”或“本部门”")
	ErrInvalidRecruitDataScope = apperrors.Def(http.StatusBadRequest, "AUTH_INVALID_RECRUIT_DATA_SCOPE", "招聘数据范围只能是“全部”“本部门”或“本人”")
	ErrRoleIsSystem            = apperrors.Def(http.StatusForbidden, "AUTH_SYSTEM_ROLE", "系统内置角色不能删除")
	ErrUnknownMenu             = apperrors.Def(http.StatusBadRequest, "AUTH_UNKNOWN_MENU", "包含未知的菜单") // details: {menu}
)

// LoginFailure is what LocalLogin returns for a refused sign-in. To everyone outside it is ErrInvalidLogin (same
// message, errors.Is matches), so the client cannot tell a wrong password from an unknown user; Reason is for the
// audit trail only.
type LoginFailure struct {
	Reason string // unknown_or_inactive_user | not_local_account | wrong_password
}

func (e *LoginFailure) Error() string { return ErrInvalidLogin.Error() }
func (e *LoginFailure) Unwrap() error { return ErrInvalidLogin }

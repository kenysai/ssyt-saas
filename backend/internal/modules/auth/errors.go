package auth

import "errors"

// Sentinel errors for the user/role/permission management flows.
// The handler maps these to HTTP status codes (NotFound → 404, Conflict → 409, …).
var (
	ErrUserNotFound      = errors.New("user not found")
	ErrUsernameExists    = errors.New("username already exists")
	ErrUserAlreadyExists = errors.New("user already exists")
	ErrInvalidStatus     = errors.New("invalid user status")
	ErrCannotDeleteSelf  = errors.New("cannot delete your own account")
	ErrRoleNotFound      = errors.New("role not found")
	ErrRoleCodeExists    = errors.New("role code already exists")
	ErrInvalidDataScope  = errors.New("invalid data scope, must be 'all' or 'department'")
	ErrRoleIsSystem      = errors.New("system roles cannot be deleted")
	ErrInvalidLogin      = errors.New("invalid username or password")
	ErrWeakPassword      = errors.New("password must be at least 8 characters with an uppercase letter, a lowercase letter, and a digit")

	// ErrInvalidRecruitDataScope: roles.recruit_data_scope is all, department or own.
	ErrInvalidRecruitDataScope = errors.New("invalid recruitment data scope, must be 'all', 'department' or 'own'")

	ErrWeComAlreadyBound = errors.New("this WeChat Work account is already bound to another user")
)

// LoginFailure is what LocalLogin returns for a refused sign-in. To everyone outside it is ErrInvalidLogin (same
// message, errors.Is matches), so the client cannot tell a wrong password from an unknown user; Reason is for the
// audit trail only.
type LoginFailure struct {
	Reason string // unknown_or_inactive_user | not_local_account | wrong_password
}

func (e *LoginFailure) Error() string { return ErrInvalidLogin.Error() }
func (e *LoginFailure) Unwrap() error { return ErrInvalidLogin }

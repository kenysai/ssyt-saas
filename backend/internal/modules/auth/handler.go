package auth

import (
	"errors"
	"net/url"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Handler handles auth HTTP requests
type Handler struct {
	wecomAuthService *WeComAuthService
	jwtMgr           *JWTManager
	sessionMgr       *SessionManager
	service          *Service
	allowedOrigins   []string
	mockLogin        bool
}

// NewHandler creates a new auth handler
func NewHandler(wecomAuthService *WeComAuthService, jwtMgr *JWTManager, sessionMgr *SessionManager, allowedOrigins []string) *Handler {
	return &Handler{
		wecomAuthService: wecomAuthService,
		jwtMgr:           jwtMgr,
		sessionMgr:       sessionMgr,
		allowedOrigins:   allowedOrigins,
	}
}

// isAllowedRedirectURI validates that the redirect URI's origin is in the allowlist.
// Wildcard "*" is intentionally not accepted — it would allow arbitrary redirects.
func (h *Handler) isAllowedRedirectURI(rawURI string) bool {
	parsed, err := url.Parse(rawURI)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	origin := parsed.Scheme + "://" + parsed.Host
	for _, allowed := range h.allowedOrigins {
		if strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

// mockUserID is the id of the development-only mock admin (see AuthMiddleware).
const mockUserID = "dev_user"

// SetMockLogin records whether the development-only mock login is on, so the profile
// endpoint can answer for the mock user. It is never true outside development.
func (h *Handler) SetMockLogin(enabled bool) {
	h.mockLogin = enabled
}

// LoginOptions tells the login page which sign-in methods this server allows. It is
// public (the page needs it before anyone is signed in) and carries no secrets.
func (h *Handler) LoginOptions(c *gin.Context) {
	response.OK(c, gin.H{"mock_login": h.mockLogin})
}

// MockRoles lists the roles the development mock login can act as. It is public like
// LoginOptions (the switcher needs it as any role, including ones that cannot list roles)
// and does not exist unless mock login is on.
func (h *Handler) MockRoles(c *gin.Context) {
	if !h.mockLogin || h.service == nil {
		response.NotFound(c, "not found")
		return
	}
	list, err := h.service.ListRoles(c.Request.Context())
	if err != nil {
		response.InternalError(c, "failed to list roles")
		return
	}
	type mockRole struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	out := make([]mockRole, 0, len(list.Items))
	for _, r := range list.Items {
		out = append(out, mockRole{Code: r.Code, Name: r.Name})
	}
	response.OK(c, out)
}

// SetService sets the auth service for user operations
func (h *Handler) SetService(service *Service) {
	h.service = service
}

// Login handles WeCom login
func (h *Handler) Login(c *gin.Context) {
	if h.wecomAuthService == nil {
		response.BadRequest(c, "WeCom not configured")
		return
	}

	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	var result *LoginResponse
	var err error

	if req.Type == "oauth" {
		result, err = h.wecomAuthService.LoginByOAuth(c.Request.Context(), req.Code)
	} else {
		// Default to QR code login
		result, err = h.wecomAuthService.LoginByQRCode(c.Request.Context(), req.Code)
	}

	if err != nil {
		if errors.Is(err, ErrWeComNotBound) {
			annotateFailedSignIn(c, "wecom", "wecom_not_bound")
			response.Unauthorized(c, "该企业微信账号尚未绑定系统账号，请先用账号密码登录，并在个人设置里绑定企业微信")
			return
		}
		zap.L().Error("wecom login failed", zap.String("type", req.Type), zap.Error(err))
		annotateFailedSignIn(c, "wecom", "wecom_error")
		response.InternalError(c, "Login failed")
		return
	}

	annotateSignedIn(c, "wecom", result.User)
	response.OK(c, result)
}

// LocalLogin handles username/password login
func (h *Handler) LocalLogin(c *gin.Context) {
	var req LocalLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if h.service == nil {
		response.InternalError(c, "Service not initialized")
		return
	}

	user, err := h.service.LocalLogin(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		// The audit trail learns which of the indistinguishable failures it was; the client never does.
		reason := "error"
		var lf *LoginFailure
		if errors.As(err, &lf) {
			reason = lf.Reason
		}
		audit.Detail(c, "attempted_username", req.Username)
		annotateFailedSignIn(c, "password", reason)
		response.Unauthorized(c, err.Error())
		return
	}

	roleCodes := make([]string, len(user.Roles))
	for i, r := range user.Roles {
		roleCodes[i] = r.Code
	}

	issued, err := issueTokens(c.Request.Context(), h.jwtMgr, h.sessionMgr,
		&JWTClaims{UserID: user.ID, Name: user.Name, Roles: roleCodes}, "")
	if err != nil {
		zap.L().Error("local login: could not issue tokens", zap.Error(err))
		response.InternalError(c, "Failed to create session")
		return
	}
	accessToken, refreshToken := issued.AccessToken, issued.RefreshToken

	resp := &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    7200,
		User: UserInfo{
			UserID:     user.ID,
			EmployeeID: user.EmployeeID,
			Name:       user.Name,
			Avatar:     user.Avatar,
			Roles:      roleCodes,
		},
	}
	annotateSignedIn(c, "password", resp.User)
	response.OK(c, resp)
}

// Logout handles logout
func (h *Handler) Logout(c *gin.Context) {
	claims := GetClaims(c)
	if claims == nil {
		response.Unauthorized(c, "No authentication found")
		return
	}

	if h.wecomAuthService != nil {
		if err := h.wecomAuthService.Logout(c.Request.Context(), claims.SessionKey()); err != nil {
			response.InternalError(c, "Logout failed")
			return
		}
	} else {
		if err := h.sessionMgr.DeleteSession(c.Request.Context(), claims.SessionKey()); err != nil {
			response.InternalError(c, "Logout failed")
			return
		}
	}

	response.NoContent(c)
}

// RefreshToken handles token refresh
func (h *Handler) RefreshToken(c *gin.Context) {
	if h.wecomAuthService == nil {
		response.Unauthorized(c, "WeCom not configured")
		return
	}

	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	result, err := h.wecomAuthService.RefreshToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		audit.Detail(c, "reason", refreshFailureReason(err))
		response.Unauthorized(c, "Invalid refresh token")
		return
	}

	audit.SetActor(c, signedInActor(result.User))
	response.OK(c, result)
}

// Me returns current user info
func (h *Handler) Me(c *gin.Context) {
	claims := GetClaims(c)
	if claims == nil {
		response.Unauthorized(c, "No authentication found")
		return
	}

	response.OK(c, gin.H{
		"user_id":     claims.UserID,
		"employee_id": claims.EmployeeID,
		"name":        claims.Name,
		"roles":       claims.Roles,
	})
}

// MyMenus returns current user's menu permissions
func (h *Handler) MyMenus(c *gin.Context) {
	claims := GetClaims(c)
	if claims == nil {
		response.Unauthorized(c, "No authentication found")
		return
	}

	// Administrators see every menu
	for _, role := range claims.Roles {
		if role == "admin" {
			response.OK(c, &UserMenusResponse{Menus: allMenuCodes()})
			return
		}
	}

	if h.service == nil {
		response.InternalError(c, "Service not initialized")
		return
	}

	menus, err := h.service.GetUserMenus(c.Request.Context(), claims.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, menus)
}

// MyPermissions returns current user's all permissions
func (h *Handler) MyPermissions(c *gin.Context) {
	claims := GetClaims(c)
	if claims == nil {
		response.Unauthorized(c, "No authentication found")
		return
	}

	// Administrators hold every permission; the frontend treats the admin role as passing every check, so
	// this is only the marker for it.
	for _, role := range claims.Roles {
		if role == "admin" {
			response.OK(c, &UserPermissionsResponse{Permissions: []string{"admin:all"}})
			return
		}
	}

	if h.service == nil {
		response.InternalError(c, "Service not initialized")
		return
	}

	perms, err := h.service.GetUserPermissions(c.Request.Context(), claims.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, perms)
}

// WeComQRURL returns the WeCom QR login URL
func (h *Handler) WeComQRURL(c *gin.Context) {
	if h.wecomAuthService == nil {
		response.BadRequest(c, "WeCom not configured")
		return
	}
	redirectURI := c.Query("redirect_uri")
	if redirectURI == "" || !h.isAllowedRedirectURI(redirectURI) {
		response.BadRequest(c, "redirect_uri is required and must be an allowed origin")
		return
	}
	qrURL := h.wecomAuthService.GetQRURL(redirectURI)
	response.OK(c, gin.H{"url": qrURL})
}

// WeComOAuthURL returns the WeCom Web OAuth URL (used for binding flow).
func (h *Handler) WeComOAuthURL(c *gin.Context) {
	if h.wecomAuthService == nil {
		response.BadRequest(c, "WeCom not configured")
		return
	}
	redirectURI := c.Query("redirect_uri")
	if redirectURI == "" || !h.isAllowedRedirectURI(redirectURI) {
		response.BadRequest(c, "redirect_uri is required and must be an allowed origin")
		return
	}
	state := c.DefaultQuery("state", "bind")
	oauthURL := h.wecomAuthService.GetOAuthURL(redirectURI, state)
	response.OK(c, gin.H{"url": oauthURL})
}

// ChangeMyPassword lets the authenticated user change their own password.
func (h *Handler) ChangeMyPassword(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Unauthorized(c, "not authenticated")
		return
	}

	var req struct {
		CurrentPassword string `json:"current_password" binding:"required"`
		NewPassword     string `json:"new_password"     binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if err := ValidatePasswordStrength(req.NewPassword); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	user, err := h.service.GetUserByID(c.Request.Context(), userID)
	if err != nil || user == nil {
		response.NotFound(c, "user not found")
		return
	}

	if user.AuthType != "local" {
		response.BadRequest(c, "password change is only available for local accounts")
		return
	}

	if !CheckPassword(req.CurrentPassword, user.PasswordHash) {
		response.BadRequest(c, "current password is incorrect")
		return
	}

	newHash, err := HashPassword(req.NewPassword)
	if err != nil {
		response.InternalError(c, "failed to hash password")
		return
	}

	if err := h.service.UpdatePasswordHash(c.Request.Context(), userID, newHash); err != nil {
		response.InternalError(c, "failed to update password")
		return
	}

	response.OK(c, gin.H{"message": "password updated"})
}

// GetMyProfile returns the full user profile including wecom_user_id.
func (h *Handler) GetMyProfile(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Unauthorized(c, "not authenticated")
		return
	}

	user, err := h.service.GetMe(c.Request.Context(), userID)
	if err != nil {
		switch {
		case errors.Is(err, ErrUserNotFound):
			// The mock admin has no row in users. With mock login on it gets an empty
			// profile so the settings page works in development; for anyone else a
			// missing account is a plain 404, not a server error.
			if h.mockLogin && userID == mockUserID {
				response.OK(c, &User{ID: mockUserID, Name: "Developer", Status: "active", AuthType: "mock", Roles: []Role{}})
				return
			}
			response.NotFound(c, "user not found")
		default:
			zap.L().Error("load profile failed", zap.String("user_id", userID), zap.Error(err))
			response.InternalError(c, "failed to load profile")
		}
		return
	}

	response.OK(c, user)
}

// BindWeComUser links the current user's account to a WeCom identity via OAuth code.
func (h *Handler) BindWeComUser(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Unauthorized(c, "not authenticated")
		return
	}
	if h.wecomAuthService == nil {
		response.BadRequest(c, "WeCom not configured")
		return
	}

	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	wecomUserID, err := h.wecomAuthService.GetWeComUserIDByCode(c.Request.Context(), req.Code)
	if err != nil {
		response.BadRequest(c, "failed to verify WeCom identity: "+err.Error())
		return
	}
	if wecomUserID == "" {
		response.BadRequest(c, "WeCom user not found in this organization")
		return
	}

	if err := h.service.BindWeComUser(c.Request.Context(), userID, wecomUserID); err != nil {
		if err == ErrWeComAlreadyBound {
			response.BadRequest(c, "this WeCom account is already bound to another user")
			return
		}
		response.InternalError(c, "failed to bind WeCom account")
		return
	}

	response.OK(c, gin.H{"wecom_user_id": wecomUserID})
}

// UnbindWeComUser removes the WeCom binding from the current user.
func (h *Handler) UnbindWeComUser(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Unauthorized(c, "not authenticated")
		return
	}

	if err := h.service.UnbindWeComUser(c.Request.Context(), userID); err != nil {
		response.InternalError(c, "failed to unbind WeCom account")
		return
	}

	response.NoContent(c)
}

// signedInActor is the audit identity of a user who has just signed in (the sign-in endpoints run before
// authentication, so the audit middleware cannot read it from the request).
func signedInActor(u UserInfo) audit.Actor {
	emp := 0
	if u.EmployeeID != nil {
		emp = *u.EmployeeID
	}
	return audit.Actor{UserID: u.UserID, Name: u.Name, EmployeeID: emp, Roles: u.Roles}
}

// annotateSignedIn tells the audit trail who signed in and how. Passwords and tokens never go in.
func annotateSignedIn(c *gin.Context, method string, u UserInfo) {
	audit.SetActor(c, signedInActor(u))
	audit.Detail(c, "method", method)
}

// annotateFailedSignIn records how a sign-in was attempted and why it failed (for the trail only).
func annotateFailedSignIn(c *gin.Context, method, reason string) {
	audit.Detail(c, "method", method)
	audit.Detail(c, "reason", reason)
}

func refreshFailureReason(err error) string {
	switch {
	case errors.Is(err, ErrInvalidToken):
		return "invalid_token"
	case errors.Is(err, ErrSessionExpired):
		return "session_expired"
	}
	return "error"
}

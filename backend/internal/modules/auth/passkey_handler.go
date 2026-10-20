package auth

import (
	"encoding/json"
	"errors"
	"strconv"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type PasskeyHandler struct {
	svc        *PasskeyService
	jwtMgr     *JWTManager
	sessionMgr *SessionManager
}

func NewPasskeyHandler(svc *PasskeyService, jwtMgr *JWTManager, sessionMgr *SessionManager) *PasskeyHandler {
	return &PasskeyHandler{svc: svc, jwtMgr: jwtMgr, sessionMgr: sessionMgr}
}

// RegisterBegin starts a WebAuthn registration ceremony for the authenticated user.
func (h *PasskeyHandler) RegisterBegin(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Error(c, apperrors.Unauthorized)
		return
	}

	creation, err := h.svc.BeginRegistration(c.Request.Context(), userID)
	if err != nil {
		zap.L().Warn("passkey: could not begin the registration", zap.String("user_id", userID), zap.Error(err))
		response.Error(c, ErrPasskeyBeginFailed)
		return
	}

	response.OK(c, creation)
}

// RegisterFinish completes the WebAuthn registration ceremony.
func (h *PasskeyHandler) RegisterFinish(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Error(c, apperrors.Unauthorized)
		return
	}

	// The body contains { "name": "...", "credential": <WebAuthn response> }.
	// We need to pull the name out while passing the raw credential to the library.
	var wrapper struct {
		Name       string          `json:"name" binding:"max=100"` // user_passkeys.name is a VARCHAR(100)
		Credential json.RawMessage `json:"credential"`
	}
	if err := c.ShouldBindJSON(&wrapper); err != nil {
		response.BindError(c, err)
		return
	}

	// Re-inject credential as the request body so the library can parse it.
	c.Request.Body = newRawBody(wrapper.Credential)

	if err := h.svc.FinishRegistration(c.Request.Context(), userID, c.Request, wrapper.Name); err != nil {
		zap.L().Warn("passkey: the registration failed", zap.String("user_id", userID), zap.Error(err))
		response.Error(c, ErrPasskeyRegisterFailed)
		return
	}

	response.OK(c, gin.H{"message": "passkey registered"})
}

// List returns all passkeys for the authenticated user.
func (h *PasskeyHandler) List(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Error(c, apperrors.Unauthorized)
		return
	}

	passkeys, err := h.svc.repo.GetByUserID(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, h.svc.repo.ToInfoList(passkeys))
}

// Delete removes a passkey by ID.
func (h *PasskeyHandler) Delete(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Error(c, apperrors.Unauthorized)
		return
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	if err := h.svc.repo.Delete(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// LoginBegin starts a discoverable-credential login (no username required).
func (h *PasskeyHandler) LoginBegin(c *gin.Context) {
	assertion, challenge, err := h.svc.BeginLogin(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"options": assertion, "challenge": challenge})
}

// LoginFinish validates the assertion and issues JWT tokens on success.
func (h *PasskeyHandler) LoginFinish(c *gin.Context) {
	var req struct {
		Challenge  string          `json:"challenge"`
		Assertion  json.RawMessage `json:"assertion"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	c.Request.Body = newRawBody(req.Assertion)

	user, err := h.svc.FinishLogin(c.Request.Context(), req.Challenge, c.Request)
	if err != nil {
		annotateFailedSignIn(c, "passkey", "passkey_failed")
		zap.L().Info("passkey sign-in refused", zap.Error(err))
		response.Error(c, ErrPasskeyLoginFailed)
		return
	}

	roleCodes := make([]string, len(user.Roles))
	for i, r := range user.Roles {
		roleCodes[i] = r.Code
	}

	if h.sessionMgr == nil {
		response.Error(c, errors.New("passkey sign-in: sessions are not available"))
		return
	}
	issued, err := issueTokens(c.Request.Context(), h.jwtMgr, h.sessionMgr,
		&JWTClaims{UserID: user.ID, Name: user.Name, Roles: roleCodes}, "")
	if err != nil {
		zap.L().Error("passkey login: could not issue tokens", zap.Error(err))
		response.Error(c, apperrors.Internal)
		return
	}
	accessToken, refreshToken := issued.AccessToken, issued.RefreshToken

	resp := &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    7200,
		User: UserInfo{
			UserID:     user.ID,
			EmployeeID: user.EmployeeID, // *int — matches UserInfo field
			Name:       user.Name,
			Avatar:     user.Avatar,
			Roles:      roleCodes,
		},
	}
	annotateSignedIn(c, "passkey", resp.User)
	response.OK(c, resp)
}

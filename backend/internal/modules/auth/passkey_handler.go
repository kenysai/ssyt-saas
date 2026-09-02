package auth

import (
	"encoding/json"
	"strconv"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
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
		response.Unauthorized(c, "not authenticated")
		return
	}

	creation, err := h.svc.BeginRegistration(c.Request.Context(), userID)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.OK(c, creation)
}

// RegisterFinish completes the WebAuthn registration ceremony.
func (h *PasskeyHandler) RegisterFinish(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Unauthorized(c, "not authenticated")
		return
	}

	// The body contains { "name": "...", "credential": <WebAuthn response> }.
	// We need to pull the name out while passing the raw credential to the library.
	var wrapper struct {
		Name       string          `json:"name"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := c.ShouldBindJSON(&wrapper); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	// Re-inject credential as the request body so the library can parse it.
	c.Request.Body = newRawBody(wrapper.Credential)

	if err := h.svc.FinishRegistration(c.Request.Context(), userID, c.Request, wrapper.Name); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.OK(c, gin.H{"message": "passkey registered"})
}

// List returns all passkeys for the authenticated user.
func (h *PasskeyHandler) List(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Unauthorized(c, "not authenticated")
		return
	}

	passkeys, err := h.svc.repo.GetByUserID(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, "failed to list passkeys")
		return
	}

	response.OK(c, h.svc.repo.ToInfoList(passkeys))
}

// Delete removes a passkey by ID.
func (h *PasskeyHandler) Delete(c *gin.Context) {
	userID := GetUserID(c)
	if userID == "" {
		response.Unauthorized(c, "not authenticated")
		return
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	if err := h.svc.repo.Delete(c.Request.Context(), id, userID); err != nil {
		response.InternalError(c, "failed to delete passkey")
		return
	}

	response.NoContent(c)
}

// LoginBegin starts a discoverable-credential login (no username required).
func (h *PasskeyHandler) LoginBegin(c *gin.Context) {
	assertion, challenge, err := h.svc.BeginLogin(c.Request.Context())
	if err != nil {
		response.InternalError(c, "failed to begin passkey login")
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
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	c.Request.Body = newRawBody(req.Assertion)

	user, err := h.svc.FinishLogin(c.Request.Context(), req.Challenge, c.Request)
	if err != nil {
		response.Unauthorized(c, "passkey login failed: "+err.Error())
		return
	}

	roleCodes := make([]string, len(user.Roles))
	for i, r := range user.Roles {
		roleCodes[i] = r.Code
	}

	claims := &JWTClaims{
		UserID:    user.ID,
		Name:      user.Name,
		Roles:     roleCodes,
		TokenType: "access",
	}

	accessToken, err := h.jwtMgr.GenerateAccessTokenFromClaims(claims)
	if err != nil {
		response.InternalError(c, "failed to generate token")
		return
	}
	accessTokenID := claims.TokenID

	refreshToken, err := h.jwtMgr.GenerateRefreshTokenFromClaims(claims)
	if err != nil {
		response.InternalError(c, "failed to generate refresh token")
		return
	}

	if h.sessionMgr != nil {
		sess := &Session{
			UserID:  user.ID,
			Name:    user.Name,
			Roles:   roleCodes,
			TokenID: accessTokenID,
		}
		_ = h.sessionMgr.CreateSession(c.Request.Context(), sess)
	}

	response.OK(c, &LoginResponse{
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
	})
}

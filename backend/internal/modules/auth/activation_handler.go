package auth

import (
	"encoding/json"
	"errors"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
)

// ActivationHandler serves the public activation-link endpoints: a person who has
// no password and no session yet proves they hold the link, registers a Passkey and
// is signed in.
type ActivationHandler struct {
	invitations *InvitationService
	passkeys    *PasskeyService
	authRepo    *Repository
	jwtMgr      *JWTManager
	sessions    *SessionManager
}

func NewActivationHandler(inv *InvitationService, pk *PasskeyService, repo *Repository, jwtMgr *JWTManager, sessions *SessionManager) *ActivationHandler {
	return &ActivationHandler{invitations: inv, passkeys: pk, authRepo: repo, jwtMgr: jwtMgr, sessions: sessions}
}

// invalidLink is the one answer for every unusable link, so the response never says
// whether a token exists, expired or was used.
func invalidLink(c *gin.Context) {
	response.Error(c, ErrInvitationInvalid)
}

// Preview tells the page whom the link is for, without using it up.
func (h *ActivationHandler) Preview(c *gin.Context) {
	inv, err := h.invitations.Lookup(c.Request.Context(), c.Param("token"))
	if err != nil {
		h.fail(c, err)
		return
	}
	user, err := h.authRepo.GetUserByID(c.Request.Context(), inv.UserID)
	if err != nil || user == nil {
		invalidLink(c)
		return
	}
	response.OK(c, gin.H{"name": user.Name, "username": user.Username, "expires_at": inv.ExpiresAt})
}

// Begin starts the Passkey registration for the link's account.
func (h *ActivationHandler) Begin(c *gin.Context) {
	inv, err := h.invitations.Lookup(c.Request.Context(), c.Param("token"))
	if err != nil {
		h.fail(c, err)
		return
	}
	creation, err := h.passkeys.BeginActivation(c.Request.Context(), inv.UserID)
	if err != nil {
		zap.L().Warn("activation: could not begin the passkey registration", zap.String("user_id", inv.UserID), zap.Error(err))
		response.Error(c, ErrPasskeyBeginFailed)
		return
	}
	response.OK(c, creation)
}

// Finish claims the link, saves the Passkey and signs the person in. Claiming comes
// first and is atomic, so two requests carrying the same link can never both register a
// Passkey: the loser is told the link is invalid. A failed attempt (cancelled prompt,
// refused device) releases the link so it can be retried.
func (h *ActivationHandler) Finish(c *gin.Context) {
	var wrapper struct {
		Name       string          `json:"name" binding:"max=100"` // user_passkeys.name is a VARCHAR(100)
		Credential json.RawMessage `json:"credential"`
	}
	if err := c.ShouldBindJSON(&wrapper); err != nil {
		response.BindError(c, err)
		return
	}

	inv, err := h.invitations.Redeem(c.Request.Context(), c.Param("token"))
	if err != nil {
		h.fail(c, err)
		return
	}

	c.Request.Body = newRawBody(wrapper.Credential)
	if err := h.passkeys.FinishActivation(c.Request.Context(), inv.UserID, c.Request, wrapper.Name); err != nil {
		annotateFailedSignIn(c, "activation", "passkey_failed")
		audit.Detail(c, "target_user_id", inv.UserID)
		if relErr := h.invitations.Release(c.Request.Context(), inv.ID); relErr != nil {
			zap.L().Error("activation: could not release the link after a failed attempt", zap.Error(relErr))
		}
		zap.L().Warn("activation: the passkey registration failed", zap.String("user_id", inv.UserID), zap.Error(err))
		response.Error(c, ErrPasskeyRegisterFailed)
		return
	}

	user, err := h.authRepo.GetUserByID(c.Request.Context(), inv.UserID)
	if err != nil || user == nil {
		invalidLink(c)
		return
	}
	roles, err := h.authRepo.GetUserRoles(c.Request.Context(), user.ID)
	if err != nil {
		zap.L().Error("activation: could not load roles", zap.String("user_id", user.ID), zap.Error(err))
		response.Error(c, apperrors.Internal)
		return
	}
	roleCodes := make([]string, len(roles))
	for i, r := range roles {
		roleCodes[i] = r.Code
	}
	issued, err := issueTokens(c.Request.Context(), h.jwtMgr, h.sessions,
		&JWTClaims{UserID: user.ID, Name: user.Name, Roles: roleCodes}, "")
	if err != nil {
		zap.L().Error("activation: could not issue tokens", zap.String("user_id", user.ID), zap.Error(err))
		response.Error(c, apperrors.Internal)
		return
	}
	if err := h.authRepo.UpdateLastLogin(c.Request.Context(), user.ID); err != nil {
		zap.L().Warn("activation: could not record the sign-in", zap.String("user_id", user.ID), zap.Error(err))
	}
	zap.L().Info("account activated with a passkey", zap.String("user_id", user.ID))

	resp := &LoginResponse{
		AccessToken:  issued.AccessToken,
		RefreshToken: issued.RefreshToken,
		ExpiresIn:    int64(accessTokenTTL.Seconds()),
		User: UserInfo{
			UserID:     user.ID,
			EmployeeID: user.EmployeeID,
			Name:       user.Name,
			Avatar:     user.Avatar,
			Roles:      roleCodes,
		},
	}
	annotateSignedIn(c, "activation", resp.User)
	response.OK(c, resp)
}

func (h *ActivationHandler) fail(c *gin.Context, err error) {
	if errors.Is(err, ErrInvitationInvalid) {
		annotateFailedSignIn(c, "activation", "invalid_link")
		invalidLink(c)
		return
	}
	annotateFailedSignIn(c, "activation", "error")
	zap.L().Error("activation failed", zap.Error(err))
	response.Error(c, apperrors.Internal)
}

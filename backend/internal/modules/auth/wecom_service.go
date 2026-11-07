package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

// ErrWeComNotBound is returned when a WeCom identity is valid but no local
// account is bound to it. The user must sign in another way and bind first.

// WeComAuthService handles WeCom authentication
type WeComAuthService struct {
	wecomClient *client.Client
	jwtMgr      *JWTManager
	sessionMgr  *SessionManager
	repo        *Repository
}

// NewWeComAuthService creates a new WeCom auth service. repo resolves the local
// account bound to a WeCom identity.
func NewWeComAuthService(wecomClient *client.Client, jwtMgr *JWTManager, sessionMgr *SessionManager, repo *Repository) *WeComAuthService {
	return &WeComAuthService{
		wecomClient: wecomClient,
		jwtMgr:      jwtMgr,
		sessionMgr:  sessionMgr,
		repo:        repo,
	}
}

// LoginRequest represents a WeCom login request
type LoginRequest struct {
	Code string `json:"code" binding:"required"` // Auth code from WeCom
	Type string `json:"type"`                    // "qr" or "oauth"
}

// LoginResponse represents a login response
type LoginResponse struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	ExpiresIn    int64    `json:"expires_in"`
	User         UserInfo `json:"user"`
}

// UserInfo represents user info in login response
type UserInfo struct {
	UserID     string   `json:"user_id"`
	EmployeeID *int     `json:"employee_id,omitempty"`
	Name       string   `json:"name"`
	Avatar     string   `json:"avatar,omitempty"`
	Roles      []string `json:"roles,omitempty"`
}

// The WeCom error codes of a login code that cannot be exchanged: invalid, already used, expired. They are the
// client's problem (scan again); any other failure of the exchange is WeCom's or the configuration's.
var rejectedCodeErrors = map[int]bool{40029: true, 40163: true, 42003: true}

// codeExchangeError classifies a failed exchange of a login code: a code WeCom rejects is ErrWeComCodeInvalid, any
// other failure (WeCom unreachable or busy, a token or configuration error) is ErrWeComUnavailable. Both wrap the
// cause for the server log; the client never sees it.
func codeExchangeError(err error, errCode int, errMsg string) error {
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		errCode, errMsg = apiErr.Code, apiErr.Msg
	}
	if rejectedCodeErrors[errCode] {
		return fmt.Errorf("%w: WeCom error %d: %s", ErrWeComCodeInvalid, errCode, errMsg)
	}
	if err == nil {
		err = fmt.Errorf("WeCom error %d: %s", errCode, errMsg)
	}
	return fmt.Errorf("%w: %w", ErrWeComUnavailable, err)
}

// LoginByQRCode handles WeCom QR code login
func (s *WeComAuthService) LoginByQRCode(ctx context.Context, code string) (*LoginResponse, error) {
	userInfo, err := s.wecomClient.GetUserByCode(ctx, code)
	if err != nil || userInfo.ErrCode != 0 {
		var errCode int
		var errMsg string
		if userInfo != nil {
			errCode, errMsg = userInfo.ErrCode, userInfo.ErrMsg
		}
		return nil, codeExchangeError(err, errCode, errMsg)
	}

	wecomUserID := userInfo.UserID
	if wecomUserID == "" {
		wecomUserID = userInfo.UserInfo.UserID
	}
	if wecomUserID == "" {
		return nil, ErrWeComUserNotInOrg
	}
	return s.loginAsBoundUser(ctx, wecomUserID)
}

// LoginByOAuth handles WeCom OAuth login (web)
func (s *WeComAuthService) LoginByOAuth(ctx context.Context, code string) (*LoginResponse, error) {
	userInfo, err := s.wecomClient.GetUserByOAuthCode(ctx, code)
	if err != nil || userInfo.ErrCode != 0 {
		var errCode int
		var errMsg string
		if userInfo != nil {
			errCode, errMsg = userInfo.ErrCode, userInfo.ErrMsg
		}
		return nil, codeExchangeError(err, errCode, errMsg)
	}
	// UserID may be empty if the user is not in the enterprise
	if userInfo.UserID == "" {
		return nil, ErrWeComUserNotInOrg
	}
	return s.loginAsBoundUser(ctx, userInfo.UserID)
}

// loginAsBoundUser signs in the local account bound to wecomUserID. The token
// carries the local account's id and roles, exactly like password and passkey
// login, so permissions resolve the same way. It returns ErrWeComNotBound when
// no active account is bound.
func (s *WeComAuthService) loginAsBoundUser(ctx context.Context, wecomUserID string) (*LoginResponse, error) {
	user, err := s.repo.GetUserByWeComUserID(ctx, wecomUserID)
	if err != nil {
		return nil, fmt.Errorf("look up bound account: %w", err)
	}
	if user == nil {
		return nil, ErrWeComNotBound
	}
	return s.issueSession(ctx, user, "", "")
}

// issueSession loads the account's roles and issues an access token and (when
// refreshToken is empty) a new refresh token, plus the Redis session.
func (s *WeComAuthService) issueSession(ctx context.Context, user *User, refreshToken, sessionID string) (*LoginResponse, error) {
	allowed, err := s.repo.AccountMaySignIn(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrInvalidToken
	}
	roles, err := s.repo.GetUserRoles(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("get user roles: %w", err)
	}
	roleCodes := make([]string, len(roles))
	for i, r := range roles {
		roleCodes[i] = r.Code
	}

	issued, err := issueTokens(ctx, s.jwtMgr, s.sessionMgr,
		&JWTClaims{UserID: user.ID, Name: user.Name, Roles: roleCodes, SessionID: sessionID}, refreshToken)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateLastLogin(ctx, user.ID); err != nil {
		return nil, fmt.Errorf("update last login: %w", err)
	}

	return &LoginResponse{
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
	}, nil
}

// Logout handles user logout
func (s *WeComAuthService) Logout(ctx context.Context, tokenID string) error {
	return s.sessionMgr.DeleteSession(ctx, tokenID)
}

// RefreshToken issues a new access token from a refresh token, re-reading the
// local account (status and roles) so changes take effect on refresh.
func (s *WeComAuthService) RefreshToken(ctx context.Context, refreshToken string) (*LoginResponse, error) {
	claims, err := s.jwtMgr.ValidateRefreshToken(refreshToken)
	if err != nil {
		return nil, ErrInvalidToken
	}

	// The login must still be alive: refreshing is how an idle session would otherwise
	// be revived for as long as the refresh token lasts, which would make the idle
	// timeout meaningless. Only a refresh token issued with a session id can be
	// checked; older ones have none and are refused, so those users sign in once more.
	if claims.SessionID == "" {
		return nil, ErrInvalidToken
	}
	alive, err := s.sessionMgr.Exists(ctx, claims.SessionID)
	if err != nil {
		return nil, fmt.Errorf("check session: %w", err)
	}
	if !alive {
		return nil, ErrSessionExpired
	}

	user, err := s.repo.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil || user.Status != "active" {
		return nil, ErrInvalidToken
	}
	return s.issueSession(ctx, user, refreshToken, claims.SessionID)
}

// GetWeComUserIDByCode exchanges an OAuth code for the user's enterprise WeChat userid.
// Returns empty string if the code doesn't belong to an enterprise member.
func (s *WeComAuthService) GetWeComUserIDByCode(ctx context.Context, code string) (string, error) {
	info, err := s.wecomClient.GetUserByOAuthCode(ctx, code)
	if err != nil {
		return "", fmt.Errorf("exchange OAuth code: %w", err)
	}
	if info.ErrCode != 0 {
		return "", fmt.Errorf("WeCom API error %d: %s", info.ErrCode, info.ErrMsg)
	}
	return info.UserID, nil
}

// WeComIDFromCode resolves the enterprise userid behind a login code for the activation page,
// which must bind an identity without a session. typ is "oauth" (inside the WeCom client) or
// anything else (QR scan); the two flows use different endpoints and field names. Failures are
// classified the way the sign-in endpoints classify them, so the page can tell a rejected code
// (scan again) from an outage (try later).
func (s *WeComAuthService) WeComIDFromCode(ctx context.Context, code, typ string) (string, error) {
	if typ == "oauth" {
		info, err := s.wecomClient.GetUserByOAuthCode(ctx, code)
		if err != nil || info.ErrCode != 0 {
			var errCode int
			var errMsg string
			if info != nil {
				errCode, errMsg = info.ErrCode, info.ErrMsg
			}
			return "", codeExchangeError(err, errCode, errMsg)
		}
		if info.UserID == "" {
			return "", ErrWeComUserNotInOrg
		}
		return info.UserID, nil
	}

	info, err := s.wecomClient.GetUserByCode(ctx, code)
	if err != nil || info.ErrCode != 0 {
		var errCode int
		var errMsg string
		if info != nil {
			errCode, errMsg = info.ErrCode, info.ErrMsg
		}
		return "", codeExchangeError(err, errCode, errMsg)
	}
	wecomID := info.UserID
	if wecomID == "" {
		wecomID = info.UserInfo.UserID
	}
	if wecomID == "" {
		return "", ErrWeComUserNotInOrg
	}
	return wecomID, nil
}

// GetQRURL builds the WeCom QR-scan login URL for the given redirect URI.
func (s *WeComAuthService) GetQRURL(redirectURI string) string {
	return fmt.Sprintf(
		"https://open.work.weixin.qq.com/wwopen/sso/qrConnect?appid=%s&agentid=%d&redirect_uri=%s&state=login",
		s.wecomClient.CorpID(),
		s.wecomClient.AgentID(),
		redirectURI,
	)
}

// GetOAuthURL builds the WeCom Web OAuth URL (for in-browser bind flow).
func (s *WeComAuthService) GetOAuthURL(redirectURI, state string) string {
	return fmt.Sprintf(
		"https://open.weixin.qq.com/connect/oauth2/authorize?appid=%s&redirect_uri=%s&response_type=code&scope=snsapi_base&state=%s#wechat_redirect",
		s.wecomClient.CorpID(),
		redirectURI,
		state,
	)
}

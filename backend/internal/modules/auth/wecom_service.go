package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

// WeComAuthService handles WeCom authentication
type WeComAuthService struct {
	wecomClient *client.Client
	jwtMgr      *JWTManager
	sessionMgr  *SessionManager
}

// NewWeComAuthService creates a new WeCom auth service
func NewWeComAuthService(wecomClient *client.Client, jwtMgr *JWTManager, sessionMgr *SessionManager) *WeComAuthService {
	return &WeComAuthService{
		wecomClient: wecomClient,
		jwtMgr:      jwtMgr,
		sessionMgr:  sessionMgr,
	}
}

// LoginRequest represents a WeCom login request
type LoginRequest struct {
	Code string `json:"code" binding:"required"` // Auth code from WeCom
	Type string `json:"type"`                     // "qr" or "oauth"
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

// LoginByQRCode handles WeCom QR code login
func (s *WeComAuthService) LoginByQRCode(ctx context.Context, code string) (*LoginResponse, error) {
	// Get user info from WeCom using the auth code
	userInfo, err := s.wecomClient.GetUserByCode(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to get user info from WeCom: %w", err)
	}

	if userInfo.ErrCode != 0 {
		return nil, fmt.Errorf("WeCom API error: %d - %s", userInfo.ErrCode, userInfo.ErrMsg)
	}

	// Get detailed user info
	var userID string
	if userInfo.UserID != "" {
		userID = userInfo.UserID
	} else if userInfo.UserInfo.UserID != "" {
		userID = userInfo.UserInfo.UserID
	} else {
		return nil, errors.New("no user ID returned from WeCom")
	}

	// Get full user details from WeCom
	user, err := s.wecomClient.GetUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user details: %w", err)
	}

	// Determine default role based on position/department
	roles := s.determineRoles(user)

	// Generate tokens
	accessToken, tokenID, err := s.jwtMgr.GenerateAccessToken(userID, 0, user.Name, roles)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	refreshToken, _, err := s.jwtMgr.GenerateRefreshToken(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	// Create session
	session := &Session{
		UserID: userID,
		Name:   user.Name,
		TokenID: tokenID,
	}
	if err := s.sessionMgr.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	return &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(accessTokenTTL.Seconds()),
		User: UserInfo{
			UserID: userID,
			Name:   user.Name,
			Avatar: user.Avatar,
		},
	}, nil
}

// LoginByOAuth handles WeCom OAuth login (web)
func (s *WeComAuthService) LoginByOAuth(ctx context.Context, code string) (*LoginResponse, error) {
	// Get user info from OAuth code
	userInfo, err := s.wecomClient.GetUserByOAuthCode(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to get user info from WeCom OAuth: %w", err)
	}

	if userInfo.ErrCode != 0 {
		return nil, fmt.Errorf("WeCom API error: %d - %s", userInfo.ErrCode, userInfo.ErrMsg)
	}

	// UserID may be empty if user is not in the enterprise
	if userInfo.UserID == "" {
		return nil, errors.New("user is not a member of this enterprise")
	}

	// Get full user details
	user, err := s.wecomClient.GetUser(ctx, userInfo.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user details: %w", err)
	}

	roles := s.determineRoles(user)

	// Generate tokens
	accessToken, tokenID, err := s.jwtMgr.GenerateAccessToken(userInfo.UserID, 0, user.Name, roles)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	refreshToken, _, err := s.jwtMgr.GenerateRefreshToken(userInfo.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	// Create session
	session := &Session{
		UserID: userInfo.UserID,
		Name:   user.Name,
		TokenID: tokenID,
	}
	if err := s.sessionMgr.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	return &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(accessTokenTTL.Seconds()),
		User: UserInfo{
			UserID: userInfo.UserID,
			Name:   user.Name,
			Avatar: user.Avatar,
		},
	}, nil
}

// determineRoles determines user roles based on WeCom user info
func (s *WeComAuthService) determineRoles(user *client.UserResponse) []string {
	roles := []string{"employee"} // Default role

	// Check if user is leader in any department
	if len(user.IsLeaderIn) > 0 {
		roles = append(roles, "manager")
	}

	// Check position for HR
	if user.Position == "HR" || user.Position == "人事" {
		roles = append(roles, "hr")
	}

	return roles
}

// Logout handles user logout
func (s *WeComAuthService) Logout(ctx context.Context, tokenID string) error {
	return s.sessionMgr.DeleteSession(ctx, tokenID)
}

// RefreshToken refreshes access token using refresh token
func (s *WeComAuthService) RefreshToken(ctx context.Context, refreshToken string) (*LoginResponse, error) {
	claims, err := s.jwtMgr.ValidateRefreshToken(refreshToken)
	if err != nil {
		return nil, ErrInvalidToken
	}

	// Get user info from WeCom to refresh data
	user, err := s.wecomClient.GetUser(ctx, claims.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user details: %w", err)
	}

	roles := s.determineRoles(user)

	// Generate new access token
	accessToken, tokenID, err := s.jwtMgr.GenerateAccessToken(claims.UserID, 0, user.Name, roles)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	// Create new session
	session := &Session{
		UserID: claims.UserID,
		Name:   user.Name,
		TokenID: tokenID,
	}
	if err := s.sessionMgr.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	return &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken, // Keep the same refresh token
		ExpiresIn:    int64(accessTokenTTL.Seconds()),
		User: UserInfo{
			UserID: claims.UserID,
			Name:   user.Name,
			Avatar: user.Avatar,
		},
	}, nil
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
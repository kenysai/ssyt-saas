package auth

import (
	"context"
	"fmt"
)

// issuedSession is the result of starting or continuing a login.
type issuedSession struct {
	AccessToken  string
	RefreshToken string
}

// issueTokens creates the access token, the refresh token and the idle session for
// one login. Every sign-in path (password, Passkey, WeCom) goes through here so they
// all behave the same: both tokens carry the same SessionID and the session lives in
// Redis under it with the configured idle timeout.
//
// When refreshToken is non-empty (a refresh), it is kept and the existing SessionID is
// reused, so the login keeps one session across its access tokens.
func issueTokens(ctx context.Context, jwtMgr *JWTManager, sessions *SessionManager, claims *JWTClaims, refreshToken string) (*issuedSession, error) {
	if claims.SessionID == "" {
		sid, err := generateTokenID()
		if err != nil {
			return nil, err
		}
		claims.SessionID = sid
	}

	claims.TokenType = "access"
	accessToken, err := jwtMgr.GenerateAccessTokenFromClaims(claims)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	if refreshToken == "" {
		refreshToken, err = jwtMgr.GenerateRefreshTokenFromClaims(claims)
		if err != nil {
			return nil, fmt.Errorf("failed to generate refresh token: %w", err)
		}
	}

	if sessions != nil {
		if err := sessions.CreateSession(ctx, &Session{
			UserID:     claims.UserID,
			EmployeeID: claims.EmployeeID,
			Name:       claims.Name,
			Roles:      claims.Roles,
			TokenID:    claims.SessionID,
		}); err != nil {
			return nil, fmt.Errorf("failed to create session: %w", err)
		}
	}
	return &issuedSession{AccessToken: accessToken, RefreshToken: refreshToken}, nil
}

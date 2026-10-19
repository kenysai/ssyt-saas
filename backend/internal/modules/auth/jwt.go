package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"

	"github.com/golang-jwt/jwt/v5"
)

const (
	issuer          = "dgt-saas"
	accessTokenTTL  = 2 * time.Hour
	refreshTokenTTL = 7 * 24 * time.Hour
)

// JWTClaims represents JWT claims
type JWTClaims struct {
	UserID     string `json:"user_id"`
	EmployeeID int    `json:"employee_id,omitempty"`
	Name       string `json:"name"`
	Roles      []string `json:"roles,omitempty"`
	TokenType  string `json:"token_type"` // "access" or "refresh"
	TokenID    string `json:"token_id"`
	// SessionID names the login. Access tokens come and go on refresh, but both token
	// kinds of one login carry the same SessionID, so a refresh can find the session
	// it belongs to and be refused once that session has idled out. Tokens issued
	// before this existed have none and fall back to their TokenID.
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// JWTManager manages JWT tokens
type JWTManager struct {
	secretKey []byte
}

// NewJWTManager creates a new JWT manager
func NewJWTManager(secretKey string) *JWTManager {
	return &JWTManager{
		secretKey: []byte(secretKey),
	}
}

// GenerateAccessToken generates an access token
func (jm *JWTManager) GenerateAccessToken(userID string, employeeID int, name string, roles []string) (string, string, error) {
	tokenID, err := generateTokenID()
	if err != nil {
		return "", "", err
	}

	now := time.Now()
	claims := JWTClaims{
		UserID:     userID,
		EmployeeID: employeeID,
		Name:       name,
		Roles:      roles,
		TokenType:  "access",
		TokenID:    tokenID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(accessTokenTTL)),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jm.secretKey)
	if err != nil {
		return "", "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, tokenID, nil
}

// GenerateAccessTokenFromClaims generates an access token from claims
func (jm *JWTManager) GenerateAccessTokenFromClaims(claims *JWTClaims) (string, error) {
	tokenID, err := generateTokenID()
	if err != nil {
		return "", err
	}

	now := time.Now()
	claims.TokenID = tokenID
	claims.Issuer = issuer
	claims.Subject = claims.UserID
	claims.IssuedAt = jwt.NewNumericDate(now)
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(accessTokenTTL))
	claims.NotBefore = jwt.NewNumericDate(now)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jm.secretKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, nil
}

// GenerateRefreshToken generates a refresh token
func (jm *JWTManager) GenerateRefreshToken(userID string) (string, string, error) {
	tokenID, err := generateTokenID()
	if err != nil {
		return "", "", err
	}

	now := time.Now()
	claims := JWTClaims{
		UserID:    userID,
		TokenType: "refresh",
		TokenID:   tokenID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(refreshTokenTTL)),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jm.secretKey)
	if err != nil {
		return "", "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, tokenID, nil
}

// GenerateRefreshTokenFromClaims generates a refresh token from claims
func (jm *JWTManager) GenerateRefreshTokenFromClaims(claims *JWTClaims) (string, error) {
	tokenID, err := generateTokenID()
	if err != nil {
		return "", err
	}

	now := time.Now()
	claims.TokenID = tokenID
	claims.TokenType = "refresh"
	claims.Issuer = issuer
	claims.Subject = claims.UserID
	claims.IssuedAt = jwt.NewNumericDate(now)
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(refreshTokenTTL))
	claims.NotBefore = jwt.NewNumericDate(now)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jm.secretKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, nil
}

// ParseToken parses and validates a JWT token
func (jm *JWTManager) ParseToken(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return jm.secretKey, nil
	})

	if errors.Is(err, jwt.ErrTokenExpired) {
		return nil, ErrTokenExpired
	}
	if err != nil {
		return nil, ErrInvalidToken
	}

	if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, ErrInvalidToken
}

// ValidateAccessToken validates an access token
func (jm *JWTManager) ValidateAccessToken(tokenString string) (*JWTClaims, error) {
	claims, err := jm.ParseToken(tokenString)
	if err != nil {
		return nil, err
	}

	if claims.TokenType != "access" {
		return nil, ErrInvalidTokenType
	}

	return claims, nil
}

// ValidateRefreshToken validates a refresh token
func (jm *JWTManager) ValidateRefreshToken(tokenString string) (*JWTClaims, error) {
	claims, err := jm.ParseToken(tokenString)
	if err != nil {
		return nil, err
	}

	if claims.TokenType != "refresh" {
		return nil, ErrInvalidTokenType
	}

	return claims, nil
}

func generateTokenID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// JWT errors
var (
	ErrInvalidToken     = apperrors.Def(http.StatusUnauthorized, "INVALID_TOKEN", "登录凭证无效，请重新登录")
	ErrTokenExpired     = apperrors.Def(http.StatusUnauthorized, "TOKEN_EXPIRED", "登录已过期，请重新登录")
	ErrInvalidTokenType = NewAuthError("INVALID_TOKEN_TYPE", "Invalid token type")
)
// SessionKey is the id the session is stored under: the login's SessionID, or the
// token id for tokens that predate it.
func (c *JWTClaims) SessionKey() string {
	if c.SessionID != "" {
		return c.SessionID
	}
	return c.TokenID
}

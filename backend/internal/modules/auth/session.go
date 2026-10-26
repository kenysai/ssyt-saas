package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"

	"github.com/redis/go-redis/v9"
)

const (
	sessionKeyPrefix = "auth:session:"
	// defaultSessionIdleTimeout applies when none is configured.
	defaultSessionIdleTimeout = 720 * time.Minute
)

// Session represents a user session
type Session struct {
	UserID      string    `json:"user_id"`
	EmployeeID  int       `json:"employee_id,omitempty"`
	Name        string    `json:"name"`
	Email       string    `json:"email,omitempty"`
	Roles       []string  `json:"roles,omitempty"`
	TokenID     string    `json:"token_id"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// SessionManager manages user sessions in Redis
type SessionManager struct {
	redis *redis.Client
	// idle is how long a session survives without an authenticated request.
	idle time.Duration
}

// NewSessionManager creates a new session manager. idle is the idle timeout (<= 0
// means the default); every authenticated request renews it.
func NewSessionManager(redis *redis.Client, idle time.Duration) *SessionManager {
	if idle <= 0 {
		idle = defaultSessionIdleTimeout
	}
	return &SessionManager{redis: redis, idle: idle}
}

// IdleTimeout reports the configured idle timeout.
func (sm *SessionManager) IdleTimeout() time.Duration { return sm.idle }

// CreateSession creates and stores a new session
func (sm *SessionManager) CreateSession(ctx context.Context, session *Session) error {
	if session.TokenID == "" {
		return ErrInvalidTokenID
	}

	key := sessionKeyPrefix + session.TokenID
	session.CreatedAt = time.Now()
	session.ExpiresAt = session.CreatedAt.Add(sm.idle)

	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	// Store session in Redis
	return sm.redis.Set(ctx, key, data, sm.idle).Err()
}

// GetSession retrieves a session by token ID
func (sm *SessionManager) GetSession(ctx context.Context, tokenID string) (*Session, error) {
	if tokenID == "" {
		return nil, ErrInvalidTokenID
	}

	key := sessionKeyPrefix + tokenID
	result, err := sm.redis.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}

	var session Session
	if err := json.Unmarshal(result, &session); err != nil {
		return nil, err
	}

	return &session, nil
}

// DeleteSession removes a session
func (sm *SessionManager) DeleteSession(ctx context.Context, tokenID string) error {
	key := sessionKeyPrefix + tokenID
	return sm.redis.Del(ctx, key).Err()
}

// Touch renews the session's idle timeout. It reports false when the session is
// already gone, so a caller never mistakes an expired session for a renewed one.
func (sm *SessionManager) Touch(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return false, ErrInvalidTokenID
	}
	return sm.redis.Expire(ctx, sessionKeyPrefix+key, sm.idle).Result()
}

// Exists reports whether a session is still alive without renewing it.
func (sm *SessionManager) Exists(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return false, ErrInvalidTokenID
	}
	n, err := sm.redis.Exists(ctx, sessionKeyPrefix+key).Result()
	return n > 0, err
}

// Session errors
var (
	ErrInvalidTokenID   = NewAuthError("INVALID_TOKEN_ID", "Token ID is required")
	ErrSessionNotFound  = NewAuthError("SESSION_NOT_FOUND", "Session not found")
	ErrSessionExpired   = apperrors.Def(http.StatusUnauthorized, "SESSION_EXPIRED", "会话已失效，请重新登录")
)

// AuthError represents an auth error
type AuthError struct {
	Code    string
	Message string
}

func NewAuthError(code, message string) *AuthError {
	return &AuthError{Code: code, Message: message}
}

func (e *AuthError) Error() string {
	return e.Message
}
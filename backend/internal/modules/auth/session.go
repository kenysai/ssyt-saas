package auth

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	sessionKeyPrefix = "auth:session:"
	sessionTTL       = 24 * time.Hour // 24 hours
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
}

// NewSessionManager creates a new session manager
func NewSessionManager(redis *redis.Client) *SessionManager {
	return &SessionManager{redis: redis}
}

// CreateSession creates and stores a new session
func (sm *SessionManager) CreateSession(ctx context.Context, session *Session) error {
	if session.TokenID == "" {
		return ErrInvalidTokenID
	}

	key := sessionKeyPrefix + session.TokenID
	session.CreatedAt = time.Now()
	session.ExpiresAt = session.CreatedAt.Add(sessionTTL)

	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	// Store session in Redis
	return sm.redis.Set(ctx, key, data, sessionTTL).Err()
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

// RefreshSession extends session TTL
func (sm *SessionManager) RefreshSession(ctx context.Context, tokenID string) error {
	key := sessionKeyPrefix + tokenID
	return sm.redis.Expire(ctx, key, sessionTTL).Err()
}

// Session errors
var (
	ErrInvalidTokenID   = NewAuthError("INVALID_TOKEN_ID", "Token ID is required")
	ErrSessionNotFound  = NewAuthError("SESSION_NOT_FOUND", "Session not found")
	ErrSessionExpired   = NewAuthError("SESSION_EXPIRED", "Session has expired")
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
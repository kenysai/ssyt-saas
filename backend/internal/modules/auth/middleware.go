package auth

import (
	"context"
	"errors"
	"strings"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AuthMiddleware validates JWT token and loads session
type AuthMiddleware struct {
	jwtMgr     *JWTManager
	sessionMgr *SessionManager
	isDevMode  bool
	mockUsers  MockUsers
	identity   identityRepository
}

type identityRepository interface {
	GetUserByID(context.Context, string) (*User, error)
	GetUserRoles(context.Context, string) ([]Role, error)
}

func (am *AuthMiddleware) SetIdentityRepository(repo identityRepository) { am.identity = repo }

// NewAuthMiddleware creates a new auth middleware
func NewAuthMiddleware(jwtMgr *JWTManager, sessionMgr *SessionManager) *AuthMiddleware {
	return &AuthMiddleware{
		jwtMgr:     jwtMgr,
		sessionMgr: sessionMgr,
		isDevMode:  false,
	}
}

// SetDevMode enables development mode (accepts mock tokens)
func (am *AuthMiddleware) SetDevMode(enabled bool) {
	am.isDevMode = enabled
}

// SetMockUsers lets mock tokens act as a given role (see MockTokenPrefix).
func (am *AuthMiddleware) SetMockUsers(m MockUsers) {
	am.mockUsers = m
}

// RequireAuth requires authentication
func (am *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := extractToken(c)
		if tokenString == "" {
			response.Error(c, apperrors.Unauthorized)
			c.Abort()
			return
		}

		// Development mode: accept mock-dev-token
		if am.isDevMode && strings.HasPrefix(tokenString, MockTokenPrefix) {
			userID, name, roles := "dev_user", "Developer", []string{"admin"}
			if role := mockRoleOf(tokenString); role != "" {
				if am.mockUsers == nil {
					response.Error(c, ErrMockRoleInvalid)
					c.Abort()
					return
				}
				uid, n, err := am.mockUsers.EnsureMockUser(c.Request.Context(), role)
				if err != nil {
					response.Error(c, ErrMockRoleInvalid)
					c.Abort()
					return
				}
				userID, name, roles = uid, n, []string{role}
			}
			c.Set("claims", &JWTClaims{
				UserID:     userID,
				EmployeeID: 0,
				Name:       name,
				Roles:      roles,
				TokenType:  "access",
				TokenID:    "dev-token",
			})
			c.Set("user_id", userID)
			c.Set("employee_id", 0)
			c.Set("roles", roles)
			c.Next()
			return
		}

		claims, err := am.jwtMgr.ValidateAccessToken(tokenString)
		if err != nil {
			if errors.Is(err, ErrTokenExpired) {
				response.Error(c, ErrTokenExpired)
			} else {
				response.Error(c, ErrInvalidToken)
			}
			c.Abort()
			return
		}

		// Credentials prove the login, not the user's current authority.
		if am.identity != nil {
			user, err := am.identity.GetUserByID(c.Request.Context(), claims.UserID)
			if err != nil {
				response.Error(c, err)
				c.Abort()
				return
			}
			if user == nil || user.Status != "active" {
				response.Error(c, ErrInvalidToken)
				c.Abort()
				return
			}
			if gate, ok := am.identity.(interface {
				AccountMaySignIn(context.Context, string) (bool, error)
			}); ok {
				allowed, err := gate.AccountMaySignIn(c.Request.Context(), claims.UserID)
				if err != nil {
					response.Error(c, err)
					c.Abort()
					return
				}
				if !allowed {
					response.Error(c, ErrInvalidToken)
					c.Abort()
					return
				}
			}
			roles, err := am.identity.GetUserRoles(c.Request.Context(), claims.UserID)
			if err != nil {
				response.Error(c, err)
				c.Abort()
				return
			}
			claims.Roles = nil
			for _, role := range roles {
				claims.Roles = append(claims.Roles, role.Code)
			}
			claims.Name = user.Name
			claims.EmployeeID = 0
			if user.EmployeeID != nil {
				claims.EmployeeID = *user.EmployeeID
			}
		}

		// The session must still be alive, and an authenticated request is activity:
		// it renews the idle timeout, so only a user who stops for the whole timeout
		// has to sign in again.
		if am.sessionMgr != nil {
			session, err := am.sessionMgr.GetSession(c.Request.Context(), claims.SessionKey())
			if err != nil {
				if errors.Is(err, ErrSessionNotFound) {
					response.Error(c, ErrSessionExpired)
				} else {
					response.Error(c, err) // the session store failed: not the user's sign-in
				}
				c.Abort()
				return
			}
			if _, err := am.sessionMgr.Touch(c.Request.Context(), claims.SessionKey()); err != nil {
				zap.L().Warn("could not renew the session", zap.Error(err))
			}

			// Store session in context
			c.Set("session", session)
		}

		// Store claims in context
		c.Set("claims", claims)
		c.Set("user_id", claims.UserID)
		c.Set("employee_id", claims.EmployeeID)
		c.Set("roles", claims.Roles)

		c.Next()
	}
}

// OptionalAuth allows access without auth, but populates context if token present
func (am *AuthMiddleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := extractToken(c)
		if tokenString == "" {
			c.Next()
			return
		}

		claims, err := am.jwtMgr.ValidateAccessToken(tokenString)
		if err != nil {
			c.Next()
			return
		}

		c.Set("claims", claims)
		c.Set("user_id", claims.UserID)
		c.Set("employee_id", claims.EmployeeID)
		c.Set("roles", claims.Roles)

		c.Next()
	}
}

// extractToken extracts token from Authorization header or cookie
func extractToken(c *gin.Context) string {
	// From Authorization header
	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		if strings.HasPrefix(authHeader, "Bearer ") {
			return strings.TrimPrefix(authHeader, "Bearer ")
		}
		return authHeader
	}

	// From cookie. Query-string tokens are intentionally not accepted: they
	// leak into access logs, browser history and Referer headers.
	token, _ := c.Cookie("access_token")
	if token != "" {
		return token
	}

	return ""
}

// GetClaims retrieves claims from context
func GetClaims(c *gin.Context) *JWTClaims {
	if claims, exists := c.Get("claims"); exists {
		if jwtClaims, ok := claims.(*JWTClaims); ok {
			return jwtClaims
		}
	}
	return nil
}

// GetSession retrieves session from context
func GetSession(c *gin.Context) *Session {
	if session, exists := c.Get("session"); exists {
		if s, ok := session.(*Session); ok {
			return s
		}
	}
	return nil
}

// GetUserID retrieves user ID from context
func GetUserID(c *gin.Context) string {
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(string); ok {
			return id
		}
	}
	return ""
}

// GetEmployeeID retrieves employee ID from context
func GetEmployeeID(c *gin.Context) int {
	if employeeID, exists := c.Get("employee_id"); exists {
		if id, ok := employeeID.(int); ok {
			return id
		}
	}
	return 0
}

// GetRoles retrieves roles from context
func GetRoles(c *gin.Context) []string {
	if roles, exists := c.Get("roles"); exists {
		if r, ok := roles.([]string); ok {
			return r
		}
	}
	return nil
}

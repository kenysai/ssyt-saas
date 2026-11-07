package auth

import (
	"context"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

type identityStub struct {
	user  *User
	roles []Role
}

func (s identityStub) GetUserByID(context.Context, string) (*User, error)   { return s.user, nil }
func (s identityStub) GetUserRoles(context.Context, string) ([]Role, error) { return s.roles, nil }
func TestExistingTokenUsesLiveIdentity(t *testing.T) {
	for _, tc := range []struct {
		name  string
		user  *User
		roles []Role
		want  int
	}{
		{"disabled", &User{ID: "u", Status: "inactive"}, nil, 401},
		{"deleted", nil, nil, 401},
		{"demoted", &User{ID: "u", Status: "active"}, []Role{{Code: "employee"}}, 403},
		{"active administrator", &User{ID: "u", Status: "active"}, []Role{{Code: "admin"}}, 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jwt := NewJWTManager("test-live-identity-secret")
			token, _, err := jwt.GenerateAccessToken("u", 0, "user", []string{"admin"})
			if err != nil {
				t.Fatal(err)
			}
			m := NewAuthMiddleware(jwt, nil)
			m.SetIdentityRepository(identityStub{tc.user, tc.roles})
			r := gin.New()
			r.GET("/", m.RequireAuth(), NewRBACMiddleware(nil).RequireRole("admin"), func(c *gin.Context) { c.Status(204) })
			req := httptest.NewRequest("GET", "/", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

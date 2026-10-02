package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeRBACRepo struct {
	scope    string
	scopeErr error
	depts    []int
	deptErr  error
}

func (f *fakeRBACRepo) GetUserDataScope(context.Context, string) (string, error) {
	return f.scope, f.scopeErr
}
func (f *fakeRBACRepo) GetUserDepartmentIDs(context.Context, string) ([]int, error) {
	return f.depts, f.deptErr
}
func (f *fakeRBACRepo) GetUserPermissions(context.Context, string) ([]string, error) {
	return nil, nil
}

// runDataScope runs InjectDataScope for an authenticated user and returns the
// response status plus the context values seen by the next handler (if reached).
func runDataScope(t *testing.T, repo rbacRepo) (int, bool, string, []int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rm := &RBACMiddleware{repo: repo}

	var reached bool
	var scope string
	var ids []int
	r := gin.New()
	r.GET("/", func(c *gin.Context) { c.Set("user_id", "u1") }, rm.InjectDataScope(), func(c *gin.Context) {
		reached = true
		scope = GetDataScope(c)
		ids = GetScopeDeptIDs(c)
		c.Status(http.StatusOK)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	return w.Code, reached, scope, ids
}

func TestInjectDataScopeScopeErrorFailsClosed(t *testing.T) {
	code, reached, _, _ := runDataScope(t, &fakeRBACRepo{scopeErr: errors.New("db down")})
	if code != http.StatusInternalServerError || reached {
		t.Fatalf("expected 500 and abort, got %d reached=%v", code, reached)
	}
}

func TestInjectDataScopeDeptErrorFailsClosed(t *testing.T) {
	code, reached, _, _ := runDataScope(t, &fakeRBACRepo{scope: "department", deptErr: errors.New("db down")})
	if code != http.StatusInternalServerError || reached {
		t.Fatalf("expected 500 and abort, got %d reached=%v", code, reached)
	}
}

func TestInjectDataScopeDepartmentWithNoDepts(t *testing.T) {
	code, reached, scope, ids := runDataScope(t, &fakeRBACRepo{scope: "department"})
	if code != http.StatusOK || !reached {
		t.Fatalf("expected request to proceed, got %d", code)
	}
	if scope != "department" || ids == nil || len(ids) != 0 {
		t.Fatalf("expected department scope with empty non-nil ids, got %q %#v", scope, ids)
	}
}

func TestInjectDataScopeAll(t *testing.T) {
	_, reached, scope, _ := runDataScope(t, &fakeRBACRepo{scope: "all"})
	if !reached || scope != "all" {
		t.Fatalf("expected all scope, got %q", scope)
	}
}

func TestInjectDataScopeAdminBypassesDepartmentScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rm := &RBACMiddleware{repo: &fakeRBACRepo{scope: "department"}}
	var scope string
	r := gin.New()
	r.GET("/", func(c *gin.Context) {
		c.Set("user_id", "admin1")
		c.Set("roles", []string{"admin"})
	}, rm.InjectDataScope(), func(c *gin.Context) {
		scope = GetDataScope(c)
		c.Status(http.StatusOK)
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if scope != "all" {
		t.Fatalf("expected admin to get all scope, got %q", scope)
	}
}

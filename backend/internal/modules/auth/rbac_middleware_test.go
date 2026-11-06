package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

type fakeRBACRepo struct {
	scope    string
	scopeErr error
	depts    []int
	deptErr  error

	recruitScope    string
	recruitScopeErr error

	projectScope    string
	projectScopeErr error
	bus             []int
	buErr           error
}

func (f *fakeRBACRepo) GetUserRecruitScope(context.Context, string) (string, error) {
	return f.recruitScope, f.recruitScopeErr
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
func (f *fakeRBACRepo) GetUserProjectScope(context.Context, string) (string, error) {
	return f.projectScope, f.projectScopeErr
}
func (f *fakeRBACRepo) GetEmployeeBusinessUnitIDs(context.Context, int) ([]int, error) {
	return f.bus, f.buErr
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

func TestInjectDataScopeProjectScopeErrorFailsClosed(t *testing.T) {
	code, reached, _, _ := runDataScope(t, &fakeRBACRepo{scope: "department", projectScopeErr: errors.New("db down")})
	if code != http.StatusInternalServerError || reached {
		t.Fatalf("expected 500 and abort, got %d reached=%v", code, reached)
	}
}

func TestInjectDataScopeBUErrorFailsClosed(t *testing.T) {
	code, reached, _, _ := runDataScope(t, &fakeRBACRepo{scope: "own", projectScope: "bu", buErr: errors.New("db down")})
	if code != http.StatusInternalServerError || reached {
		t.Fatalf("expected 500 and abort, got %d reached=%v", code, reached)
	}
}

func TestInjectDataScopeLoadsBUsOnlyForTheBUProjectScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	send := func(repo *fakeRBACRepo) (string, []int) {
		rm := &RBACMiddleware{repo: repo}
		var projectScope string
		var bus []int
		r := gin.New()
		r.GET("/", func(c *gin.Context) { c.Set("user_id", "u1") }, rm.InjectDataScope(), func(c *gin.Context) {
			projectScope, bus = GetProjectDataScope(c), GetScopeBUIDS(c)
			c.Status(http.StatusOK)
		})
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		return projectScope, bus
	}
	if scope, bus := send(&fakeRBACRepo{scope: "department", projectScope: "bu", bus: []int{2, 3}}); scope != "bu" || len(bus) != 2 {
		t.Errorf("bu project scope: %q %v", scope, bus)
	}
	if scope, bus := send(&fakeRBACRepo{scope: "department", projectScope: "own", bus: []int{2, 3}}); scope != "own" || len(bus) != 0 {
		t.Errorf("own project scope must not carry BUs: %q %v", scope, bus)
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

// runRecruitScope runs InjectRecruitScope for a user (roles as given) and returns the status and the owner
// scope the next handler would see.
func runRecruitScope(t *testing.T, repo rbacRepo, roles ...string) (int, bool, datascope.Owner, bool) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rm := &RBACMiddleware{repo: repo}
	var reached, has bool
	var owner datascope.Owner
	r := gin.New()
	r.GET("/", func(c *gin.Context) { c.Set("user_id", "u1"); c.Set("roles", roles) }, rm.InjectRecruitScope(), func(c *gin.Context) {
		reached = true
		owner, has = datascope.OwnerFrom(c.Request.Context())
		c.Status(http.StatusOK)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	return w.Code, reached, owner, has
}

func TestInjectRecruitScopeAdminSeesAll(t *testing.T) {
	// a repo that would answer "own" must not be asked for an administrator
	code, reached, o, has := runRecruitScope(t, &fakeRBACRepo{recruitScope: "own"}, "admin")
	if code != http.StatusOK || !reached || !has || o.Mode != datascope.OwnerAll {
		t.Fatalf("admin: %d %v %+v", code, reached, o)
	}
}

func TestInjectRecruitScopeModes(t *testing.T) {
	cases := []struct {
		scope string
		want  datascope.OwnerMode
	}{{"all", datascope.OwnerAll}, {"department", datascope.OwnerDepartment}, {"own", datascope.OwnerSelf}, {"", datascope.OwnerSelf}, {"nonsense", datascope.OwnerSelf}}
	for _, tc := range cases {
		_, reached, o, has := runRecruitScope(t, &fakeRBACRepo{recruitScope: tc.scope, depts: []int{4, 5}})
		if !reached || !has || o.Mode != tc.want || o.UserID != "u1" {
			t.Errorf("scope %q: got %+v want mode %s", tc.scope, o, tc.want)
		}
		if tc.want == datascope.OwnerDepartment && len(o.DeptIDs) != 2 {
			t.Errorf("department scope lost its departments: %+v", o)
		}
	}
}

func TestInjectRecruitScopeFailsClosed(t *testing.T) {
	code, reached, _, _ := runRecruitScope(t, &fakeRBACRepo{recruitScopeErr: errors.New("db down")})
	if code != http.StatusInternalServerError || reached {
		t.Fatalf("scope error: %d reached=%v", code, reached)
	}
	code, reached, _, _ = runRecruitScope(t, &fakeRBACRepo{recruitScope: "department", deptErr: errors.New("db down")})
	if code != http.StatusInternalServerError || reached {
		t.Fatalf("department error: %d reached=%v", code, reached)
	}
}

func TestValidateProjectDataScope(t *testing.T) {
	for _, ok := range []string{"", "bu", "own"} {
		if err := validateProjectDataScope(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"all", "department", "BU", "self"} {
		if err := validateProjectDataScope(bad); err != ErrInvalidProjectDataScope {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}

func TestValidateRecruitDataScope(t *testing.T) {
	for _, ok := range []string{"", "all", "department", "own"} {
		if err := validateRecruitDataScope(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"self", "ALL", "dept"} {
		if err := validateRecruitDataScope(bad); err != ErrInvalidRecruitDataScope {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}

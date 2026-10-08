//go:build integration

package apitest

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/testutil"
)

// newSyncService wires an OrgSyncService to a fake WeCom API. users maps a
// department id to the JSON array served for /user/list.
func newSyncService(t *testing.T, env *testutil.Env, depts string, users map[string]string) *wecom.OrgSyncService {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"tok","expires_in":7200}`))
	})
	mux.HandleFunc("/department/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","department":` + depts + `}`))
	})
	mux.HandleFunc("/user/list", func(w http.ResponseWriter, r *http.Request) {
		list := users[r.URL.Query().Get("department_id")]
		if list == "" {
			list = "[]"
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","userlist":` + list + `}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := &client.Config{CorpID: "corp", Secret: "secret-" + t.Name(), APIBaseURL: srv.URL}
	c := client.NewClient(cfg, client.NewTokenManager(cfg, nil, zap.NewNop()), zap.NewNop())
	return wecom.NewOrgSyncService(c, env.Pool)
}

// Regression: a sync that gets no members from WeCom (e.g. the app's visible
// range is empty) used to report "completed" with 0 and unlink every employee.
func TestWeComSyncEmployeesFailsWhenWeComReturnsNoMembers(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "Linked Employee")
	env.Exec(t, `UPDATE employees SET wecom_userid = 'linked-user' WHERE id = $1`, emp)

	svc := newSyncService(t, env, `[{"id":1,"name":"Root","parentid":0}]`, nil)
	record, err := svc.SyncEmployees(t.Context(), "tester")

	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrBadRequest {
		t.Fatalf("err = %v, want a BAD_REQUEST AppError", err)
	}
	if !strings.Contains(appErr.Message, "no members") {
		t.Errorf("message = %q, want it to explain that WeCom returned no members", appErr.Message)
	}
	if record == nil || record.Status != "failed" {
		t.Fatalf("record = %+v, want status failed", record)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_records WHERE id = $1 AND status = 'failed' AND error_message IS NOT NULL`, record.ID); n != 1 {
		t.Errorf("failed sync record not persisted with its error message")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = 'linked-user'`, emp); n != 1 {
		t.Errorf("employee was unlinked by a sync that saw no members")
	}
}

func TestWeComSyncEmployeesFailsWhenWeComReturnsNoDepartments(t *testing.T) {
	env := testutil.New(t)
	svc := newSyncService(t, env, `[]`, nil)
	record, err := svc.SyncEmployees(t.Context(), "tester")

	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrBadRequest {
		t.Fatalf("err = %v, want a BAD_REQUEST AppError", err)
	}
	if record == nil || record.Status != "failed" {
		t.Fatalf("record = %+v, want status failed", record)
	}
}

func TestWeComSyncEmployeesStagesNewMembers(t *testing.T) {
	env := testutil.New(t)
	svc := newSyncService(t, env,
		`[{"id":1,"name":"Root","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"newbie","name":"Newbie","department":[1],"main_department":1,"status":1}]`})

	record, err := svc.SyncEmployees(t.Context(), "tester")
	if err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	if record.Status != "completed" || record.SuccessCount != 1 {
		t.Fatalf("record = %+v, want completed with 1 staged", record)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE entity_type = 'employee' AND wecom_id = 'newbie' AND change_type = 'create'`); n != 1 {
		t.Errorf("expected one staged create for the new member")
	}
}

// The organization sync must use the address-book sync secret
// (WECOM_CONTACTS_SECRET); login and everything else keep the application secret.
// In the fake tenant the application's own secret sees no departments, so a
// sync that used it would fail.
func TestWeComSyncUsesTheContactsSecret(t *testing.T) {
	env := testutil.New(t)
	admin := testutil.Admin

	resp := env.Do(t, admin, "POST", "/api/wecom/sync/employees", nil)
	if resp.Status != 200 {
		t.Fatalf("sync employees = %s, want 200 (the contacts secret sees the directory)", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE entity_type = 'employee' AND wecom_id = 'from-contacts'`); n != 1 {
		t.Errorf("member from the contacts directory was not staged")
	}

	// Login still goes through the application secret.
	env.CreateUser(t, "local-split", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-split' WHERE id = 'local-split'`)
	env.WeComLoginCode("code-split", "wx-split")
	if login := wecomLogin(t, env, "qr", "code-split"); login.Status != 200 {
		t.Errorf("login = %s, want 200 using the application secret", login)
	}
}

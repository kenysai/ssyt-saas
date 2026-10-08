package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap"
)

func TestWithAccessToken(t *testing.T) {
	tests := []struct {
		name, path, token, want string
	}{
		{"no query string", "/department/list", "tok", "/department/list?access_token=tok"},
		{"existing query string", "/user/getuserinfo?code=abc", "tok", "/user/getuserinfo?code=abc&access_token=tok"},
		{"token is escaped", "/user/list?department_id=1", "a+b/c", "/user/list?department_id=1&access_token=a%2Bb%2Fc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withAccessToken(tt.path, tt.token); got != tt.want {
				t.Errorf("withAccessToken(%q, %q) = %q, want %q", tt.path, tt.token, got, tt.want)
			}
		})
	}
}

// fakeWeCom serves /gettoken and records the last API request.
func fakeWeCom(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"tok-1","expires_in":7200}`))
	})
	mux.HandleFunc("/", handler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := &Config{CorpID: "corp", Secret: "secret", APIBaseURL: srv.URL}
	return NewClient(cfg, NewTokenManager(cfg, nil, zap.NewNop()), zap.NewNop())
}

func TestGetUserByCodeUsesGetWithCodeInQuery(t *testing.T) {
	var method, path, code, token string
	c := fakeWeCom(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		code, token = r.URL.Query().Get("code"), r.URL.Query().Get("access_token")
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","userid":"zhangsan"}`))
	})

	got, err := c.GetUserByCode(context.Background(), "a+b/c")
	if err != nil {
		t.Fatalf("GetUserByCode: %v", err)
	}
	if method != http.MethodGet || path != "/auth/getuserinfo" {
		t.Errorf("request = %s %s, want GET /auth/getuserinfo", method, path)
	}
	if code != "a+b/c" || token != "tok-1" {
		t.Errorf("code=%q access_token=%q, want the escaped code and the token as separate params", code, token)
	}
	if got.UserID != "zhangsan" {
		t.Errorf("UserID = %q, want zhangsan (lowercase userid must decode)", got.UserID)
	}
}

func TestGetUserByOAuthCodeKeepsCodeAndTokenSeparate(t *testing.T) {
	var code, token string
	c := fakeWeCom(t, func(w http.ResponseWriter, r *http.Request) {
		code, token = r.URL.Query().Get("code"), r.URL.Query().Get("access_token")
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","UserId":"lisi"}`))
	})
	got, err := c.GetUserByOAuthCode(context.Background(), "xyz")
	if err != nil {
		t.Fatalf("GetUserByOAuthCode: %v", err)
	}
	if code != "xyz" || token != "tok-1" || got.UserID != "lisi" {
		t.Errorf("code=%q token=%q user=%q", code, token, got.UserID)
	}
}

func TestAPIErrorCarriesTheWeComCode(t *testing.T) {
	c := fakeWeCom(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":48009,"errmsg":"api forbidden for contact assistant"}`))
	})
	_, err := c.GetDepartmentList(context.Background())

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 48009 {
		t.Fatalf("err = %v, want an *APIError with code 48009", err)
	}
	if want := "WeCom API error: 48009 - api forbidden for contact assistant"; err.Error() != want {
		t.Errorf("message = %q, want it unchanged (%q)", err.Error(), want)
	}
}

package client

import "testing"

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

package auth

import (
	"context"
	"errors"
	"strings"
)

// MockTokenPrefix starts the development-only bearer token. The bare token is the mock
// administrator; "mock-dev-token:<role code>" acts as an ordinary user holding just that
// role, so permissions, menus and data scope can be looked at the way that role sees them.
const MockTokenPrefix = "mock-dev-token"

// ErrUnknownMockRole is returned for a mock token naming a role that does not exist.
var ErrUnknownMockRole = errors.New("unknown role for mock login")

// MockUsers makes sure a development user holding the role exists, and returns its id and
// name. It is only ever used while mock login is on, which configuration allows in the
// development environment alone.
type MockUsers interface {
	EnsureMockUser(ctx context.Context, roleCode string) (userID, name string, err error)
}

// mockRoleOf returns the role a mock token asks to act as, "" for the plain administrator
// token. Anything after the prefix that is not ":<role>" keeps meaning "administrator", as
// before, so existing scripts that send mock-dev-token-xyz still work.
func mockRoleOf(token string) string {
	rest := strings.TrimPrefix(token, MockTokenPrefix)
	if !strings.HasPrefix(rest, ":") {
		return ""
	}
	role := strings.TrimSpace(strings.TrimPrefix(rest, ":"))
	if role == "admin" {
		return ""
	}
	return role
}

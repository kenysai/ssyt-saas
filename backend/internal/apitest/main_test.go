//go:build integration

package apitest

import (
	"os"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/settlement"
)

// The suite settles months older than the feature went live: only there is a month no other suite's data reaches.
// The month is set once, before any environment is built, and the launch test moves it for the check it makes.
func TestMain(m *testing.M) {
	settlement.LaunchMonth = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	os.Exit(m.Run())
}

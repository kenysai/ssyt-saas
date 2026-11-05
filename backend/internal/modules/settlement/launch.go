package settlement

import (
	"os"
	"time"
)

// launchDefault is the month internal settlement went live. Nothing before it was ever priced, so a close there would
// write a debt the company never owed: such a month is refused instead of settled.
var launchDefault = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

// LaunchMonth is the first month a close may write. The test suites settle months older than the feature - it is the
// only way they can pick a month no other suite's data touches - so they move it with SETTLEMENT_LAUNCH_MONTH
// (YYYY-MM). A value that is not a month keeps the default, which is the strict one.
var LaunchMonth = launchMonth()

func launchMonth() time.Time {
	if month, err := time.Parse("2006-01", os.Getenv("SETTLEMENT_LAUNCH_MONTH")); err == nil {
		return month
	}
	return launchDefault
}

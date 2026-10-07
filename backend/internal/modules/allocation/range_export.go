package allocation

import "time"

// ParseMonthRange is the exported form of parseMonthRange for other modules (reports):
// same rules and the same Err* sentinels.
func ParseMonthRange(month, start, end string) ([]time.Time, error) {
	return parseMonthRange(month, start, end)
}

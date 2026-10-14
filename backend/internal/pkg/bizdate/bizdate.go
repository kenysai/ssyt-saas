// Package bizdate is the single definition of the business time zone and of "today" in it. The servers run in
// UTC but the business runs in Beijing time, so between 00:00 and 08:00 Beijing time the server's own idea of
// today is yesterday. Anything the server must decide a calendar day for goes through here.
package bizdate

import "time"

// Zone is the time zone people read days, weeks and months in. China has no daylight saving, so a fixed offset
// is exact (and needs no tzdata).
var Zone = time.FixedZone("Asia/Shanghai", 8*60*60)

// Today returns the business (Beijing) calendar date of the instant now, as that date at 00:00 UTC: the same
// representation as a Postgres date column scanned by pgx and as a date parsed from "YYYY-MM-DD", so it can
// be compared with and stored next to them.
func Today(now time.Time) time.Time {
	y, m, d := now.In(Zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

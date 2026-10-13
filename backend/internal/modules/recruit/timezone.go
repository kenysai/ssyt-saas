package recruit

import "time"

// BusinessZone is the time zone people read recruitment days, weeks and months in. Times are stored as UTC
// timestamptz; a report that groups by business day computes the boundaries here and passes them to SQL as
// timestamptz parameters. China has no daylight saving, so a fixed offset is exact (and needs no tzdata).
var BusinessZone = time.FixedZone("Asia/Shanghai", 8*60*60)

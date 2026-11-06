import dayjs from 'dayjs'

// The backend sends DATE columns that are Go time.Time as "2024-02-01T00:00:00Z", while
// <input type="date"> and the date-only request fields want "2024-02-01". Anything that
// puts a server date into a form or on screen goes through dateOnly.
export function dateOnly(value?: string | null): string {
  const m = /^(\d{4}-\d{2}-\d{2})/.exec(value ?? '')
  return m ? m[1] : ''
}

// <input type="datetime-local"> yields "2024-05-01T10:00" in the user's local time, but
// the backend parses RFC 3339; this attaches the local offset by converting to UTC.
export function localDateTimeToISO(value: string): string | undefined {
  if (!value) return undefined
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString()
}

// What users see. A business day (hire date, join date, start date...) is shown as a date and
// an event (created, changed, last login...) as date and time, always in the same shape.
// The helpers return `empty` for a missing or unreadable value, never the raw string.

// "2024-02-01T00:00:00Z" or "2024-02-01" -> "2024-02-01". Read as text, not through Date: a DATE column
// arrives as midnight UTC, which a Date in a time zone west of UTC would turn into the day before.
export function formatDate(value?: string | null, empty = '-'): string {
  return dateOnly(value) || empty
}

// An instant -> "2024-02-01 08:30" in the browser's time zone.
export function formatDateTime(value?: string | null, empty = '-'): string {
  if (!value) return empty
  const d = dayjs(value)
  return d.isValid() ? d.format('YYYY-MM-DD HH:mm') : empty
}

// "2026-08" or "2026-08-07..." -> "2026-08".
export function formatMonth(value?: string | null, empty = '-'): string {
  const m = /^(\d{4}-\d{2})/.exec(value ?? '')
  return m ? m[1] : empty
}

// The business day (Asia/Shanghai) as "YYYY-MM-DD", whatever the browser's time zone. The server decides
// "today" the same way (business_today()), so a resignation dated today is not counted differently here.
export function businessToday(now = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(now)
}

// Whole months from start to end (a tenure); null when either day is missing or the end is before the start.
export function tenureMonths(start?: string | null, end?: string | null): number | null {
  const from = dateOnly(start)
  const to = dateOnly(end)
  if (!from || !to) return null
  const a = dayjs(from)
  const b = dayjs(to)
  if (!a.isValid() || !b.isValid() || b.isBefore(a, 'day')) return null
  return b.diff(a, 'month')
}

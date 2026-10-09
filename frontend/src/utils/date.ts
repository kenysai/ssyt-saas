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

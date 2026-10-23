// Helpers of the recruitment reports: calendar days, number formats and the little rules the screens share. A day is
// the text YYYY-MM-DD in Beijing, as the server counts them; every calculation here is on that text (through UTC), so
// the result does not depend on the time zone of the browser.

const DAY_MS = 86_400_000
const BEIJING_OFFSET_MS = 8 * 3_600_000

const pad = (n: number) => String(n).padStart(2, '0')
const toText = (ms: number) => {
  const d = new Date(ms)
  return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`
}
const toMs = (day: string) => Date.UTC(+day.slice(0, 4), +day.slice(5, 7) - 1, +day.slice(8, 10))

// A real calendar day written as YYYY-MM-DD (2026-02-30 is not one).
export function isDay(value: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && toText(toMs(value)) === value
}

// The calendar day it is in Beijing at this instant (milliseconds since the epoch).
export function todayBeijing(now: number = Date.now()): string {
  return toText(now + BEIJING_OFFSET_MS)
}

export function addDays(day: string, n: number): string {
  return toText(toMs(day) + n * DAY_MS)
}

// The Monday of the week (Monday to Sunday) the day is in.
export function mondayOf(day: string): string {
  const weekday = new Date(toMs(day)).getUTCDay() // 0 = Sunday
  return addDays(day, -((weekday + 6) % 7))
}

export const sundayOf = (day: string) => addDays(mondayOf(day), 6)

// "2026-05" of a day, or the first and last day of a month "2026-05".
export const monthOf = (day: string) => day.slice(0, 7)
export const monthStart = (month: string) => `${month}-01`
export function monthEnd(month: string): string {
  const y = +month.slice(0, 4)
  const m = +month.slice(5, 7)
  return toText(Date.UTC(y, m, 0)) // day 0 of the next month
}

// The month n months after (before, when negative) "2026-05".
export function shiftMonth(month: string, n: number): string {
  const idx = +month.slice(0, 4) * 12 + (+month.slice(5, 7) - 1) + n
  return `${Math.floor(idx / 12)}-${pad((idx % 12) + 1)}`
}

export const monthText = (year: number, month: number) => `${year}-${pad(month)}`

// The windows the analysis tab offers: the last n days (today included) and the calendar months.
export type RangePreset = 'last7' | 'last30' | 'last90' | 'thisMonth' | 'lastMonth'
export const RANGE_PRESETS: RangePreset[] = ['last7', 'last30', 'last90', 'thisMonth', 'lastMonth']

export function presetRange(preset: RangePreset, today: string): { from: string; to: string } {
  switch (preset) {
    case 'last7':
      return { from: addDays(today, -6), to: today }
    case 'last30':
      return { from: addDays(today, -29), to: today }
    case 'last90':
      return { from: addDays(today, -89), to: today }
    case 'thisMonth':
      return { from: monthStart(monthOf(today)), to: today }
    case 'lastMonth': {
      const last = shiftMonth(monthOf(today), -1)
      return { from: monthStart(last), to: monthEnd(last) }
    }
  }
}

// The preset a window is exactly, so the button that made it can show as chosen.
export function presetOf(from: string, to: string, today: string): RangePreset | null {
  return RANGE_PRESETS.find((p) => {
    const r = presetRange(p, today)
    return r.from === from && r.to === to
  }) ?? null
}

// The server refuses a window of more than 366 days, and one that ends before it starts.
export const MAX_RANGE_DAYS = 366
export type RangeProblem = 'order' | 'tooLong' | null
export function rangeProblem(from: string, to: string): RangeProblem {
  if (!from || !to) return null
  if (from > to) return 'order'
  return (toMs(to) - toMs(from)) / DAY_MS + 1 > MAX_RANGE_DAYS ? 'tooLong' : null
}

// ---------------------------------------------------------------- numbers

export const DASH = '—'

// A rate the server already rounded; a rate without a denominator (null) is a dash.
export const fmtPct = (v: number | null | undefined) => (v === null || v === undefined ? DASH : `${v.toFixed(1)}%`)

export const fmtNum = (v: number | null | undefined) => (typeof v === 'number' ? v.toLocaleString('en-US') : DASH)

// Days with one decimal (a stretch with nobody in it, n 0, is a dash).
export const fmtDays = (v: number | null | undefined, n = 1) => (typeof v !== 'number' || n === 0 ? DASH : v.toFixed(1))

// The share of a total, one decimal, for a bar's width: never over 100, never negative.
export function barWidth(count: number, max: number): number {
  if (max <= 0 || count <= 0) return 0
  return Math.min(100, (count * 100) / max)
}

// Whether a funnel has anybody in it at all (four empty bars say nothing).
export const funnelIsEmpty = (funnel: { count: number }[] | undefined) => !funnel || funnel.every((s) => s.count === 0)

// The text of a rate or count Signal's numbers: percentages with one decimal, the intake as a whole number.
export function signalNumbers(s: { code: string; cur: number; base: number }): { cur: string; base: string } {
  if (s.code === 'INTAKE_DROP') return { cur: String(Math.round(s.cur)), base: s.base.toFixed(1) }
  return { cur: s.cur.toFixed(1), base: s.base.toFixed(1) }
}

// The time of day (HH:mm) of an instant in Beijing, whatever the browser's time zone is.
export function timeBeijing(iso: string | null | undefined): string {
  const ms = iso ? Date.parse(iso) : NaN
  if (Number.isNaN(ms)) return DASH
  const d = new Date(ms + BEIJING_OFFSET_MS)
  return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`
}

// The windows of the efficiency table (the last n days; 3650 is "all") and the thresholds of a stalled candidate.
export const HR_WINDOWS = [7, 30, 90, 3650]
export const STALE_OPTIONS = [7, 14, 30, 60]

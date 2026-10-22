import type { TFunction } from 'i18next'
import { apiErrorBody } from './utils'
import {
  INTERVIEW_RESULT_KEYS, type AdvanceTo, type CreateInterviewRequest, type FeedbackAIEvaluation, type Interview, type InterviewResult, type ParseLinkResult,
} from './api'

// Pure helpers of the interview screens (the interview tab, the calendar, the quick edit, the feedback link).

// ---------------------------------------------------------------- results

export const resultLabel = (t: TFunction, result: string): string => {
  const key = INTERVIEW_RESULT_KEYS[result as InterviewResult]
  return key ? t(`recruit.status.${key}`) : result
}

export type ResultTone = 'default' | 'success' | 'error' | 'warning' | 'orange'

// How a result is coloured: pending grey, passed green, failed red, no-show amber, on hold orange.
export function resultTone(result: string): ResultTone {
  switch (result) {
    case '通过': return 'success'
    case '未通过': return 'error'
    case '爽约': return 'warning'
    case '待定': return 'orange'
    default: return 'default'
  }
}

// The colour of a chip with the result in it: the MUI colour of the tone ("on hold" is orange, which MUI has no colour
// for; its chip is grey and takes its orange from the caller).
export const resultChipColor = (result: string): 'default' | 'success' | 'error' | 'warning' => {
  const tone = resultTone(result)
  return tone === 'orange' ? 'default' : tone
}

// ---------------------------------------------------------------- calendar dates (the viewer's own time zone)

export type CalendarView = 'month' | 'week' | 'day'

const pad = (n: number) => String(n).padStart(2, '0')

export const addDays = (d: Date, n: number): Date => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n)
export const startOfMonth = (d: Date): Date => new Date(d.getFullYear(), d.getMonth(), 1)
// The Monday of the week the day is in (weeks start on Monday).
export const startOfWeek = (d: Date): Date => addDays(new Date(d.getFullYear(), d.getMonth(), d.getDate()), 1 - (d.getDay() || 7))
export const isSameDay = (a: Date, b: Date): boolean => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()
// "2026-10-14": the key a day's interviews are grouped under.
export const dayKey = (d: Date): string => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
export const hourMinute = (d: Date): string => `${pad(d.getHours())}:${pad(d.getMinutes())}`

// The days the calendar asks the server for, from the first day's 00:00 to the last day's 23:59:59 (both ends are
// included by the server). The month grid is six weeks from the Monday on or before the 1st: 42 days, inside the
// server's 45-day limit.
export function calendarRange(view: CalendarView, cursor: Date): { start: Date; end: Date } {
  let first: Date
  let last: Date
  if (view === 'month') {
    first = startOfWeek(startOfMonth(cursor))
    last = addDays(first, 41)
  } else if (view === 'week') {
    first = startOfWeek(cursor)
    last = addDays(first, 6)
  } else {
    first = new Date(cursor.getFullYear(), cursor.getMonth(), cursor.getDate())
    last = first
  }
  return {
    start: first,
    end: new Date(last.getFullYear(), last.getMonth(), last.getDate(), 23, 59, 59),
  }
}

// An instant as RFC 3339 with a zone ("2026-10-12T16:00:00Z"): what the range endpoint reads.
export const toRfc3339 = (d: Date): string => d.toISOString().replace(/\.\d{3}Z$/, 'Z')

// Where the cursor goes for "previous" (-1) and "next" (+1): a month, a week or a day.
export function shiftCursor(view: CalendarView, cursor: Date, delta: number): Date {
  if (view === 'month') return new Date(cursor.getFullYear(), cursor.getMonth() + delta, 1)
  return addDays(cursor, delta * (view === 'week' ? 7 : 1))
}

const WEEKDAY_KEYS = ['weekdaySun', 'weekdayMon', 'weekdayTue', 'weekdayWed', 'weekdayThu', 'weekdayFri', 'weekdaySat']
// The weekday of a date, by Date.getDay() (0 is Sunday).
export const weekdayLabel = (t: TFunction, day: number): string => t(`recruit.label.${WEEKDAY_KEYS[day]}`)

// "2026 年 10 月", "2026 年 10 月 · 10/12 - 10/18" or "2026 年 10 月 14 日（周三）".
export function calendarTitle(t: TFunction, view: CalendarView, cursor: Date): string {
  const month = t('recruit.label.calMonth', { year: cursor.getFullYear(), month: cursor.getMonth() + 1 })
  if (view === 'month') return month
  if (view === 'week') {
    const s = startOfWeek(cursor)
    const e = addDays(s, 6)
    return `${month} · ${s.getMonth() + 1}/${s.getDate()} - ${e.getMonth() + 1}/${e.getDate()}`
  }
  return t('recruit.label.calDay', { year: cursor.getFullYear(), month: cursor.getMonth() + 1, day: cursor.getDate(), weekday: weekdayLabel(t, cursor.getDay()) })
}

// ---------------------------------------------------------------- overlapping events

// An interview records its start only; for deciding which events stand side by side it counts as one hour, the
// height of one hour of the calendar grid (a card is as tall as that, so cards never run over each other).
export const ASSUMED_DURATION_MIN = 60

export interface LaidOut<T> {
  item: T
  col: number // the column of the event inside its cluster of overlapping events
  colCount: number // how many columns that cluster needs
}

// The classic calendar layout: events sorted by start; those that overlap (a chain of overlaps counts) form a
// cluster; inside a cluster each event takes the first column whose last event has ended, or opens a new one. The
// cluster's column count is the widest overlap, and the event's width is one column of it.
export function layoutOverlaps<T extends { id: number; appointment_time: string }>(items: T[], minutes: number = ASSUMED_DURATION_MIN): LaidOut<T>[] {
  const sorted = items
    .map((item) => {
      const start = new Date(item.appointment_time).getTime()
      return { item, start, end: start + minutes * 60_000 }
    })
    .filter((x) => !Number.isNaN(x.start))
    .sort((a, b) => a.start - b.start || a.item.id - b.item.id)

  const clusters: (typeof sorted)[] = []
  let current: typeof sorted = []
  let clusterEnd = -Infinity
  for (const it of sorted) {
    if (current.length === 0 || it.start < clusterEnd) {
      current.push(it)
      clusterEnd = Math.max(clusterEnd, it.end)
    } else {
      clusters.push(current)
      current = [it]
      clusterEnd = it.end
    }
  }
  if (current.length) clusters.push(current)

  const out: LaidOut<T>[] = []
  for (const cluster of clusters) {
    const columnEnds: number[] = []
    const placed: { item: T; col: number }[] = []
    for (const it of cluster) {
      let col = columnEnds.findIndex((end) => it.start >= end)
      if (col === -1) {
        col = columnEnds.length
        columnEnds.push(it.end)
      } else {
        columnEnds[col] = it.end
      }
      placed.push({ item: it.item, col })
    }
    for (const p of placed) out.push({ ...p, colCount: columnEnds.length })
  }
  return out
}

// ---------------------------------------------------------------- the interview tab

export interface JobGroup {
  key: string
  jobTitle: string
  projectTeamName: string
  items: Interview[]
}

// The interviews, latest first, grouped by the vacancy they were scheduled for (an interview keeps the vacancy the
// candidate was on at the time). An interview without a vacancy snapshot takes the candidate's current vacancy.
export function groupInterviewsByJob(
  interviews: Interview[],
  current: { job_title: string | null; project_team_name: string | null },
  noJobLabel: string,
): JobGroup[] {
  const sorted = [...interviews].sort((a, b) => new Date(b.appointment_time).getTime() - new Date(a.appointment_time).getTime() || b.id - a.id)
  const groups = new Map<string, JobGroup>()
  for (const i of sorted) {
    const key = i.job_id ? String(i.job_id) : 'current'
    let g = groups.get(key)
    if (!g) {
      g = {
        key,
        jobTitle: i.job_title || current.job_title || noJobLabel,
        projectTeamName: i.project_team_name || (i.job_id ? '' : current.project_team_name || ''),
        items: [],
      }
      groups.set(key, g)
    }
    g.items.push(i)
  }
  return [...groups.values()]
}

// The next round number: one more than the highest so far.
export const nextRoundNumber = (interviews: Pick<Interview, 'round_number'>[]): number =>
  interviews.reduce((max, i) => Math.max(max, i.round_number || 0), 0) + 1

// ---------------------------------------------------------------- the feedback link

export const FEEDBACK_BLESSINGS = [
  '感谢您抽出时间参与面试，您的反馈对我们非常重要，期待收到您的宝贵意见！',
  '辛苦了！您的专业评价将帮助我们做出更好的决策，期待您的反馈！',
  '感谢您的时间与专业判断，您的意见对候选人和团队都至关重要！',
  '百忙之中打扰，感谢您参与本次面试，期待您的真实评价！',
  '感谢您的辛苦付出，您的反馈是我们优化招聘流程的重要依据！',
  '辛苦啦！期待您分享对候选人的专业看法，感谢您的支持！',
  '感谢您参与面试，您的每一条反馈都非常宝贵，期待收到！',
  '麻烦您花几分钟填写反馈，您的意见对我们意义重大，感谢！',
  '感谢您的时间与耐心，期待您的专业评价，祝工作顺利！',
  '辛苦了！感谢您对招聘工作的大力支持，期待您的宝贵反馈！',
]

export const pickBlessing = (random: () => number = Math.random): string =>
  FEEDBACK_BLESSINGS[Math.min(FEEDBACK_BLESSINGS.length - 1, Math.floor(random() * FEEDBACK_BLESSINGS.length))]

// The message HR pastes to the interviewer (in a chat, a mail). It is the text of a message to Chinese-speaking
// colleagues, as in rims, so it does not change with the language of the screen. The candidate's and the
// interviewer's names fall back to the generic words.
export function buildFeedbackCopyText(args: { interviewerName: string; candidateName: string; jobTitle: string | null; link: string; blessing: string }): string {
  const name = args.candidateName || '候选人'
  const nameJob = args.jobTitle ? `${name}-${args.jobTitle}` : name
  const interviewer = args.interviewerName || '面试官'
  return `面试官 ${interviewer} 您好，请通过此链接-> ${args.link}\n对候选人 【${nameJob}】 的面试结果进行反馈。\n${args.blessing}`
}

export type FeedbackLinkState = 'none' | 'waiting' | 'submitted' | 'expired'

// What the interview's feedback link is doing: not made, waiting for the interviewer, answered, or expired.
export function feedbackLinkState(i: Pick<Interview, 'has_feedback_token' | 'feedback_token_expiry' | 'feedback_submitted_at'>, now: number = Date.now()): FeedbackLinkState {
  if (!i.has_feedback_token) return 'none'
  if (i.feedback_submitted_at) return 'submitted'
  if (i.feedback_token_expiry && new Date(i.feedback_token_expiry).getTime() < now) return 'expired'
  return 'waiting'
}

// ---------------------------------------------------------------- the interview form

// 'schedule' puts a new interview in the diary (result 待面试), 'edit' changes one that is still waiting, 'result'
// records what came out of it.
export type InterviewFormMode = 'schedule' | 'edit' | 'result'

export interface InterviewFormValues {
  round_number: string // typed; read as a whole number at least 1
  appointment_time: string // datetime-local value, in the viewer's time zone
  interviewer_name: string
  interviewer_user_id: string | null
  result: InterviewResult
  advance_to: AdvanceTo | ''
  technical_feedback: string
  meeting_link: string
  meeting_platform: string
  meeting_text: string // the pasted invitation, only to be parsed
}

// "2026-10-14T09:05": an instant as the value of a datetime-local input, in the viewer's time zone.
export function toDateTimeInput(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function isoToDateTimeInput(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : toDateTimeInput(d)
}

// A datetime-local value (a wall clock time with no zone) as an instant with a zone. null when it is not a time.
export function dateTimeInputToIso(value: string): string | null {
  if (!value) return null
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? null : d.toISOString()
}

export function newInterviewValues(round: number, now: Date = new Date()): InterviewFormValues {
  return {
    round_number: String(round),
    appointment_time: toDateTimeInput(now),
    interviewer_name: '',
    interviewer_user_id: null,
    result: '待面试',
    advance_to: '',
    technical_feedback: '',
    meeting_link: '',
    meeting_platform: '',
    meeting_text: '',
  }
}

// The form for an interview that exists. Recording a result starts at "通过, continue interviewing"; changing one
// already recorded starts without a next step (nobody is moved unless the user picks one).
export function interviewToValues(i: Interview, mode: InterviewFormMode): InterviewFormValues {
  const recording = mode === 'result' && (i.result === '待面试' || i.result === '待定')
  return {
    round_number: String(i.round_number),
    appointment_time: isoToDateTimeInput(i.appointment_time),
    interviewer_name: i.interviewer_name,
    interviewer_user_id: i.interviewer_user_id,
    result: mode === 'edit' ? '待面试' : recording ? '通过' : i.result,
    advance_to: recording ? 'next_round' : '',
    technical_feedback: i.technical_feedback || '',
    meeting_link: i.meeting_link || '',
    meeting_platform: i.meeting_platform || '',
    meeting_text: '',
  }
}

export type InterviewFormError = 'interviewerRequired' | 'appointmentRequired'

export function validateInterviewValues(v: InterviewFormValues): InterviewFormError | null {
  if (!v.interviewer_name.trim()) return 'interviewerRequired'
  if (!dateTimeInputToIso(v.appointment_time)) return 'appointmentRequired'
  return null
}

// The request body of the form. Scheduling and editing a waiting interview keep the result 待面试 and send no next
// step; recording sends the chosen result, and a next step only for 通过 and only when one is chosen. The
// feedback text is sent only where the form shows it (recording).
export function buildInterviewRequest(mode: InterviewFormMode, v: InterviewFormValues): CreateInterviewRequest {
  const body: CreateInterviewRequest = {
    round_number: Math.max(1, Math.trunc(Number(v.round_number)) || 1),
    appointment_time: dateTimeInputToIso(v.appointment_time) ?? '',
    interviewer_name: v.interviewer_name.trim(),
    interviewer_user_id: v.interviewer_user_id || null,
    meeting_link: v.meeting_link.trim() || null,
    meeting_platform: v.meeting_platform.trim() || null,
    result: mode === 'result' ? v.result : '待面试',
  }
  if (mode === 'result') {
    body.technical_feedback = v.technical_feedback
    if (v.result === '通过' && v.advance_to) body.advance_to = v.advance_to
  }
  return body
}

// The first web address in a pasted invitation, so that a pasted link alone is kept without pressing "parse". An
// address ends at white space, a quote, a bracket or any non-ASCII character (a link written without a space before
// the Chinese that follows it must not take that text along), as in the server's parser.
// (no `i` flag: it would make the excluded non-ASCII range swallow the letters k and s by case folding)
const URL_IN_TEXT = /[Hh][Tt][Tt][Pp][Ss]?:\/\/[^\s<>"'\u0080-\u{10FFFF}]+/u
export function firstUrl(text: string): string {
  return text.match(URL_IN_TEXT)?.[0] ?? ''
}

// A link that is safe to put in an href: http or https only (never javascript:).
export const isHttpUrl = (s: string | null | undefined): boolean => !!s && /^https?:\/\//i.test(s.trim())

// What "one-click parse" found, put into the form: the link and platform as parsed, the time in the viewer's zone.
// Fields the parser did not find are left as they are. `filled` names what was found.
export function applyParsedInvitation(v: InterviewFormValues, r: ParseLinkResult): { values: InterviewFormValues; filled: ('link' | 'platform' | 'time')[] } {
  const next = { ...v }
  const filled: ('link' | 'platform' | 'time')[] = []
  if (r.meeting_link) { next.meeting_link = r.meeting_link; filled.push('link') }
  if (r.meeting_platform) { next.meeting_platform = r.meeting_platform; filled.push('platform') }
  const at = isoToDateTimeInput(r.appointment_time)
  if (at) { next.appointment_time = at; filled.push('time') }
  return { values: next, filled }
}

// ---------------------------------------------------------------- the quick edit (from the calendar)

export interface QuickEditState {
  result: InterviewResult
  advance: AdvanceTo | ''
}

// A waiting interview starts at "通过, next round" (the usual outcome); a recorded one keeps its result and moves nobody.
export function quickEditDefaults(result: InterviewResult): QuickEditState {
  return result === '待面试' ? { result: '通过', advance: 'next_round' } : { result, advance: '' }
}

export function buildQuickEditRequest(s: QuickEditState, feedback: string): { result: InterviewResult; technical_feedback: string; advance_to?: AdvanceTo } {
  const body: { result: InterviewResult; technical_feedback: string; advance_to?: AdvanceTo } = { result: s.result, technical_feedback: feedback }
  if (s.result === '通过' && s.advance) body.advance_to = s.advance
  return body
}

// ---------------------------------------------------------------- the interviewer's public page

// The comment must be 10 to 4000 characters (the server checks the same).
export const FEEDBACK_MIN_LENGTH = 10
export const FEEDBACK_MAX_LENGTH = 4000

// Clicking the star that is already the rating clears it.
export const toggleRating = (current: number | null, n: number): number | null => (current === n ? null : n)

export type FeedbackFailure = 'expired' | 'invalid' | 'submitted' | 'other'

// What a failed call on the feedback link means for the page: the link is expired (410), does not exist (404, for
// every kind of unusable link), was answered already (409), or it is something else (too many requests, a server
// error) that says nothing about the link. The error code is read first; the status stands in when there is none.
export function feedbackFailure(err: unknown): FeedbackFailure {
  const code = apiErrorBody(err)?.code
  const status = (err as { response?: { status?: number } })?.response?.status
  if (code === 'RECRUIT_FEEDBACK_LINK_EXPIRED' || (!code && status === 410)) return 'expired'
  if (code === 'RECRUIT_FEEDBACK_LINK_INVALID' || (!code && status === 404)) return 'invalid'
  if (code === 'RECRUIT_FEEDBACK_ALREADY_SUBMITTED' || (!code && status === 409)) return 'submitted'
  return 'other'
}

// The length the server counts: characters (not UTF-16 units) of the text without surrounding blanks.
export const commentLength = (s: string): number => Array.from(s.trim()).length

// ---------------------------------------------------------------- reading what the server may not have sent as expected

export const asArray = (v: unknown): unknown[] => (Array.isArray(v) ? v : [])
export const asRecord = (v: unknown): Record<string, unknown> => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : {})
// Text from something that should be a string (a number is shown as it is, anything else as nothing).
export const asText = (v: unknown): string => (typeof v === 'string' ? v : typeof v === 'number' ? String(v) : '')
export const asNumber = (v: unknown): number | null => (typeof v === 'number' && Number.isFinite(v) ? v : null)

// The strings of a value that should be a list of strings (one string stands for a list of one).
export const textList = (v: unknown): string[] => (typeof v === 'string' ? [v] : asArray(v).map(asText)).map((s) => s.trim()).filter(Boolean)

// The conclusion of the AI evaluation, when it has anything to show.
export function aiEvaluationParts(ai: FeedbackAIEvaluation | null | undefined) {
  if (!ai || typeof ai !== 'object') return null
  const dims = asRecord(ai.dimensions)
  const parts = {
    total: asNumber(ai.total_score),
    tech: asNumber(dims.tech_match),
    background: asNumber(dims.background_match),
    stability: asNumber(dims.stability_match),
    advantages: textList(ai.core_advantages),
    suggestions: textList(ai.interview_suggestions),
  }
  const any = parts.total != null || parts.tech != null || parts.background != null || parts.stability != null || parts.advantages.length > 0 || parts.suggestions.length > 0
  return any ? parts : null
}

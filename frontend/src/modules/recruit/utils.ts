import type { TFunction } from 'i18next'
import { apiErrorMessage } from '@/utils/apiError'
import { CANDIDATE_STATUS_KEYS, DIRECTION_KEYS, JOB_STATUS_KEYS, REASON_KEYS, SOURCE_KEYS, type JobStatus } from './api'
import { listJoin } from '@/utils/list'
import { cityLabel } from '@/components'

// ---------------------------------------------------------------- labels of the stored Chinese words

// A stored word is shown translated when it is one of the fixed vocabularies, and as it is otherwise
// (a status a newer server sends, a source typed by hand).
function labelOf(t: TFunction, keys: Record<string, string>, category: string, value: string): string {
  const key = keys[value]
  return key ? t(`recruit.${category}.${key}`) : value
}

export const statusLabel = (t: TFunction, status: string) => labelOf(t, CANDIDATE_STATUS_KEYS, 'status', status)
export const jobStatusLabel = (t: TFunction, status: JobStatus | string) => labelOf(t, JOB_STATUS_KEYS, 'status', status)
export const reasonLabel = (t: TFunction, reason: string) => labelOf(t, REASON_KEYS, 'label', reason)
export const directionLabel = (t: TFunction, direction: string) => labelOf(t, DIRECTION_KEYS, 'label', direction)
export const sourceLabel = (t: TFunction, source: string) => labelOf(t, SOURCE_KEYS, 'label', source)

// ---------------------------------------------------------------- times

const pad = (n: number) => String(n).padStart(2, '0')

// A timestamp is stored in UTC and shown in the viewer's own time zone: "2026-10-14 09:05".
export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function formatDate(iso: string | null | undefined): string {
  return formatDateTime(iso).slice(0, 10)
}

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

// "just now / N minutes ago / N hours ago / N days ago"; empty from 30 days on, so the caller shows the date.
export function relativeTime(t: TFunction, iso: string | null | undefined, now: number = Date.now()): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const diff = now - d.getTime()
  if (diff < MINUTE) return t('recruit.label.justNow')
  if (diff < HOUR) return t('recruit.label.minutesAgo', { count: Math.floor(diff / MINUTE) })
  if (diff < DAY) return t('recruit.label.hoursAgo', { count: Math.floor(diff / HOUR) })
  if (diff < 30 * DAY) return t('recruit.label.daysAgo', { count: Math.floor(diff / DAY) })
  return ''
}

// The list's intake column also counts months: "N months ago" from 30 days on.
export function relativeTimeWithMonths(t: TFunction, iso: string | null | undefined, now: number = Date.now()): string {
  const short = relativeTime(t, iso, now)
  if (short || !iso) return short
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return t('recruit.label.monthsAgo', { count: Math.floor((now - d.getTime()) / (30 * DAY)) })
}

// ---------------------------------------------------------------- salary and score

// The vacancy's salary range in K per month: "15-25K", "≥ 15K", "≤ 25K", or "" when none is set.
export function formatSalaryRange(min: number | null | undefined, max: number | null | undefined): string {
  if (min && max) return `${min}-${max}K`
  if (min) return `≥ ${min}K`
  if (max) return `≤ ${max}K`
  return ''
}

export type ScoreTone = 'success' | 'info' | 'warning' | 'error'

// >= 85 strong, >= 70 good, >= 55 fair, below that weak.
export function scoreTone(score: number): ScoreTone {
  if (score >= 85) return 'success'
  if (score >= 70) return 'info'
  if (score >= 55) return 'warning'
  return 'error'
}

// ---------------------------------------------------------------- reading a response that may not be what was asked for

// A server can be an old build without a route, answer with an error envelope, or send another shape than the page
// was written for. A page never iterates or indexes a body before it has checked it is the shape it expects.
type Envelope = { success?: boolean; data?: unknown } | null | undefined

const dataOf = (res: Envelope): unknown => (res?.success === true ? res.data : undefined)
const pageData = (res: Envelope): { items: unknown[]; total?: unknown } | undefined => {
  const d = dataOf(res) as { items?: unknown; total?: unknown } | null | undefined
  return d && Array.isArray(d.items) ? (d as { items: unknown[]; total?: unknown }) : undefined
}

export type ListKind = 'list' | 'page'

// The rows of a list response, [] when the response is not one.
export function listOf<T>(res: Envelope): T[] {
  const d = dataOf(res)
  return Array.isArray(d) ? (d as T[]) : []
}

// The rows and the total of a paged response, empty when the response is not one.
export function pageOf<T>(res: Envelope): { items: T[]; total: number } {
  const d = pageData(res)
  return d ? { items: d.items as T[], total: typeof d.total === 'number' ? d.total : d.items.length } : { items: [], total: 0 }
}

// True when there is a response but it is not a usable list / page (an error envelope, another shape).
export function isBrokenResponse(res: Envelope | undefined, kind: ListKind): boolean {
  if (res === undefined) return false
  return kind === 'list' ? !Array.isArray(dataOf(res)) : !pageData(res)
}

// The `page` query value for a 0-based grid page, kept inside what the server accepts (1 to 1000000).
export const MAX_PAGE = 1_000_000
export const toApiPage = (pageIndex: number) => (Number.isFinite(pageIndex) ? Math.min(Math.max(Math.trunc(pageIndex) + 1, 1), MAX_PAGE) : 1)

// ---------------------------------------------------------------- server errors

interface ApiErrorBody {
  code?: string
  message?: string
  details?: {
    field?: string
    max?: number
    conflict?: { id: number; name: string; phone: string }
    // RECRUIT_FILE_TYPE_UNSUPPORTED, RECRUIT_FILE_TOO_LARGE, RECRUIT_SETTING_INVALID
    allowed?: string[]
    max_mb?: number
    key?: string
    min?: number
    // RECRUIT_OFFER_LINK_PHONE_MISMATCH, RECRUIT_OFFER_SIGNATURE_TOO_LARGE
    remaining?: number
    max_kb?: number
  } | null
}

export function apiErrorBody(err: unknown): ApiErrorBody | undefined {
  return (err as { response?: { data?: { error?: ApiErrorBody } } })?.response?.data?.error
}

// RECRUIT_NAME_REQUIRED -> nameRequired: the key under recruit.message.* that words that code.
export function messageKey(code: string): string {
  return code
    .replace(/^RECRUIT_/, '')
    .toLowerCase()
    .replace(/_([a-z])/g, (_, c: string) => c.toUpperCase())
}

// What to tell the user about a failed call: the wording of the error's code in the user's language (a number the
// server sends along, such as the tries left, goes into it), else the server's own message, else the caller's generic
// fallback. `scope` 'offer' names a field the way the offer screens do (a "reason" there is not a reserve reason).
export function errorMessage(t: TFunction, err: unknown, fallback: string, scope?: 'offer'): string {
  const body = apiErrorBody(err)
  if (!body?.code) return fallback
  // The shared codes (NOT_FOUND, REQUEST_*) are worded under errors.* like every other module's.
  if (!body.code.startsWith('RECRUIT_')) return apiErrorMessage(err, fallback)
  const field = body.details?.field
  const fieldKeys = scope === 'offer' ? [`recruit.field.offer.${field}`, `recruit.field.${field}`] : [`recruit.field.${field}`]
  const fieldLabel = field ? t(fieldKeys, { defaultValue: field }) : ''
  switch (body.code) {
    case 'RECRUIT_FIELD_INVALID':
      return t('recruit.message.fieldInvalid', { field: fieldLabel, defaultValue: body.message || fallback })
    case 'RECRUIT_FIELD_TOO_LONG':
      return t('recruit.message.fieldTooLong', { field: fieldLabel, max: body.details?.max ?? '' })
    case 'RECRUIT_PHONE_TAKEN': {
      const c = body.details?.conflict
      // Out of the requester's data scope the server names nobody and sends no details: the generic wording.
      return c?.name ? t('recruit.message.phoneTaken', { phone: c.phone, name: c.name, id: c.id }) : t('recruit.message.phoneTakenGeneric')
    }
    case 'RECRUIT_FILE_TYPE_UNSUPPORTED':
      return t('recruit.message.fileTypeUnsupported', { allowed: listJoin(body.details?.allowed ?? []), defaultValue: body.message || fallback })
    case 'RECRUIT_FILE_TOO_LARGE':
      return t('recruit.message.fileTooLarge', { max_mb: body.details?.max_mb ?? '', defaultValue: body.message || fallback })
    case 'RECRUIT_BATCH_TOO_MANY_FILES':
      return t('recruit.message.batchTooManyFiles', { max: body.details?.max ?? '', defaultValue: body.message || fallback })
    case 'RECRUIT_SETTING_INVALID': {
      const key = body.details?.key
      if (typeof key === 'string' && key.startsWith('exam_rec_') && body.details?.min !== undefined && body.details?.max !== undefined) {
        return t('recruit.message.examThresholdOrder', { min: body.details.min, max: body.details.max, defaultValue: body.message || fallback })
      }
      return t('recruit.message.settingInvalid', { key: key ? t([`recruit.intake.settings.label.${key}`, `recruit.exam.settings.label.${key}`], { defaultValue: key }) : '', defaultValue: body.message || fallback })
    }
    default:
      return t(`recruit.message.${messageKey(body.code)}`, { ...body.details, defaultValue: body.message || fallback })
  }
}

export const hasErrorCode = (err: unknown, code: string) => apiErrorBody(err)?.code === code

// ---------------------------------------------------------------- stability Q&A

// The candidate's saved answers lined up with the team's question template: one row per template question
// (an unanswered one gets ''), in the template's order. Without a template the saved rows are kept as they are.
export function alignStabilityQA(
  template: string[],
  saved: { question: string; answer: string }[] | null | undefined,
): { question: string; answer: string }[] {
  const rows = saved ?? []
  if (template.length === 0) return rows
  const answers = new Map<string, string>()
  for (const row of rows) if (row?.question) answers.set(row.question, row.answer || '')
  return template.map((question) => ({ question, answer: answers.get(question) || '' }))
}

// The plain text the "copy" button puts on the clipboard (to paste into a chat or a mail).
export function buildStabilityCopyText(
  t: TFunction,
  c: { name: string; phone: string; project_team_name: string | null; job_title: string | null; expected_salary: string; base_city: string; district_name?: string | null; district_name_en?: string | null },
  qa: { question: string; answer: string }[] | null,
  freeText: string,
): string {
  const lines = [t('recruit.label.copyCandidate', { name: c.name, phone: c.phone })]
  const job = [c.project_team_name, c.job_title].filter(Boolean).join(' · ')
  if (job) lines.push(t('recruit.label.copyJob', { job }))
  if (c.expected_salary) lines.push(t('recruit.label.copySalary', { salary: c.expected_salary }))
  // The Base地 the way the screens word it: the dictionary's name when the candidate has a code (in the language being
  // copied in, which is the one of the screen), else the typed city.
  const baseCity = cityLabel(c.district_name, c.district_name_en, c.base_city)
  if (baseCity) lines.push(t('recruit.label.copyCity', { city: baseCity }))
  lines.push('', t('recruit.label.copyHeading'))
  if (qa) {
    qa.forEach((row, i) => {
      lines.push(`${i + 1}. ${row.question}`)
      lines.push(`   ${t('recruit.label.copyAnswer')}${row.answer.trim() || t('recruit.label.copyUnanswered')}`)
    })
  } else if (freeText.trim()) {
    lines.push(freeText.trim())
  } else {
    lines.push(t('recruit.label.copyNone'))
  }
  return lines.join('\n')
}

// Tags are typed comma separated, with an ASCII or a full-width comma.
export function parseTags(text: string): string[] {
  return text.split(/[,，]/).map((s) => s.trim()).filter(Boolean)
}

// ---------------------------------------------------------------- resume files

// What the intake takes: the text and Word formats and PDF always; the pictures only when an administrator has set a
// vision model (the server answers RECRUIT_FILE_TYPE_UNSUPPORTED otherwise, which the dialogs show).
export const RESUME_ACCEPT = '.pdf,.docx,.doc,.txt,.png,.jpg,.jpeg,.webp'
const RESUME_EXTENSIONS = RESUME_ACCEPT.split(',')

export const isResumeFile = (name: string) => RESUME_EXTENSIONS.some((ext) => name.toLowerCase().endsWith(ext))

// The limits the server enforces (backend resumetext): one file, a batch of files, and the whole batch in bytes.
export const MAX_FILE_BYTES = 20 << 20
export const MAX_BATCH_FILES = 100
export const MAX_BATCH_BYTES = 200 << 20
// A batch above this is slow enough that one of fifty is the advice rims gives.
export const ADVISED_BATCH_FILES = 50

export function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

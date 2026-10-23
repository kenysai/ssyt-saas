import type { TFunction } from 'i18next'
import { poolApi, type PoolCandidate, type PoolEditRequest } from './api'
import { apiErrorBody, isBrokenResponse, pageOf } from './utils'

// "Find from the pool" activates up to this many people at once (one request each, one result each).
export const POOL_ACTIVATE_BATCH_LIMIT = 20

// How many people the dialog asks for in one request: the most the list answers with.
export const POOL_FETCH_PAGE_SIZE = 500

const DAY = 24 * 60 * 60 * 1000

// Whole days a person has been in the pool: 0 on the day they were put there.
export function poolDays(reservedAt: string | null | undefined, now: number = Date.now()): number | null {
  if (!reservedAt) return null
  const at = new Date(reservedAt).getTime()
  if (Number.isNaN(at)) return null
  return Math.max(0, Math.floor((now - at) / DAY))
}

// "saved today" / "saved N days"; empty when the date is unknown.
export function poolAgeLabel(t: TFunction, reservedAt: string | null | undefined, now: number = Date.now()): string {
  const days = poolDays(reservedAt, now)
  if (days == null) return ''
  return days === 0 ? t('recruit.pool.today') : t('recruit.pool.age', { count: days })
}

// ---------------------------------------------------------------- the outcome of one activation

export type ActivationOutcome = 'success' | 'already' | 'outOfScope' | 'closed' | 'failed'

// What became of one person of a bulk activation, told by the error's code (not by its wording): somebody else got them
// first (they are not in the pool any more), they are out of the viewer's reach, or the vacancy stopped hiring.
export function classifyActivation(err: unknown): Exclude<ActivationOutcome, 'success'> {
  const code = apiErrorBody(err)?.code
  if (code === 'RECRUIT_RECOMMEND_NOT_ALLOWED') return 'already'
  if (code === 'RECRUIT_CANDIDATE_NOT_FOUND' || (err as { response?: { status?: number } })?.response?.status === 403) return 'outOfScope'
  if (code === 'RECRUIT_TARGET_JOB_CLOSED') return 'closed'
  return 'failed'
}

// ---------------------------------------------------------------- reading the whole pool

// Every person of the pool the viewer may see, page by page (the list answers with at most 500 at a time). A page that
// is not a page (an error envelope, another shape) fails the whole read, so the dialog shows its error and a retry.
export async function fetchAllPool(): Promise<{ items: PoolCandidate[]; total: number }> {
  const first = await poolApi.list({ light: true, page: 1, page_size: POOL_FETCH_PAGE_SIZE, sort: 'reserved_desc' })
  if (isBrokenResponse(first, 'page')) throw new Error('pool list is not a page')
  const { items, total } = pageOf<PoolCandidate>(first)
  const pages = Math.ceil(total / POOL_FETCH_PAGE_SIZE)
  const rest = await Promise.all(
    Array.from({ length: Math.max(0, pages - 1) }, (_, i) => poolApi.list({ light: true, page: i + 2, page_size: POOL_FETCH_PAGE_SIZE, sort: 'reserved_desc' })),
  )
  for (const page of rest) {
    if (isBrokenResponse(page, 'page')) throw new Error('pool list is not a page')
    items.push(...pageOf<PoolCandidate>(page).items)
  }
  return { items, total }
}

// ---------------------------------------------------------------- editing the reserve fields

export interface PoolFields {
  reason: string
  direction: string
  tags: string[]
  note: string
}

const sameTags = (a: string[], b: string[]) => a.length === b.length && a.every((tag, i) => tag === b[i])

// The body of PUT /candidates/:id/pool: only what differs from what is stored (a field left out stays), and a field
// that was emptied is sent as null (which clears it). Empty when nothing changed.
export function buildPoolEdit(initial: PoolFields, now: PoolFields): PoolEditRequest {
  const out: PoolEditRequest = {}
  const text = (key: 'reason' | 'direction' | 'note') => {
    const a = initial[key].trim()
    const b = now[key].trim()
    if (a !== b) out[key] = b === '' ? null : b
  }
  text('reason')
  text('direction')
  text('note')
  if (!sameTags(initial.tags, now.tags)) out.tags = now.tags.length === 0 ? null : now.tags
  return out
}

// ---------------------------------------------------------------- fixed words of the pool screens

// The degrees the pool page filters by; a resume can carry other words, which are shown as they are.
export const POOL_DEGREES = ['大专', '本科', '硕士', '博士', '其他'] as const

const DEGREE_KEYS: Record<string, string> = { 大专: 'college', 专科: 'college', 本科: 'bachelor', 硕士: 'master', 博士: 'doctor', 其他: 'other' }

export function degreeLabel(t: TFunction, degree: string): string {
  const key = DEGREE_KEYS[degree]
  return key ? t(`recruit.pool.degree.${key}`) : degree
}

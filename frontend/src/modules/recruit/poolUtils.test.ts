import { afterEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import { poolApi, type PoolCandidate } from './api'
import { POOL_FETCH_PAGE_SIZE, buildPoolEdit, classifyActivation, degreeLabel, fetchAllPool, poolAgeLabel, poolDays } from './poolUtils'

const t = i18n.t.bind(i18n)
const apiError = (status: number, code?: string) => Object.assign(new Error('x'), { response: { status, data: { success: false, error: code ? { code, message: 'm' } : undefined } } })

describe('how long a person has been in the pool', () => {
  const now = Date.parse('2026-10-20T12:00:00Z')
  it('counts whole days, and says "today" on the day itself', () => {
    expect(poolDays('2026-10-20T01:00:00Z', now)).toBe(0)
    expect(poolDays('2026-10-19T11:00:00Z', now)).toBe(1)
    expect(poolDays('2026-09-20T12:00:00Z', now)).toBe(30)
    expect(poolAgeLabel(t, '2026-10-20T01:00:00Z', now)).toBe('今天存入')
    expect(poolAgeLabel(t, '2026-10-17T12:00:00Z', now)).toBe('存了 3 天')
  })
  it('is empty for a date that is missing or not a date, and never negative', () => {
    expect(poolAgeLabel(t, null, now)).toBe('')
    expect(poolAgeLabel(t, 'soon', now)).toBe('')
    expect(poolDays('2026-10-21T12:00:00Z', now)).toBe(0)
  })
})

describe('classifyActivation', () => {
  it('tells what became of a person by the error code, not by its wording', () => {
    expect(classifyActivation(apiError(400, 'RECRUIT_RECOMMEND_NOT_ALLOWED'))).toBe('already')
    expect(classifyActivation(apiError(404, 'RECRUIT_CANDIDATE_NOT_FOUND'))).toBe('outOfScope')
    expect(classifyActivation(apiError(403, 'FORBIDDEN'))).toBe('outOfScope')
    expect(classifyActivation(apiError(409, 'RECRUIT_TARGET_JOB_CLOSED'))).toBe('closed')
    expect(classifyActivation(apiError(500, 'INTERNAL_ERROR'))).toBe('failed')
    expect(classifyActivation(apiError(400, 'RECRUIT_SOMETHING_ELSE'))).toBe('failed')
    expect(classifyActivation(new Error('network down'))).toBe('failed')
  })
})

describe('buildPoolEdit', () => {
  const stored = { reason: '薪资未谈拢', direction: '前端', tags: ['React', 'Vue'], note: '不错' }
  it('is empty when nothing changed', () => {
    expect(buildPoolEdit(stored, { ...stored })).toEqual({})
    expect(buildPoolEdit(stored, { ...stored, note: '  不错 ' })).toEqual({}) // a space is not a change
  })
  it('sends only the fields that changed', () => {
    expect(buildPoolEdit(stored, { ...stored, direction: '后端' })).toEqual({ direction: '后端' })
    expect(buildPoolEdit(stored, { ...stored, tags: ['React', 'Vue', 'Go'] })).toEqual({ tags: ['React', 'Vue', 'Go'] })
    expect(buildPoolEdit(stored, { ...stored, reason: '其他', note: '新的' })).toEqual({ reason: '其他', note: '新的' })
  })
  it('sends null for a field that was emptied, so the server clears it', () => {
    expect(buildPoolEdit(stored, { reason: '', direction: '', tags: [], note: '' })).toEqual({ reason: null, direction: null, tags: null, note: null })
  })
  it('does not send a field that was empty and still is', () => {
    const empty = { reason: '', direction: '', tags: [], note: '' }
    expect(buildPoolEdit(empty, { ...empty, direction: '后端' })).toEqual({ direction: '后端' })
  })
  it('reads a changed order of the tags as a change', () => {
    expect(buildPoolEdit(stored, { ...stored, tags: ['Vue', 'React'] })).toEqual({ tags: ['Vue', 'React'] })
  })
})

describe('degreeLabel', () => {
  it('words the degrees of the pool filter and shows another word as it is', () => {
    expect(degreeLabel(t, '本科')).toBe('本科')
    expect(degreeLabel(t, '专科')).toBe('大专')
    expect(degreeLabel(t, 'MBA')).toBe('MBA')
  })
})

describe('fetchAllPool', () => {
  afterEach(() => vi.restoreAllMocks())
  const person = (id: number) => ({ id, name: `p${id}` }) as unknown as PoolCandidate
  const page = (ids: number[], total: number) => ({ success: true, data: { items: ids.map(person), total, page: 1, page_size: POOL_FETCH_PAGE_SIZE } }) as never

  it('reads every page, in order, asking for the light list', async () => {
    const spy = vi.spyOn(poolApi, 'list')
      .mockResolvedValueOnce(page([1, 2], POOL_FETCH_PAGE_SIZE + 1))
      .mockResolvedValueOnce(page([3], POOL_FETCH_PAGE_SIZE + 1))
    const all = await fetchAllPool()
    expect(all.items.map((p) => p.id)).toEqual([1, 2, 3])
    expect(all.total).toBe(POOL_FETCH_PAGE_SIZE + 1)
    expect(spy).toHaveBeenCalledTimes(2)
    expect(spy.mock.calls[0][0]).toMatchObject({ page: 1, page_size: POOL_FETCH_PAGE_SIZE, light: true })
    expect(spy.mock.calls[1][0]).toMatchObject({ page: 2, page_size: POOL_FETCH_PAGE_SIZE, light: true })
  })

  it('is one request for a small pool, and empty for an empty one', async () => {
    const spy = vi.spyOn(poolApi, 'list').mockResolvedValue(page([], 0))
    expect(await fetchAllPool()).toEqual({ items: [], total: 0 })
    expect(spy).toHaveBeenCalledTimes(1)
  })

  it('fails as a whole when a page is not a page, so the dialog shows its error instead of half a pool', async () => {
    vi.spyOn(poolApi, 'list').mockResolvedValueOnce(page([1], POOL_FETCH_PAGE_SIZE + 1)).mockResolvedValueOnce({ success: false } as never)
    await expect(fetchAllPool()).rejects.toThrow()
    vi.spyOn(poolApi, 'list').mockResolvedValue({ success: true, data: { unexpected: true } } as never)
    await expect(fetchAllPool()).rejects.toThrow()
  })
})

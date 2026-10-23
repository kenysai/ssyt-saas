import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import * as sse from '@/api/sse'
import { readBlobError, recruitReportApi, streamInsight } from './api'

afterEach(() => vi.restoreAllMocks())

const get = () => vi.spyOn(apiClient, 'get').mockResolvedValue({ success: true, data: {} } as never)
const callOf = (spy: ReturnType<typeof get>) => {
  const [url, config] = spy.mock.calls[0] as [string, { params: Record<string, unknown>; responseType?: string }]
  return { url, ...config }
}

describe('recruitReportApi', () => {
  it('leaves out every parameter that is empty, so "no date" is not sent as an empty one', async () => {
    const spy = get()
    await recruitReportApi.overview({ date_from: '', date_to: '2026-06-30' })
    expect(callOf(spy)).toMatchObject({ url: '/api/reports/recruitment/overview', params: { date_to: '2026-06-30' } })
    expect(callOf(spy).params).not.toHaveProperty('date_from')
  })

  it('adds fresh=1 only when the refresh button asked for it', async () => {
    const spy = get()
    await recruitReportApi.daily('2026-06-01')
    await recruitReportApi.daily('2026-06-01', true)
    expect((spy.mock.calls[0][1] as { params: object }).params).toEqual({ day: '2026-06-01' })
    expect((spy.mock.calls[1][1] as { params: object }).params).toEqual({ day: '2026-06-01', fresh: 1 })
  })

  it('sends the week, the month and the efficiency window under the names the server reads', async () => {
    const spy = get()
    await recruitReportApi.weekly('2026-06-01')
    await recruitReportApi.monthly('2026-06')
    await recruitReportApi.hrPerformance({ days: 30, stale_days: 14 })
    expect(spy.mock.calls.map((c) => [c[0], (c[1] as { params: object }).params])).toEqual([
      ['/api/reports/recruitment/weekly', { week_start: '2026-06-01' }],
      ['/api/reports/recruitment/monthly', { month: '2026-06' }],
      ['/api/reports/recruitment/hr-performance', { days: 30, stale_days: 14 }],
    ])
  })

  it('keeps a false loss flag when it asks for the list behind a funnel bar', async () => {
    const spy = get()
    await recruitReportApi.funnelCandidates({ stage: 'offer', loss: false, date_from: '2026-06-01', date_to: '2026-06-07', page: 2, page_size: 20 })
    expect(callOf(spy).params).toEqual({ stage: 'offer', loss: false, date_from: '2026-06-01', date_to: '2026-06-07', page: 2, page_size: 20 })
  })

  it('asks the analysis blocks by window and grouping, and the jobs by status, team and stale days', async () => {
    const spy = get()
    await recruitReportApi.timeToHire({ date_from: '2026-06-01', date_to: '2026-06-30', group_by: 'job' })
    await recruitReportApi.jobs({ date_from: '2026-06-01', date_to: '2026-06-30', status: '招聘中', project_team_id: undefined, stale_days: 14 })
    expect(spy.mock.calls.map((c) => [c[0], (c[1] as { params: object }).params])).toEqual([
      ['/api/reports/recruitment/time-to-hire', { date_from: '2026-06-01', date_to: '2026-06-30', group_by: 'job' }],
      ['/api/reports/recruitment/jobs', { date_from: '2026-06-01', date_to: '2026-06-30', status: '招聘中', stale_days: 14 }],
    ])
  })

  it('asks for the history of one period', async () => {
    const spy = get()
    await recruitReportApi.insightHistory({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', lang: 'en' })
    expect(callOf(spy)).toMatchObject({ url: '/api/reports/recruitment/ai-summary/history', params: { period: 'weekly', start: '2026-06-01', end: '2026-06-07', lang: 'en' } })
  })

  it('exports a tab as a blob of the type and format asked, with the parameters of the tab', async () => {
    const blob = new Blob(['x'])
    const spy = vi.spyOn(apiClient, 'get').mockResolvedValue(blob as never)
    const out = await recruitReportApi.export('weekly', 'csv', { week_start: '2026-06-01' })
    const c = callOf(spy)
    expect(out).toBe(blob)
    expect(c).toMatchObject({ url: '/api/reports/recruitment/export', responseType: 'blob', params: { type: 'weekly', format: 'csv', week_start: '2026-06-01' } })
  })

  it('reads a refused export back into the usual error body, so its code can be worded', async () => {
    const body = JSON.stringify({ success: false, error: { code: 'REPORT_RECRUIT_RANGE_ORDER' } })
    const err = Object.assign(new Error('x'), { response: { status: 400, data: new Blob([body]) } })
    vi.spyOn(apiClient, 'get').mockRejectedValue(err)
    await expect(recruitReportApi.export('overview', 'xlsx', {})).rejects.toMatchObject({ response: { data: { error: { code: 'REPORT_RECRUIT_RANGE_ORDER' } } } })
  })
})

describe('readBlobError', () => {
  it('returns an error that has no blob body as it was', async () => {
    const plain = new Error('network')
    expect(await readBlobError(plain)).toBe(plain)
    const json = Object.assign(new Error('x'), { response: { data: { error: { code: 'A' } } } })
    expect(await readBlobError(json)).toBe(json)
  })

  it('leaves no body at all when the blob is not JSON', async () => {
    const err = Object.assign(new Error('x'), { response: { data: new Blob(['<html>']) } })
    const out = (await readBlobError(err)) as { response: { data: unknown } }
    expect(out.response.data).toBeUndefined()
  })
})

describe('streamInsight', () => {
  it('posts to the path nginx lets stream, with the period, the days and force', async () => {
    const post = vi.spyOn(sse, 'postSSE').mockResolvedValue()
    const signal = new AbortController().signal
    const onEvent = vi.fn()
    await streamInsight({ period: 'monthly', start: '2026-06-01', end: '2026-06-30', force: true, lang: 'en' }, onEvent, signal)
    expect(post).toHaveBeenCalledWith('/api/reports/recruitment-funnel/ai-summary-stream', { period: 'monthly', start: '2026-06-01', end: '2026-06-30', force: true, lang: 'en' }, expect.any(Function), signal)
  })

  it('hands each frame on as the event it is', async () => {
    vi.spyOn(sse, 'postSSE').mockImplementation(async (_p, _b, on) => {
      on({ stage: 'delta', text: '你好' })
    })
    const onEvent = vi.fn()
    await streamInsight({ period: 'weekly', start: 'a', end: 'b', force: false, lang: 'zh' }, onEvent, new AbortController().signal)
    expect(onEvent).toHaveBeenCalledWith({ stage: 'delta', text: '你好' })
  })
})

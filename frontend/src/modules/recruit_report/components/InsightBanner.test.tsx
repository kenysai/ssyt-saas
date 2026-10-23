import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import * as sse from '@/api/sse'
import i18n from 'i18next'
import { renderWithProviders } from '@/test/render'
import { recruitReportApi, type InsightEvent } from '../api'
import { apiError, ok, version } from '../testData'
import { InsightBanner } from './InsightBanner'

const done = (over: Partial<Extract<InsightEvent, { stage: 'done' }>> = {}): InsightEvent => ({
  stage: 'done', used_ai: true, cache_hit: false, source: 'generated', version: 1, generated_at: '2026-06-01T08:00:00Z', numbers_unverified: [], ...over,
})

// A run of the stream the test steps through: `send` delivers a frame, `end` closes the stream like a server that is done.
function controlledStream() {
  const handle: { send: (e: InsightEvent) => void; end: () => void; fail: (e: unknown) => void; signal?: AbortSignal; bodies: object[] } = {
    send: () => undefined, end: () => undefined, fail: () => undefined, bodies: [],
  }
  vi.spyOn(sse, 'postSSE').mockImplementation((_path, body, onEvent, signal) => {
    handle.bodies.push(body as object)
    handle.signal = signal
    return new Promise<void>((resolve, reject) => {
      handle.send = (e) => onEvent(e as never)
      handle.end = resolve
      handle.fail = reject
    })
  })
  return handle
}

const history = vi.fn()
beforeEach(() => {
  history.mockResolvedValue(ok({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', items: [] }))
  vi.spyOn(recruitReportApi, 'insightHistory').mockImplementation(history)
})
afterEach(() => { vi.restoreAllMocks(); history.mockReset() })

const banner = (start = '2026-06-01', end = '2026-06-07') => <InsightBanner period="weekly" start={start} end={end} />

describe('InsightBanner', () => {
  it('asks for the insight and its history in the language of the screen, and starts over when the language changes', async () => {
    const stream = controlledStream()
    const view = renderWithProviders(banner())
    await waitFor(() => expect(history).toHaveBeenLastCalledWith({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', lang: 'zh' }))
    try {
      await act(() => i18n.changeLanguage('en'))
      await waitFor(() => expect(history).toHaveBeenLastCalledWith({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', lang: 'en' }))
      await userEvent.click(screen.getByRole('button', { name: /AI|生成/ }))
      expect(stream.bodies[0]).toEqual({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', force: false, lang: 'en' })
      act(() => stream.send({ stage: 'delta', text: 'This week: 30 resumes came in.' }))
      expect(screen.getByTestId('insight-text')).toHaveTextContent('This week: 30 resumes came in.')
      // the text on the screen is in the old language once the language changes: the banner goes back to idle
      await act(() => i18n.changeLanguage('zh'))
      await waitFor(() => expect(screen.queryByTestId('insight-text')).not.toBeInTheDocument())
      expect(stream.signal?.aborted).toBe(true)
    } finally {
      await i18n.changeLanguage('zh')
      view.unmount()
    }
  })

  it('starts idle: says what the insight will do for the period, offers to generate it, and has no history to open yet', async () => {
    renderWithProviders(banner())
    expect(screen.getByText('AI 招聘洞察')).toBeInTheDocument()
    expect(screen.getByText(/本周招聘指标已就绪/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '生成 AI 洞察' })).toBeEnabled()
    await waitFor(() => expect(history).toHaveBeenCalled())
    expect(screen.getByRole('button', { name: '历史版本' })).toBeDisabled()
  })

  it('writes the text as it arrives, then shows where it came from, the version and the time, and offers to generate it again', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    expect(stream.bodies[0]).toEqual({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', force: false, lang: 'zh' })
    expect(screen.getByRole('button', { name: '生成中...' })).toBeDisabled()

    act(() => stream.send({ stage: 'calling', model: 'm' }))
    expect(screen.getByText('正在请求 AI…')).toBeInTheDocument()
    act(() => stream.send({ stage: 'delta', text: '本周入库 30 份，' }))
    act(() => stream.send({ stage: 'delta', text: '面试通过率偏低。' }))
    expect(screen.getByTestId('insight-text')).toHaveTextContent('本周入库 30 份，面试通过率偏低。')

    act(() => stream.send(done({ version: 3 })))
    act(() => stream.end())
    expect(await screen.findByText('AI 生成')).toBeInTheDocument()
    expect(screen.getByText('版本 3')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重新生成' })).toBeEnabled()
    // the versions kept for the period are asked for again, to include this one
    await waitFor(() => expect(history.mock.calls.length).toBeGreaterThan(1))
  })

  it('asks for a new version (force) when it is generated again', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send(done()))
    act(() => stream.end())
    await userEvent.click(await screen.findByRole('button', { name: '重新生成' }))
    expect(stream.bodies.map((b) => (b as { force: boolean }).force)).toEqual([false, true])
  })

  it('says the text came from the data that was already summarised, when the server reused a version', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send({ stage: 'delta', text: '已有的洞察' }))
    act(() => stream.send(done({ source: 'cache', cache_hit: true })))
    act(() => stream.end())
    expect(await screen.findByText('数据没有变化，沿用已生成的版本')).toBeInTheDocument()
  })

  it('labels a summary the code wrote (no AI) as such, and warns about numbers that could not be checked', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send({ stage: 'delta', text: '本地写的摘要' }))
    act(() => stream.send(done({ used_ai: false, source: 'local_fallback', numbers_unverified: ['99', '120'] })))
    act(() => stream.end())
    expect(await screen.findByText('本地摘要')).toBeInTheDocument()
    expect(screen.getByText(/这些数字没能在报表数据里核对到：99、120/)).toBeInTheDocument()
  })

  it('drops the text of a failed call and shows the local summary that follows it, saying why in the words of the code', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send({ stage: 'delta', text: '写到一半的话' }))
    act(() => stream.send({ stage: 'error', code: 'REPORT_RECRUIT_INSIGHT_AI_FAILED', fatal: false }))
    expect(screen.getByText('AI 暂时无法生成洞察，已显示本地摘要')).toBeInTheDocument()
    expect(screen.queryByText(/写到一半的话/)).not.toBeInTheDocument()
    act(() => stream.send({ stage: 'delta', text: '本地摘要的正文' }))
    act(() => stream.send(done({ used_ai: false, source: 'local_fallback' })))
    act(() => stream.end())
    expect(await screen.findByText('本地摘要的正文')).toBeInTheDocument()
    expect(screen.getByText('AI 暂时无法生成洞察，已显示本地摘要')).toBeInTheDocument()
  })

  it('ends in an error, worded from its code, when the stream says it cannot go on, and offers a retry', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send({ stage: 'error', code: 'REPORT_RECRUIT_INSIGHT_BUSY', fatal: true }))
    act(() => stream.end())
    expect(await screen.findByText('洞察正在生成，请稍后重试')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeEnabled()
  })

  it('never shows a stream that closed without an end frame as a success', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send({ stage: 'delta', text: '半截' }))
    act(() => stream.end())
    expect(await screen.findByText('洞察生成被中断，请重试')).toBeInTheDocument()
    expect(screen.queryByText('AI 生成')).not.toBeInTheDocument()
  })

  it('shows the wording of the code of a request the server refused before the stream (the cool-down)', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.fail(Object.assign(new sse.SSEHttpError(429, { success: false, error: { code: 'REPORT_RECRUIT_INSIGHT_COOLDOWN' } }))))
    expect(await screen.findByText('刚刚已经生成过，请一分钟后再重新生成')).toBeInTheDocument()
  })

  it('asks for a new version again, not for the old one, when it retries a run that asked for a new version and was refused', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send(done()))
    act(() => stream.end())
    await userEvent.click(await screen.findByRole('button', { name: '重新生成' }))
    act(() => stream.fail(new sse.SSEHttpError(429, { success: false, error: { code: 'REPORT_RECRUIT_INSIGHT_COOLDOWN' } })))
    await userEvent.click(await screen.findByRole('button', { name: '重试' }))
    expect(stream.bodies.map((b) => (b as { force: boolean }).force)).toEqual([false, true, true])
  })

  it('retries a first run that failed as a first run', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.fail(new TypeError('Failed to fetch')))
    await userEvent.click(await screen.findByRole('button', { name: '重试' }))
    expect(stream.bodies.map((b) => (b as { force: boolean }).force)).toEqual([false, false])
  })

  it('does not show a network failure as the text of the error, only the plain failure sentence', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.fail(new TypeError('Failed to fetch')))
    expect(await screen.findByText('洞察生成失败，请重试')).toBeInTheDocument()
    expect(screen.queryByText(/Failed to fetch/)).not.toBeInTheDocument()
  })

  it('stops the run and goes back to idle when the period changes, so the text of one week is never shown under another', async () => {
    const stream = controlledStream()
    function Harness() {
      const [next, setNext] = useState(false)
      return (
        <>
          <button onClick={() => setNext(true)}>下一周</button>
          {next ? banner('2026-06-08', '2026-06-14') : banner()}
        </>
      )
    }
    renderWithProviders(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.send({ stage: 'delta', text: '上一周的洞察' }))
    expect(screen.getByText(/上一周的洞察/)).toBeInTheDocument()
    expect(stream.signal?.aborted).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: '下一周' }))
    expect(stream.signal?.aborted).toBe(true)
    expect(screen.queryByText(/上一周的洞察/)).not.toBeInTheDocument()
    expect(screen.getByText(/本周招聘指标已就绪/)).toBeInTheDocument()
    expect(screen.getByText(/2026-06-08 → 2026-06-14/)).toBeInTheDocument()
  })
})

describe('InsightBanner for a user whose scope is not "all"', () => {
  it('says the insight is not open to them and shows no button, since the server refuses the history', async () => {
    history.mockRejectedValue(apiError(403, 'REPORT_RECRUIT_INSIGHT_SCOPE'))
    renderWithProviders(banner())
    expect(await screen.findByText('AI 洞察仅对可查看全部招聘数据的账号开放')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '生成 AI 洞察' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '历史版本' })).not.toBeInTheDocument()
  })

  it('says the same when it is the stream that is refused', async () => {
    const stream = controlledStream()
    renderWithProviders(banner())
    await userEvent.click(screen.getByRole('button', { name: '生成 AI 洞察' }))
    act(() => stream.fail(new sse.SSEHttpError(403, { success: false, error: { code: 'REPORT_RECRUIT_INSIGHT_SCOPE' } })))
    expect(await screen.findByText('AI 洞察仅对可查看全部招聘数据的账号开放')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '生成 AI 洞察' })).not.toBeInTheDocument()
  })
})

describe('InsightBanner history', () => {
  it('opens the versions kept for the period once there are some', async () => {
    history.mockResolvedValue(ok({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', items: [version(2, { is_current: true }), version(1)] }))
    renderWithProviders(banner())
    const open = await screen.findByRole('button', { name: '历史版本' })
    await waitFor(() => expect(open).toBeEnabled())
    await userEvent.click(open)
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '版本 2' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '版本 1' })).toBeInTheDocument()
  })
})

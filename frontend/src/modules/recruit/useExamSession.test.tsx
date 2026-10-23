import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, renderHook, waitFor } from '@testing-library/react'
import { examPublicApi, type ExamLinkMeta, type ExamStarted } from './examApi'
import { useExamSession } from './useExamSession'

const TOKEN = 'T'.repeat(43)
const NOW = new Date('2026-10-23T10:00:00Z').toISOString()
const ok = <T,>(data: T) => ({ success: true as const, data })
const meta: ExamLinkMeta = { state: 'ready', candidate_name: '张三', time_limit_seconds: 0, server_time: NOW }
const started: ExamStarted = { questions: [{ id: 1, type: 'single_choice', dimension: '基础知识', question: 'q', options: ['A. 甲', 'B. 乙'], score: 10 }], answers: {}, save_seq: 0, deadline_at: null, server_time: NOW }

beforeEach(() => {
  sessionStorage.clear()
  vi.spyOn(examPublicApi, 'view').mockResolvedValue(ok(meta))
  vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started))
})
afterEach(() => vi.restoreAllMocks())

const running = async () => {
  const hook = renderHook(() => useExamSession(TOKEN))
  await waitFor(() => expect(hook.result.current.phase).toBe('intro'))
  await act(async () => { await hook.result.current.start() })
  await waitFor(() => expect(hook.result.current.phase).toBe('running'))
  return hook
}

describe('useExamSession', () => {
  it('hands in once however many times the hand-in is asked for before the first answer comes back (a double click, the timer and a click together)', async () => {
    let finish: (v: unknown) => void = () => undefined
    const submit = vi.spyOn(examPublicApi, 'submit').mockImplementation(() => new Promise((resolve) => { finish = resolve }) as never)
    const { result } = await running()
    act(() => {
      void result.current.submit(false)
      void result.current.submit(true)
      void result.current.submit(false)
    })
    expect(submit).toHaveBeenCalledTimes(1)
    await act(async () => { finish(ok({ ok: true, message: '' })) })
    await waitFor(() => expect(result.current.phase).toBe('submitted'))
    expect(submit).toHaveBeenCalledTimes(1)
  })

  it('does not hand in again once it is over', async () => {
    const submit = vi.spyOn(examPublicApi, 'submit').mockResolvedValue(ok({ ok: true, message: '' }))
    const { result } = await running()
    await act(async () => { await result.current.submit(false) })
    await act(async () => { await result.current.submit(false) })
    expect(submit).toHaveBeenCalledTimes(1)
  })

  it('does not start twice when start is asked for twice', async () => {
    const hook = renderHook(() => useExamSession(TOKEN))
    await waitFor(() => expect(hook.result.current.phase).toBe('intro'))
    await act(async () => { await Promise.all([hook.result.current.start(), hook.result.current.start()]) })
    expect(examPublicApi.start).toHaveBeenCalledTimes(1)
  })

  it('has no save in flight after the page is left', async () => {
    const save = vi.spyOn(examPublicApi, 'save').mockResolvedValue(ok({ accepted: true, saved_at: NOW, deadline_at: null }))
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      const { result, unmount } = await running()
      act(() => result.current.setAnswer(1, 'A'))
      unmount()
      await act(async () => { await vi.advanceTimersByTimeAsync(60_000) })
      expect(save).not.toHaveBeenCalled()
    } finally {
      vi.useRealTimers()
    }
  })
})

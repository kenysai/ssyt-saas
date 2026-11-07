import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { examPublicApi, type ExamLinkMeta, type ExamPublicQuestion, type ExamStarted } from '../../examApi'
import { AUTOSAVE_MS } from '../../examUtils'
import { SUBMIT_RETRY_MS } from '../../useExamSession'
import { ExamPage } from './ExamPage'

const TOKEN = 'T'.repeat(43)
const NOW = new Date('2026-10-23T10:00:00Z')
const ok = <T,>(data: T) => ({ success: true as const, data })
const refused = (status: number, code?: string, details?: unknown) => Promise.reject({ response: { status, data: { error: { code, message: 'server words', details } } } })

const questions: ExamPublicQuestion[] = [
  { id: 1, type: 'single_choice', dimension: '基础知识', question: '单选：哪个对？', options: ['A. 甲', 'B. 乙'], score: 20 },
  { id: 2, type: 'multiple_choice', dimension: '岗位核心技能', question: '多选：哪些对？', options: ['A. 甲', 'B. 乙', 'C. 丙'], score: 20 },
  { id: 3, type: 'short_answer', dimension: '简历真实性核验', question: '简答：说说你的做法。', score: 30 },
  { id: 4, type: 'code', dimension: '解决问题能力', question: '代码：找出 bug。', language: 'python', score: 30 },
]
const meta = (over: Partial<ExamLinkMeta> = {}): ExamLinkMeta => ({
  state: 'ready', candidate_name: '张三', job_title: '后端工程师', difficulty: '中级', question_count: 4, total_score: 100, time_limit_seconds: 3600, server_time: NOW.toISOString(), ...over,
})
const started = (over: Partial<ExamStarted> = {}): ExamStarted => ({
  questions, answers: {}, save_seq: 0, deadline_at: new Date(NOW.getTime() + 3600_000).toISOString(), server_time: NOW.toISOString(), ...over,
})

const open = () => renderWithProviders(<Routes><Route path="/public/exam/:token" element={<ExamPage />} /></Routes>, { route: `/public/exam/${TOKEN}` })

let requestFullscreen: ReturnType<typeof vi.fn>
beforeEach(() => {
  sessionStorage.clear()
  requestFullscreen = vi.fn().mockResolvedValue(undefined)
  Object.defineProperty(document.documentElement, 'requestFullscreen', { value: requestFullscreen, configurable: true })
  vi.spyOn(examPublicApi, 'view').mockResolvedValue(ok(meta()))
})
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
  Object.defineProperty(document, 'hidden', { value: false, configurable: true })
})

// Starts the exam: the intro, the click on "start", the questions.
const begin = async (api: Partial<{ start: ExamStarted }> = {}) => {
  const start = vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(api.start ?? started()))
  open()
  await userEvent.click(await screen.findByRole('button', { name: '开始作答' }))
  await screen.findAllByTestId('exam-question')
  return start
}

describe('ExamPage: what is shown before the exam starts', () => {
  it('says what the exam is without showing a single question, and starts nothing', async () => {
    const start = vi.spyOn(examPublicApi, 'start')
    open()
    expect(await screen.findByText('张三，您好')).toBeInTheDocument()
    expect(screen.getByText('应聘岗位：后端工程师')).toBeInTheDocument()
    expect(screen.getByText('· 共 4 题，满分 100 分，难度 中级。')).toBeInTheDocument()
    expect(screen.getByText('· 限时 60 分钟，超时自动交卷。')).toBeInTheDocument()
    expect(screen.getByText(/作答全程将进入全屏并记录切屏、粘贴等行为/)).toBeInTheDocument()
    expect(screen.getByText(/由 AI 辅助评分，并由 HR 复核/)).toBeInTheDocument()
    expect(screen.queryByTestId('exam-question')).not.toBeInTheDocument()
    expect(screen.queryByText(/单选：哪个对/)).not.toBeInTheDocument()
    expect(start).not.toHaveBeenCalled()
    expect(examPublicApi.view).toHaveBeenCalledWith(TOKEN)
  })

  it('says an exam with no time limit has none', async () => {
    vi.spyOn(examPublicApi, 'view').mockResolvedValue(ok(meta({ time_limit_seconds: 0 })))
    open()
    expect(await screen.findByText('· 本次笔试不限时。')).toBeInTheDocument()
  })

  it('is no app: no menu, no login, and it tells the browser not to send the address on or to index it', async () => {
    const { baseElement } = open()
    await screen.findByText('张三，您好')
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument()
    expect(document.head.querySelector('meta[name="referrer"]')).toHaveAttribute('content', 'no-referrer')
    expect(document.head.querySelector('meta[name="robots"]')).toHaveAttribute('content', 'noindex')
    expect(baseElement.textContent).not.toContain('登录')
  })

  it('takes its meta tags out again when the page is left', async () => {
    const { unmount } = open()
    await screen.findByText('张三，您好')
    unmount()
    expect(document.head.querySelector('meta[name="referrer"]')).toBeNull()
    expect(document.head.querySelector('meta[name="robots"]')).toBeNull()
  })

  it('offers to continue for a candidate who already started, and says the clock was not reset', async () => {
    vi.spyOn(examPublicApi, 'view').mockResolvedValue(ok(meta({ state: 'in_progress', deadline_at: new Date(NOW.getTime() + 600_000).toISOString() })))
    open()
    expect(await screen.findByRole('button', { name: '继续作答' })).toBeInTheDocument()
    expect(screen.getByText(/计时没有重置/)).toBeInTheDocument()
  })
})

describe('ExamPage: the ends the link can be in', () => {
  const ends: [string, () => Promise<never>, string, string][] = [
    ['an unknown link', () => refused(404, 'RECRUIT_EXAM_LINK_INVALID') as never, '链接无效', '该笔试链接不存在'],
    ['an expired link', () => refused(410, 'RECRUIT_EXAM_LINK_EXPIRED') as never, '链接已过期', '请联系 HR 重新生成'],
  ]
  for (const [name, reject, title, text] of ends) {
    it(`shows ${name} as such, with no questions and no way on`, async () => {
      vi.spyOn(examPublicApi, 'view').mockImplementation(reject)
      open()
      expect(await screen.findByText(title)).toBeInTheDocument()
      expect(screen.getByText(new RegExp(text))).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: '开始作答' })).not.toBeInTheDocument()
    })
  }

  it('shows an exam that was handed in as handed in', async () => {
    vi.spyOn(examPublicApi, 'view').mockResolvedValue(ok({ state: 'submitted', submitted_at: NOW.toISOString(), time_limit_seconds: 0, server_time: NOW.toISOString() }))
    open()
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
    expect(screen.getByText(/HR 将尽快查看您的笔试结果/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '开始作答' })).not.toBeInTheDocument()
  })

  it('shows a failure with a retry when the page cannot be loaded, and loads when it is tried again', async () => {
    const view = vi.spyOn(examPublicApi, 'view').mockRejectedValueOnce(new Error('Network Error'))
    open()
    expect(await screen.findByText('加载失败')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('张三，您好')).toBeInTheDocument()
    expect(view).toHaveBeenCalledTimes(2)
  })

  it('tries again by itself when the connection is back', async () => {
    vi.spyOn(examPublicApi, 'view').mockRejectedValueOnce(new Error('Network Error'))
    open()
    await screen.findByText('加载失败')
    act(() => { window.dispatchEvent(new Event('online')) })
    expect(await screen.findByText('张三，您好')).toBeInTheDocument()
  })
})

describe('ExamPage: starting', () => {
  it('starts the clock on the click, asks for full screen, and shows the questions', async () => {
    const start = await begin()
    expect(start).toHaveBeenCalledWith(TOKEN)
    expect(requestFullscreen).toHaveBeenCalled()
    expect(screen.getAllByTestId('exam-question')).toHaveLength(4)
    expect(screen.getByText(/单选：哪个对/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '交卷' })).toBeInTheDocument()
  })

  it('goes on when the candidate refuses full screen', async () => {
    requestFullscreen.mockRejectedValue(new Error('refused'))
    await begin()
    expect(screen.getAllByTestId('exam-question')).toHaveLength(4)
  })

  it('shows what was saved before, for a candidate who comes back', async () => {
    await begin({ start: started({ answers: { 1: 'B', 3: '上次写的' }, save_seq: 3 }) })
    expect(screen.getByRole('radio', { name: 'B. 乙' })).toBeChecked()
    expect(screen.getByDisplayValue('上次写的')).toBeInTheDocument()
  })

  it('keeps the intro and says so when the start did not get through, and starts when tried again', async () => {
    const start = vi.spyOn(examPublicApi, 'start').mockRejectedValueOnce(new Error('Network Error')).mockResolvedValue(ok(started()))
    open()
    await userEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    expect(await screen.findByText('无法开始，请检查网络后重试')).toBeInTheDocument()
    expect(screen.queryByTestId('exam-question')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '开始作答' }))
    expect(await screen.findAllByTestId('exam-question')).toHaveLength(4)
    expect(start).toHaveBeenCalledTimes(2)
  })

  it('asks to try later when there are too many requests', async () => {
    vi.spyOn(examPublicApi, 'start').mockImplementation(() => refused(429, 'TOO_MANY_REQUESTS') as never)
    open()
    await userEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    expect(await screen.findByText('请求太频繁，请稍后重试')).toBeInTheDocument()
  })

  it('shows the end the server says the exam is in: handed in, time up, expired', async () => {
    for (const [code, status, title] of [['RECRUIT_EXAM_ALREADY_SUBMITTED', 409, '已交卷'], ['RECRUIT_EXAM_TIME_UP', 409, '时间到'], ['RECRUIT_EXAM_LINK_EXPIRED', 410, '链接已过期']] as const) {
      vi.spyOn(examPublicApi, 'start').mockImplementation(() => refused(status, code) as never)
      const { unmount } = open()
      await userEvent.click(await screen.findByRole('button', { name: '开始作答' }))
      expect(await screen.findByText(title)).toBeInTheDocument()
      unmount()
    }
  })
})

describe('ExamPage: the clock', () => {
  const clock = () => screen.getByTestId('exam-countdown')

  it('counts down to the server deadline, by the server clock when the browser clock is wrong', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    // the server says it is 2 minutes later than this browser thinks: 58 minutes are left, not 60
    const serverNow = new Date(NOW.getTime() + 120_000)
    vi.spyOn(examPublicApi, 'view').mockResolvedValue(ok(meta({ server_time: serverNow.toISOString() })))
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started({ server_time: serverNow.toISOString(), deadline_at: new Date(NOW.getTime() + 3600_000).toISOString() })))
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    expect(clock()).toHaveTextContent('58:00')
    await act(async () => { await vi.advanceTimersByTimeAsync(5_000) })
    expect(clock()).toHaveTextContent('57:55')
  })

  it('turns red in the last minute', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started({ deadline_at: new Date(NOW.getTime() + 61_000).toISOString() })))
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    expect(clock()).not.toHaveStyle({ color: 'rgb(211, 47, 47)' })
    const before = getComputedStyle(clock()).color
    await act(async () => { await vi.advanceTimersByTimeAsync(2_000) })
    expect(getComputedStyle(clock()).color).not.toBe(before)
  })

  it('has no countdown for an exam with no time limit', async () => {
    vi.spyOn(examPublicApi, 'view').mockResolvedValue(ok(meta({ time_limit_seconds: 0 })))
    await begin({ start: started({ deadline_at: '2099-01-01T00:00:00Z' }) })
    expect(screen.queryByTestId('exam-countdown')).not.toBeInTheDocument()
  })

  it('hands the exam in by itself when the time reaches 0, marked as automatic, with what was written', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started({ deadline_at: new Date(NOW.getTime() + 3_000).toISOString() })))
    const submit = vi.spyOn(examPublicApi, 'submit').mockResolvedValue(ok({ ok: true, message: '' }))
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await act(async () => { await vi.advanceTimersByTimeAsync(3_500) })
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1))
    expect(submit.mock.calls[0][1]).toMatchObject({ answers: { 1: 'A' }, auto_submitted: true })
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
  })

  it('tries again every 10 seconds while the connection is down when the time is up', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started({ deadline_at: new Date(NOW.getTime() + 2_000).toISOString() })))
    const submit = vi.spyOn(examPublicApi, 'submit').mockRejectedValueOnce(new Error('Network Error')).mockResolvedValue(ok({ ok: true, message: '' }))
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    await act(async () => { await vi.advanceTimersByTimeAsync(2_500) })
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1))
    expect(await screen.findByText('交卷失败，请检查网络后重试')).toBeInTheDocument()
    await act(async () => { await vi.advanceTimersByTimeAsync(5_000) })
    expect(submit).toHaveBeenCalledTimes(1) // not before the pause is over
    await act(async () => { await vi.advanceTimersByTimeAsync(SUBMIT_RETRY_MS) })
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(2))
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
  })

  it('shows "time is up" when the server says the time ran out before the hand-in got there', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started({ deadline_at: new Date(NOW.getTime() + 2_000).toISOString() })))
    vi.spyOn(examPublicApi, 'submit').mockImplementation(() => refused(409, 'RECRUIT_EXAM_TIME_UP') as never)
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    await act(async () => { await vi.advanceTimersByTimeAsync(2_500) })
    expect(await screen.findByText('时间到')).toBeInTheDocument()
    expect(screen.getByText(/系统已按最后保存的答案交卷/)).toBeInTheDocument()
  })
})

describe('ExamPage: saving what is written', () => {
  const fake = async (save = vi.fn().mockResolvedValue(ok({ accepted: true, saved_at: NOW.toISOString(), deadline_at: null }))) => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    vi.spyOn(examPublicApi, 'save').mockImplementation(save)
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started()))
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    return save
  }
  const tick = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms) })

  it('saves every 15 seconds when something changed, with a number that goes up, and shows when', async () => {
    const save = await fake()
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await tick(AUTOSAVE_MS)
    expect(save).toHaveBeenCalledTimes(1)
    expect(save.mock.calls[0][0]).toBe(TOKEN)
    expect(save.mock.calls[0][1]).toMatchObject({ answers: { 1: 'A' }, seq: 1, switch_count: 0, paste_count: 0, fullscreen_exits: 0 })
    expect(await screen.findByTestId('exam-save-state')).toHaveTextContent(/已保存 \d\d:\d\d/)
    fireEvent.change(screen.getByPlaceholderText('请输入您的回答'), { target: { value: '我的做法' } })
    await tick(AUTOSAVE_MS)
    expect(save).toHaveBeenCalledTimes(2)
    expect(save.mock.calls[1][1]).toMatchObject({ answers: { 1: 'A', 3: '我的做法' }, seq: 2 })
  })

  it('saves nothing when nothing changed', async () => {
    const save = await fake()
    await tick(AUTOSAVE_MS * 3)
    expect(save).not.toHaveBeenCalled()
  })

  it('does not send a question that has no answer', async () => {
    const save = await fake()
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    fireEvent.change(screen.getByPlaceholderText('请输入您的回答'), { target: { value: '  ' } })
    await tick(AUTOSAVE_MS)
    expect(save.mock.calls[0][1].answers).toEqual({ 1: 'A' })
  })

  it('does not interrupt the candidate when a save fails: it says so quietly and sends the same answers again', async () => {
    const save = vi.fn().mockRejectedValueOnce(new Error('Network Error')).mockResolvedValue(ok({ accepted: true, saved_at: NOW.toISOString(), deadline_at: null }))
    await fake(save)
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await tick(AUTOSAVE_MS)
    expect(await screen.findByTestId('exam-save-state')).toHaveTextContent('保存失败，将重试')
    expect(screen.getAllByTestId('exam-question')).toHaveLength(4) // still answering
    expect(screen.getByRole('radio', { name: 'A. 甲' })).toBeChecked()
    await tick(AUTOSAVE_MS)
    expect(save).toHaveBeenCalledTimes(2)
    expect(save.mock.calls[1][1].answers).toEqual({ 1: 'A' })
    expect(screen.getByTestId('exam-save-state')).toHaveTextContent(/已保存/)
  })

  it('treats too many requests as "try later": nothing is shown, and the next tick sends it', async () => {
    const save = vi.fn().mockImplementationOnce(() => refused(429, 'TOO_MANY_REQUESTS')).mockResolvedValue(ok({ accepted: true, saved_at: NOW.toISOString(), deadline_at: null }))
    await fake(save)
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await tick(AUTOSAVE_MS)
    expect(save).toHaveBeenCalledTimes(1)
    expect(screen.getByTestId('exam-save-state')).toHaveTextContent('')
    expect(screen.queryByText('保存失败，将重试')).not.toBeInTheDocument()
    await tick(AUTOSAVE_MS)
    expect(save).toHaveBeenCalledTimes(2)
  })

  it('sends what could not be saved at once when the connection is back', async () => {
    const save = vi.fn().mockRejectedValueOnce(new Error('Network Error')).mockResolvedValue(ok({ accepted: true, saved_at: NOW.toISOString(), deadline_at: null }))
    await fake(save)
    fireEvent.click(screen.getByRole('radio', { name: 'B. 乙' }))
    await tick(AUTOSAVE_MS)
    expect(save).toHaveBeenCalledTimes(1)
    await act(async () => { window.dispatchEvent(new Event('online')) })
    await waitFor(() => expect(save).toHaveBeenCalledTimes(2))
  })

  it('shows the end when a save finds the exam over', async () => {
    const save = vi.fn().mockImplementation(() => refused(409, 'RECRUIT_EXAM_TIME_UP'))
    await fake(save)
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await tick(AUTOSAVE_MS)
    expect(await screen.findByText('时间到')).toBeInTheDocument()
  })

  it('takes the number of a newer save of another page, so that its next save counts', async () => {
    const save = vi.fn()
      .mockResolvedValueOnce(ok({ accepted: false, saved_at: null, deadline_at: null }))
      .mockResolvedValue(ok({ accepted: true, saved_at: NOW.toISOString(), deadline_at: null }))
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    vi.spyOn(examPublicApi, 'save').mockImplementation(save)
    const start = vi.spyOn(examPublicApi, 'start').mockResolvedValueOnce(ok(started())).mockResolvedValue(ok(started({ save_seq: 9 })))
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await tick(AUTOSAVE_MS)
    await waitFor(() => expect(start).toHaveBeenCalledTimes(2))
    await tick(AUTOSAVE_MS)
    expect(save.mock.calls[1][1].seq).toBe(10)
  })

  it('saves at once when the candidate switches away, and counts the switch', async () => {
    const save = await fake()
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    Object.defineProperty(document, 'hidden', { value: true, configurable: true })
    await act(async () => { document.dispatchEvent(new Event('visibilitychange')) })
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1))
    expect(save.mock.calls[0][1]).toMatchObject({ switch_count: 1, answers: { 1: 'A' } })
    expect(screen.getByText('切屏 1 · 粘贴 0')).toBeInTheDocument()
  })

  it('counts the seconds away when the candidate comes back', async () => {
    const save = await fake()
    Object.defineProperty(document, 'hidden', { value: true, configurable: true })
    await act(async () => { document.dispatchEvent(new Event('visibilitychange')) })
    await tick(7_000)
    Object.defineProperty(document, 'hidden', { value: false, configurable: true })
    await act(async () => { document.dispatchEvent(new Event('visibilitychange')) })
    fireEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await tick(AUTOSAVE_MS)
    const last = save.mock.calls[save.mock.calls.length - 1][1]
    expect(last.integrity.switch_seconds).toBeGreaterThanOrEqual(7)
  })

  it('counts a blur of the window as a switch, and leaving full screen as an exit', async () => {
    const save = await fake()
    await act(async () => { window.dispatchEvent(new Event('blur')) })
    await act(async () => { document.dispatchEvent(new Event('fullscreenchange')) })
    await tick(AUTOSAVE_MS)
    expect(save.mock.calls[0][1]).toMatchObject({ switch_count: 1, fullscreen_exits: 1 })
  })
})

describe('ExamPage: pasting', () => {
  const pasted = (el: HTMLElement, text: string) => fireEvent.paste(el, { clipboardData: { getData: () => text } })

  it('counts a paste of 20 characters or more, with its length and the question, and not a shorter one', async () => {
    await begin()
    const box = screen.getByPlaceholderText('请输入您的回答')
    pasted(box, 'x'.repeat(19))
    expect(screen.getByText('切屏 0 · 粘贴 0')).toBeInTheDocument()
    pasted(box, 'x'.repeat(20))
    expect(screen.getByText('切屏 0 · 粘贴 1')).toBeInTheDocument()
    pasted(screen.getByPlaceholderText(/在这里写代码/), 'y'.repeat(50))
    expect(screen.getByText('切屏 0 · 粘贴 2')).toBeInTheDocument()
  })

  it('sends the pastes with the next save', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    const save = vi.spyOn(examPublicApi, 'save').mockResolvedValue(ok({ accepted: true, saved_at: NOW.toISOString(), deadline_at: null }))
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started()))
    open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    pasted(screen.getByPlaceholderText('请输入您的回答'), 'x'.repeat(30))
    await act(async () => { await vi.advanceTimersByTimeAsync(AUTOSAVE_MS) })
    expect(save.mock.calls[0][1]).toMatchObject({ paste_count: 1, integrity: { pastes: [{ q: 3, len: 30 }] } })
  })
})

describe('ExamPage: handing in', () => {
  const answerSome = async () => {
    await userEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    await userEvent.type(screen.getByPlaceholderText('请输入您的回答'), '我的做法')
  }

  it('asks first, in a dialog of the page, and says how many questions are not answered', async () => {
    const submit = vi.spyOn(examPublicApi, 'submit')
    await begin()
    await answerSome()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('确认交卷？')
    expect(dialog).toHaveTextContent('交卷后将无法再修改答案。')
    expect(dialog).toHaveTextContent('还有 2 题没有作答。')
    expect(submit).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: '继续作答' }))
    expect(submit).not.toHaveBeenCalled()
    expect(screen.getAllByTestId('exam-question')).toHaveLength(4)
  })

  it('hands in the answers, the counters and the number, and shows "handed in"', async () => {
    const submit = vi.spyOn(examPublicApi, 'submit').mockResolvedValue(ok({ ok: true, message: '已交卷，感谢作答！' }))
    await begin()
    await answerSome()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '确认交卷' }))
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1))
    expect(submit.mock.calls[0][0]).toBe(TOKEN)
    expect(submit.mock.calls[0][1]).toMatchObject({ answers: { 1: 'A', 3: '我的做法' }, seq: 1, auto_submitted: false, switch_count: 0, paste_count: 0, fullscreen_exits: 0 })
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
    expect(screen.queryByTestId('exam-question')).not.toBeInTheDocument()
  })

  it('keeps the answers and says so when the hand-in did not get through, and lets the candidate try again', async () => {
    const submit = vi.spyOn(examPublicApi, 'submit').mockRejectedValueOnce(new Error('Network Error')).mockResolvedValue(ok({ ok: true, message: '' }))
    await begin()
    await answerSome()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '确认交卷' }))
    expect(await screen.findByText('交卷失败，请检查网络后重试')).toBeInTheDocument()
    expect(await screen.findByRole('radio', { name: 'A. 甲' })).toBeChecked() // found once the dialog has gone
    expect(screen.getByDisplayValue('我的做法')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '确认交卷' }))
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
    expect(submit).toHaveBeenCalledTimes(2)
    expect(submit.mock.calls[1][1].answers).toMatchObject({ 1: 'A', 3: '我的做法' })
  })

  it('shows "handed in" when the server says this exam was already handed in (a second page, a double click)', async () => {
    vi.spyOn(examPublicApi, 'submit').mockImplementation(() => refused(409, 'RECRUIT_EXAM_ALREADY_SUBMITTED') as never)
    await begin()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '确认交卷' }))
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
  })

  it('hands in once, even when the button is pressed twice in a row', async () => {
    let finish: (v: unknown) => void = () => undefined
    const submit = vi.spyOn(examPublicApi, 'submit').mockImplementation(() => new Promise((resolve) => { finish = resolve }) as never)
    await begin()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    const dialog = await screen.findByRole('dialog')
    const confirm = within(dialog).getByRole('button', { name: '确认交卷' })
    fireEvent.click(confirm)
    fireEvent.click(confirm)
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1))
    finish(ok({ ok: true, message: '' }))
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
  })

  it('hands in without the number when another page of the link saved later than this one', async () => {
    const submit = vi.spyOn(examPublicApi, 'submit')
      .mockImplementationOnce(() => refused(400, 'RECRUIT_FIELD_INVALID', { field: 'seq' }) as never)
      .mockResolvedValue(ok({ ok: true, message: '' }))
    await begin()
    await answerSome()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '确认交卷' }))
    expect(await screen.findByText('已交卷')).toBeInTheDocument()
    expect(submit).toHaveBeenCalledTimes(2)
    expect(submit.mock.calls[0][1].seq).toBe(1)
    expect(submit.mock.calls[1][1]).not.toHaveProperty('seq')
    expect(submit.mock.calls[1][1].answers).toMatchObject({ 1: 'A' })
  })
})

describe('ExamPage: reloading in the middle', () => {
  it('goes on from what was written after the last save that got through, when the reload came before the next save', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(NOW)
    vi.spyOn(examPublicApi, 'save').mockRejectedValue(new Error('Network Error')) // the connection is down
    vi.spyOn(examPublicApi, 'start').mockResolvedValue(ok(started({ answers: {}, save_seq: 0 })))
    const first = open()
    fireEvent.click(await screen.findByRole('button', { name: '开始作答' }))
    await screen.findAllByTestId('exam-question')
    fireEvent.click(screen.getByRole('radio', { name: 'B. 乙' }))
    await act(async () => { await vi.advanceTimersByTimeAsync(AUTOSAVE_MS) })
    first.unmount()

    // a new page of the same link: the server only has nothing, the tab's backup has the answer
    const save = vi.spyOn(examPublicApi, 'save').mockResolvedValue(ok({ accepted: true, saved_at: NOW.toISOString(), deadline_at: null }))
    // Vitest 5 reuses an existing spy; this assertion is about requests after the reload.
    save.mockClear()
    open()
    fireEvent.click(await screen.findByRole('button', { name: '继续作答' }).catch(() => screen.findByRole('button', { name: '开始作答' })))
    await screen.findAllByTestId('exam-question')
    expect(screen.getByRole('radio', { name: 'B. 乙' })).toBeChecked()
    await act(async () => { await vi.advanceTimersByTimeAsync(AUTOSAVE_MS) })
    expect(save).toHaveBeenCalled() // and it is saved to the server now
    expect(save.mock.calls[0][1].answers).toEqual({ 1: 'B' })
    expect(save.mock.calls[0][1].seq).toBeGreaterThan(1)
  })

  it('goes on from the server when another device saved later than the backup', async () => {
    sessionStorage.setItem(`exam-backup:${TOKEN}`, JSON.stringify({ answers: { 1: 'A' }, seq: 2, counters: { switch_count: 0, paste_count: 0, fullscreen_exits: 0, integrity: { pastes: [], switch_seconds: 0 } } }))
    await begin({ start: started({ answers: { 1: 'B' }, save_seq: 5 }) })
    expect(screen.getByRole('radio', { name: 'B. 乙' })).toBeChecked()
  })

  it('forgets the backup once the exam is handed in', async () => {
    vi.spyOn(examPublicApi, 'submit').mockResolvedValue(ok({ ok: true, message: '' }))
    await begin()
    await userEvent.click(screen.getByRole('radio', { name: 'A. 甲' }))
    expect(sessionStorage.getItem(`exam-backup:${TOKEN}`)).not.toBeNull()
    await userEvent.click(screen.getByRole('button', { name: '交卷' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '确认交卷' }))
    await screen.findByText('已交卷')
    expect(sessionStorage.getItem(`exam-backup:${TOKEN}`)).toBeNull()
  })
})

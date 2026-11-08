import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, interviewApi, type CalendarItem } from '../api'
import { InterviewCalendarPage } from './InterviewCalendarPage'

// Wednesday 14 October 2026, noon in the viewer's zone. Only the clock is faked: timers and promises stay real.
const NOW = new Date(2026, 9, 14, 12, 0, 0)

const event = (id: number, at: Date, over: Partial<CalendarItem> = {}): CalendarItem => ({
  id, candidate_id: 100 + id, candidate_name: `候选人${id}`, candidate_phone: '138', candidate_current_status: '面试中', candidate_ai_score: 80, job_title: 'Java', project_team_name: 'T',
  round_number: 1, appointment_time: at.toISOString(), interviewer_name: '王成龙', result: '待面试', technical_feedback: '', meeting_link: null, meeting_platform: null, ...over,
})
const at = (day: number, h: number, m = 0) => new Date(2026, 9, day, h, m)

const mockRange = (items: CalendarItem[] = []) => vi.spyOn(interviewApi, 'range').mockResolvedValue({ success: true, data: items })
const lastCall = (spy: ReturnType<typeof mockRange>) => spy.mock.calls[spy.mock.calls.length - 1]

beforeEach(() => {
  useAuthStore.setState({ user: { user_id: 'me', name: 'Me', roles: ['admin'] }, permissions: [] })
  vi.useFakeTimers({ toFake: ['Date'], now: NOW })
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue({ success: true, data: [{ id: 'u1', name: '李HR' }, { id: 'u2', name: '赵HR' }] })
})
afterEach(() => {
  useAuthStore.setState({ user: null, permissions: [] })
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('InterviewCalendarPage: what it asks for', () => {
  it('opens on this week, from Monday 00:00 to Sunday 23:59:59 of the viewer\'s zone', async () => {
    const range = mockRange()
    renderWithProviders(<InterviewCalendarPage />)
    expect(await screen.findByText('2026 年 10 月 · 10/12 - 10/18')).toBeInTheDocument()
    await waitFor(() => expect(range).toHaveBeenCalled())
    const [start, end, creators] = range.mock.calls[0]
    expect(new Date(start).getTime()).toBe(new Date(2026, 9, 12, 0, 0, 0).getTime())
    expect(new Date(end).getTime()).toBe(new Date(2026, 9, 18, 23, 59, 59).getTime())
    expect(start).toMatch(/Z$/)
    expect(creators).toBe('')
  })

  it('asks for the six-week grid in the month view and for one day in the day view', async () => {
    const range = mockRange()
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(screen.getByRole('button', { name: '月' }))
    expect(await screen.findByText('2026 年 10 月')).toBeInTheDocument()
    await waitFor(() => expect(new Date(lastCall(range)[0]).getTime()).toBe(new Date(2026, 8, 28, 0, 0, 0).getTime()))
    expect(new Date(lastCall(range)[1]).getTime()).toBe(new Date(2026, 10, 8, 23, 59, 59).getTime())
    await userEvent.click(screen.getByRole('button', { name: '日' }))
    expect(await screen.findByText('2026 年 10 月 14 日（周三）')).toBeInTheDocument()
    await waitFor(() => expect(new Date(lastCall(range)[0]).getTime()).toBe(new Date(2026, 9, 14, 0, 0, 0).getTime()))
    expect(new Date(lastCall(range)[1]).getTime()).toBe(new Date(2026, 9, 14, 23, 59, 59).getTime())
  })

  it('moves by a week and comes back to today', async () => {
    const range = mockRange()
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(screen.getByRole('button', { name: '下一段' }))
    expect(await screen.findByText('2026 年 10 月 · 10/19 - 10/25')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '上一段' }))
    await userEvent.click(screen.getByRole('button', { name: '上一段' }))
    expect(await screen.findByText('2026 年 10 月 · 10/5 - 10/11')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '今天' }))
    expect(await screen.findByText('2026 年 10 月 · 10/12 - 10/18')).toBeInTheDocument()
    await waitFor(() => expect(new Date(lastCall(range)[0]).getTime()).toBe(new Date(2026, 9, 12).getTime()))
  })

  it('passes the chosen HR users on', async () => {
    const range = mockRange()
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(await screen.findByRole('combobox', { name: '所属 HR' }))
    // antd lays the pickable rows out as .ant-select-item-option[title]; its role="option" nodes are the
    // hidden ones it keeps for screen readers, which take no click.
    await userEvent.click(await screen.findByTitle('李HR'))
    await waitFor(() => expect(lastCall(range)[2]).toBe('u1'))
    await userEvent.click(await screen.findByTitle('赵HR')) // a multiple select keeps its list open after a choice
    await waitFor(() => expect(lastCall(range)[2]).toBe('u1,u2'))
  })

  it('refreshes on request', async () => {
    const range = mockRange()
    renderWithProviders(<InterviewCalendarPage />)
    await waitFor(() => expect(range).toHaveBeenCalledTimes(1))
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(range).toHaveBeenCalledTimes(2))
  })
})

describe('InterviewCalendarPage: what it shows', () => {
  it('puts an interview in the week at its day and shows the candidate, the result and the stage', async () => {
    mockRange([event(1, at(14, 10, 30), { result: '通过', candidate_name: '张三', round_number: 2, candidate_current_status: '待录用' })])
    renderWithProviders(<InterviewCalendarPage />)
    const card = await screen.findByTestId('calendar-event')
    expect(within(card).getByText(/张三/)).toBeInTheDocument()
    expect(within(card).getByText('10:30')).toBeInTheDocument()
    expect(within(card).getByText('通过')).toBeInTheDocument()
    expect(within(card).getByText('待录用')).toBeInTheDocument()
    expect(within(card).getByText(/第1轮|第2轮/)).toBeInTheDocument()
    expect(within(card).getByText(/王成龙/)).toBeInTheDocument()
  })

  it('shows two interviews at the same time side by side, both reachable', async () => {
    mockRange([event(1, at(14, 10, 0)), event(2, at(14, 10, 30)), event(3, at(15, 10, 0))])
    renderWithProviders(<InterviewCalendarPage />)
    await waitFor(() => expect(screen.getAllByTestId('calendar-event')).toHaveLength(3))
    const [a, b] = ['候选人1', '候选人2'].map((n) => screen.getAllByTestId('calendar-event').find((c) => c.textContent?.includes(n))!)
    expect(getComputedStyle(a).width).toContain('50%')
    expect(getComputedStyle(b).width).toContain('50%')
    expect(getComputedStyle(a).left).not.toBe(getComputedStyle(b).left)
  })

  it('shows at most three interviews a day in the month, and counts the rest', async () => {
    mockRange([1, 2, 3, 4, 5].map((i) => event(i, at(14, 9 + i))))
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(screen.getByRole('button', { name: '月' }))
    await waitFor(() => expect(screen.getAllByTestId('calendar-event')).toHaveLength(3))
    expect(screen.getByText('+2 场')).toBeInTheDocument()
    expect(screen.getAllByTestId('calendar-day')).toHaveLength(42)
    expect(screen.getByText('周一')).toBeInTheDocument()
  })

  it('shows a day\'s interviews in the day view with the phone number', async () => {
    mockRange([event(1, at(14, 15, 0), { candidate_phone: '13912345678' }), event(2, at(15, 15, 0))])
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(screen.getByRole('button', { name: '日' }))
    await waitFor(() => expect(screen.getAllByTestId('calendar-event')).toHaveLength(1)) // only the 14th
    expect(screen.getByText('13912345678')).toBeInTheDocument()
  })

  it('says it could not load the interviews and offers to try again', async () => {
    const range = vi.spyOn(interviewApi, 'range').mockRejectedValueOnce({ response: { status: 500 } }).mockResolvedValue({ success: true, data: [] })
    renderWithProviders(<InterviewCalendarPage />)
    expect(await screen.findByText('加载失败，服务器没有返回预期的数据，请稍后重试')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    await waitFor(() => expect(screen.queryByText('加载失败，服务器没有返回预期的数据，请稍后重试')).not.toBeInTheDocument())
    expect(range).toHaveBeenCalledTimes(2)
  })

  it('does not take an answer that is not a list for an empty calendar', async () => {
    vi.spyOn(interviewApi, 'range').mockResolvedValue({ success: true, data: { oops: 1 } as never })
    renderWithProviders(<InterviewCalendarPage />)
    expect(await screen.findByText('加载失败，服务器没有返回预期的数据，请稍后重试')).toBeInTheDocument()
  })
})

describe('InterviewCalendarPage: the quick entry', () => {
  it('opens on a click for the interview, and closes with cancel', async () => {
    vi.spyOn(candidateApi, 'get').mockResolvedValue({ success: true, data: { id: 101, stability_assessment: '' } as never })
    mockRange([event(1, at(14, 10, 0), { candidate_name: '张三' })])
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(await screen.findByTestId('calendar-event'))
    const dialog = await screen.findByRole('dialog', { name: '面试快捷录入 - 张三' })
    await userEvent.click(within(dialog).getByRole('button', { name: '取消' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('records a result and refreshes the calendar', async () => {
    vi.spyOn(candidateApi, 'get').mockResolvedValue({ success: true, data: { id: 101, stability_assessment: '' } as never })
    const range = mockRange([event(1, at(14, 10, 0), { candidate_name: '张三' })])
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(await screen.findByTestId('calendar-event'))
    await userEvent.click(await screen.findByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(101, 1, { result: '通过', technical_feedback: '', advance_to: 'next_round' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await waitFor(() => expect(range.mock.calls.length).toBeGreaterThan(1)) // the list was refreshed
  })

  it('opens the full record of the candidate on interviews', async () => {
    vi.spyOn(candidateApi, 'get').mockResolvedValue({ success: true, data: { id: 101, name: '张三', stability_assessment: '', project_team_stability_template: [] } as never })
    vi.spyOn(candidateApi, 'timeline').mockResolvedValue({ success: true, data: [] })
    vi.spyOn(interviewApi, 'list').mockResolvedValue({ success: true, data: [] })
    mockRange([event(1, at(14, 10, 0), { candidate_name: '张三' })])
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(await screen.findByTestId('calendar-event'))
    fireEvent.click(await screen.findByRole('button', { name: '完整详情 →' }))
    expect(await screen.findByRole('dialog', { name: '候选人详情 - 张三' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: '面试记录' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.queryByRole('dialog', { name: '面试快捷录入 - 张三' })).not.toBeInTheDocument()
  })

  it('gives someone who may only view the record, which they cannot change, instead of the quick entry', async () => {
    useAuthStore.setState({ user: { user_id: 'v', name: 'V', roles: ['viewer'] }, permissions: ['recruit:view'] })
    vi.spyOn(candidateApi, 'get').mockResolvedValue({ success: true, data: { id: 101, name: '张三', stability_assessment: '', project_team_stability_template: [], candidate_scope: 'pipeline' } as never })
    vi.spyOn(candidateApi, 'timeline').mockResolvedValue({ success: true, data: [] })
    vi.spyOn(interviewApi, 'list').mockResolvedValue({ success: true, data: [] })
    mockRange([event(1, at(14, 10, 0), { candidate_name: '张三' })])
    renderWithProviders(<InterviewCalendarPage />)
    await userEvent.click(await screen.findByTestId('calendar-event'))
    expect(await screen.findByRole('dialog', { name: '候选人详情 - 张三' })).toBeInTheDocument()
    expect(screen.queryByRole('dialog', { name: '面试快捷录入 - 张三' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '排面试' })).not.toBeInTheDocument()
  })
})

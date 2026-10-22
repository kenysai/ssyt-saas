import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, interviewApi, type CalendarItem, type CandidateDetail } from '../api'
import { QuickInterviewEditDialog } from './QuickInterviewEditDialog'

const event = (over: Partial<CalendarItem> = {}): CalendarItem => ({
  id: 9, candidate_id: 5, candidate_name: '张三', candidate_phone: '13800000000', candidate_current_status: '面试中', candidate_ai_score: 88, job_title: 'Java',
  project_team_name: '蚂蚁CMS', round_number: 2, appointment_time: '2026-10-14T02:00:00Z', interviewer_name: '王成龙', result: '待面试', technical_feedback: '',
  meeting_link: null, meeting_platform: null, ...over,
})
const detail = (over: Record<string, unknown> = {}) =>
  ({ id: 5, name: '张三', expected_salary: '30K', stability_assessment: 'old stability', ai_parsed_info: {}, ...over }) as unknown as CandidateDetail

const show = (e: CalendarItem, candidate: CandidateDetail | 'fail' = detail()) => {
  if (candidate === 'fail') vi.spyOn(candidateApi, 'get').mockRejectedValue({ response: { status: 500 } })
  else vi.spyOn(candidateApi, 'get').mockResolvedValue({ success: true, data: candidate })
  const handlers = { onClose: vi.fn(), onSaved: vi.fn(), onOpenFullDetail: vi.fn() }
  renderWithProviders(<QuickInterviewEditDialog event={e} {...handlers} />)
  return handlers
}
const feedback = () => screen.getByRole('textbox', { name: '技术反馈评语' })
const stability = () => screen.getByRole('textbox', { name: '稳定性评估（跟随候选人）' })
const pressed = (name: RegExp | string) => screen.getByRole('button', { name }).getAttribute('aria-pressed')

afterEach(() => vi.restoreAllMocks())

describe('QuickInterviewEditDialog', () => {
  it('shows who and when: the candidate, the stage, the score, the round, the interviewer, the job and the salary', async () => {
    show(event({ meeting_link: 'https://meeting.tencent.com/dm/x', meeting_platform: '腾讯会议' }))
    const dialog = screen.getByRole('dialog', { name: '面试快捷录入 - 张三' })
    expect(within(dialog).getByText('张三')).toBeInTheDocument()
    expect(within(dialog).getByText('面试中')).toBeInTheDocument()
    expect(within(dialog).getAllByText('88')).toHaveLength(2) // in the heading and as the overall score of the AI evaluation
    expect(within(dialog).getByText('第 2 轮')).toBeInTheDocument()
    expect(within(dialog).getByText('13800000000')).toBeInTheDocument()
    expect(within(dialog).getByText('蚂蚁CMS-Java')).toBeInTheDocument()
    expect(within(dialog).getByText('面试官 王成龙')).toBeInTheDocument()
    expect(await within(dialog).findByText('期望 30K')).toBeInTheDocument()
    expect(within(dialog).getByRole('link', { name: /腾讯会议/ })).toHaveAttribute('href', 'https://meeting.tencent.com/dm/x')
  })

  it('does not link a meeting address that is not http(s)', () => {
    show(event({ meeting_link: 'javascript:alert(1)', meeting_platform: 'x' }))
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })

  it('for a waiting interview starts at "pass" and "next round", and records with one request', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    const candUpdate = vi.spyOn(candidateApi, 'update')
    const h = show(event())
    expect(screen.getByText('面试结束后录入结果，候选人状态自动推进。')).toBeInTheDocument()
    expect(pressed('通过')).toBe('true')
    expect(pressed(/进入下一轮/)).toBe('true')
    await userEvent.type(feedback(), 'good')
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(h.onSaved).toHaveBeenCalled())
    expect(update).toHaveBeenCalledWith(5, 9, { result: '通过', technical_feedback: 'good', advance_to: 'next_round' })
    expect(candUpdate).not.toHaveBeenCalled() // the stability text was not touched
  })

  it('takes the next step back when it is clicked again, and then sends none', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    show(event())
    await userEvent.click(screen.getByRole('button', { name: /进入下一轮/ }))
    expect(pressed(/进入下一轮/)).toBe('false')
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toEqual({ result: '通过', technical_feedback: '' })
  })

  it('sends the offer step when it is picked, and none for a result other than a pass', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    show(event())
    await userEvent.click(screen.getByRole('button', { name: /直接发 offer/ }))
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(update).toHaveBeenCalledTimes(1))
    expect(update.mock.calls[0][2]).toMatchObject({ result: '通过', advance_to: 'pending_offer' })
  })

  it('asks for no next step for "failed" or "no-show"', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    show(event())
    await userEvent.click(screen.getByRole('button', { name: '未通过' }))
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toEqual({ result: '未通过', technical_feedback: '' })
  })

  it('for a recorded interview keeps its result and comment, moves nobody and offers "save"', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    show(event({ result: '未通过', technical_feedback: 'weak' }))
    expect(screen.getByText('已录入：未通过。如需修正，修改后保存即可。')).toBeInTheDocument()
    expect(pressed('未通过')).toBe('true')
    expect(feedback()).toHaveValue('weak')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(5, 9, { result: '未通过', technical_feedback: 'weak' }))
  })

  it('a recorded pass offers no next step (the server ignores it unless the result changes), so changing the comment moves nobody', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    show(event({ result: '通过', technical_feedback: 'ok' }))
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /进入下一轮/ })).not.toBeInTheDocument()
    await userEvent.type(feedback(), '!')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toEqual({ result: '通过', technical_feedback: 'ok!' })
  })

  it('offers the next step again only while the chosen result differs from the recorded one', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    show(event({ result: '未通过', technical_feedback: 'weak' }))
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '通过' }))
    expect(screen.getByText('下一步去向')).toBeInTheDocument()
    expect(pressed(/进入下一轮/)).toBe('false') // nobody is moved unless a step is picked
    await userEvent.click(screen.getByRole('button', { name: /暂不推进/ }))
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toEqual({ result: '通过', technical_feedback: 'weak', advance_to: 'keep' })
  })

  it('hides the next step again when the recorded pass is chosen back', async () => {
    show(event({ result: '通过' }))
    await userEvent.click(screen.getByRole('button', { name: '爽约' }))
    await userEvent.click(screen.getByRole('button', { name: '通过' }))
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
  })

  it('saves the stability notes only when they changed, after the interview', async () => {
    const order: string[] = []
    vi.spyOn(interviewApi, 'update').mockImplementation(async () => { order.push('interview'); return { success: true, data: {} as never } })
    const candUpdate = vi.spyOn(candidateApi, 'update').mockImplementation(async () => { order.push('candidate'); return { success: true, data: detail() } })
    show(event())
    await waitFor(() => expect(stability()).toHaveValue('old stability'))
    await userEvent.type(stability(), ' more')
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(candUpdate).toHaveBeenCalledWith(5, { stability_assessment: 'old stability more' }))
    expect(order).toEqual(['interview', 'candidate'])
  })

  it('does not save the stability notes when the text is put back as it was', async () => {
    vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    const candUpdate = vi.spyOn(candidateApi, 'update')
    const h = show(event())
    await waitFor(() => expect(stability()).toHaveValue('old stability'))
    await userEvent.type(stability(), 'x')
    await userEvent.type(stability(), '{Backspace}')
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(h.onSaved).toHaveBeenCalled())
    expect(candUpdate).not.toHaveBeenCalled()
  })

  it('stays open and says why when the interview could not be saved', async () => {
    vi.spyOn(interviewApi, 'update').mockRejectedValue({ response: { status: 404, data: { error: { code: 'RECRUIT_INTERVIEW_NOT_FOUND', message: 'x' } } } })
    const h = show(event())
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    expect(await screen.findByText('面试记录不存在')).toBeInTheDocument()
    expect(h.onSaved).not.toHaveBeenCalled()
  })

  it('stays open and says why when the stability notes could not be saved (the interview was)', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    vi.spyOn(candidateApi, 'update').mockRejectedValue({ response: { status: 404, data: { error: { code: 'RECRUIT_CANDIDATE_NOT_FOUND', message: 'x' } } } })
    const h = show(event())
    await waitFor(() => expect(stability()).toHaveValue('old stability'))
    await userEvent.type(stability(), '!')
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    expect(await screen.findByText('候选人不存在')).toBeInTheDocument()
    expect(update).toHaveBeenCalled()
    expect(h.onSaved).not.toHaveBeenCalled()
  })

  it('shows the AI scores and the suggestions the evaluation stored, and a dash for what it lacks', async () => {
    show(event(), detail({ ai_parsed_info: { dimensions: { tech_match: 91, background_match: 'x' }, interview_suggestions: '追问并发' } }))
    const ai = screen.getByRole('region', { name: 'AI 评估' })
    expect(await within(ai).findByText('91')).toBeInTheDocument()
    expect(within(ai).getByText('88')).toBeInTheDocument() // the overall score comes with the event
    expect(within(ai).getAllByText('-')).toHaveLength(2) // background (not a number) and stability (missing)
    expect(within(ai).getByText('AI 面试建议')).toBeInTheDocument()
    expect(within(ai).getByText('追问并发')).toBeInTheDocument()
  })

  it('has no suggestions block when there are none', () => {
    show(event())
    expect(screen.queryByText('AI 面试建议')).not.toBeInTheDocument()
  })

  it('can still record the interview when the candidate could not be loaded, without the stability notes', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: {} as never })
    const h = show(event(), 'fail')
    expect(stability()).toBeDisabled()
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await waitFor(() => expect(h.onSaved).toHaveBeenCalled())
    expect(update).toHaveBeenCalled()
  })

  it('opens the full record and cancels', async () => {
    const h = show(event())
    await userEvent.click(screen.getByRole('button', { name: '完整详情 →' }))
    expect(h.onOpenFullDetail).toHaveBeenCalled()
    await userEvent.click(screen.getByRole('button', { name: '取消' }))
    expect(h.onClose).toHaveBeenCalled()
  })
})

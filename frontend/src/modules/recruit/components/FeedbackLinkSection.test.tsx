import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { interviewApi, type Interview } from '../api'
import { FeedbackLinkSection } from './FeedbackLinkSection'

const DAY = 86_400_000
const interview = (over: Partial<Interview> = {}): Interview => ({
  id: 9, candidate_id: 5, round_number: 1, appointment_time: '2026-10-14T02:00:00Z', interviewer_name: '王成龙', interviewer_user_id: null, interviewer_user_name: null,
  result: '待面试', technical_feedback: '', meeting_link: null, meeting_platform: null, job_id: 7, job_title: 'Java', project_team_name: 'T', recorded_by_user_id: 'u1',
  recorded_by_name: 'HR', created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z', has_feedback_token: false, feedback_token_expiry: null,
  feedback_submitted_at: null, ...over,
})
const waiting = () => interview({ has_feedback_token: true, feedback_token_expiry: new Date(Date.now() + 3 * DAY).toISOString() })
const token = { token: 'T'.repeat(43), link: `/public/interview-feedback/${'T'.repeat(43)}`, expiry: new Date(Date.now() + 7 * DAY).toISOString() }

const show = (i: Interview, canEdit = true) =>
  renderWithProviders(<FeedbackLinkSection candidateId={5} candidateName="张三" jobTitle="Java" interview={i} canEdit={canEdit} />)

let writeText: ReturnType<typeof vi.fn>
beforeEach(() => {
  writeText = vi.fn().mockResolvedValue(undefined)
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
})
afterEach(() => {
  vi.restoreAllMocks()
  Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
})

describe('FeedbackLinkSection', () => {
  it('without a link, makes one and puts the message to the interviewer on the clipboard', async () => {
    const issue = vi.spyOn(interviewApi, 'feedbackToken').mockResolvedValue({ success: true, data: token })
    show(interview())
    await userEvent.click(screen.getByRole('button', { name: '生成面试官反馈链接' }))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
    expect(issue).toHaveBeenCalledWith(5, 9, false)
    const text = writeText.mock.calls[0][0] as string
    expect(text).toContain(`面试官 王成龙 您好，请通过此链接-> ${window.location.origin}${token.link}`)
    expect(text).toContain('对候选人 【张三-Java】 的面试结果进行反馈。')
    expect(text.split('\n')).toHaveLength(3) // the greeting, the request, one blessing
  })

  it('while waiting for the interviewer, copies the same link again (no new token) and says it did', async () => {
    const issue = vi.spyOn(interviewApi, 'feedbackToken').mockResolvedValue({ success: true, data: token })
    show(waiting())
    expect(screen.getByText('等待面试官提交')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '复制链接' }))
    expect(await screen.findByRole('button', { name: '已复制' })).toBeInTheDocument()
    expect(issue).toHaveBeenCalledWith(5, 9, false)
    expect(writeText).toHaveBeenCalledTimes(1)
  })

  it('makes a new link, and says the old one stops working, when asked to regenerate', async () => {
    const issue = vi.spyOn(interviewApi, 'feedbackToken').mockResolvedValue({ success: true, data: token })
    show(waiting())
    expect(screen.getByRole('button', { name: '重新生成' }).closest('span')).toHaveAttribute('aria-label', '重新生成（旧链接失效）')
    await userEvent.click(screen.getByRole('button', { name: '重新生成' }))
    await waitFor(() => expect(issue).toHaveBeenCalledWith(5, 9, true))
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
  })

  it('shows that the interviewer answered, and when, with nothing to copy', () => {
    show(interview({ has_feedback_token: true, feedback_token_expiry: new Date(Date.now() - DAY).toISOString(), feedback_submitted_at: '2026-10-14T02:00:00Z' }))
    expect(screen.getByText('面试官已提交反馈')).toBeInTheDocument()
    expect(screen.getByText(/2026-10-14/)).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('shows an expired link and regenerates it with a new token', async () => {
    const issue = vi.spyOn(interviewApi, 'feedbackToken').mockResolvedValue({ success: true, data: token })
    show(interview({ has_feedback_token: true, feedback_token_expiry: new Date(Date.now() - DAY).toISOString() }))
    expect(screen.getByText('链接已过期')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '复制链接' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重新生成' }))
    await waitFor(() => expect(issue).toHaveBeenCalledWith(5, 9, true))
  })

  it('shows the state but offers nothing to someone who may only view', () => {
    show(waiting(), false)
    expect(screen.getByText('等待面试官提交')).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('offers nothing to someone who may only view when there is no link yet', () => {
    show(interview(), false)
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('hands over the message in a box to copy by hand when the browser will not copy', async () => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
    vi.spyOn(interviewApi, 'feedbackToken').mockResolvedValue({ success: true, data: token })
    show(interview())
    await userEvent.click(screen.getByRole('button', { name: '生成面试官反馈链接' }))
    const box = await screen.findByRole('textbox', { name: '复制失败，请手动选择文本复制' })
    expect(box).toHaveAttribute('readonly')
    expect((box as HTMLTextAreaElement).value).toContain(token.link)
  })

  it('says so when the link could not be made, with the reason the server gave', async () => {
    vi.spyOn(interviewApi, 'feedbackToken').mockRejectedValue({ response: { status: 404, data: { error: { code: 'RECRUIT_INTERVIEW_NOT_FOUND', message: 'x' } } } })
    show(interview())
    await userEvent.click(screen.getByRole('button', { name: '生成面试官反馈链接' }))
    expect(await screen.findByText('生成失败：面试记录不存在')).toBeInTheDocument()
    expect(writeText).not.toHaveBeenCalled()
  })

  it('says so when the link could not be copied', async () => {
    vi.spyOn(interviewApi, 'feedbackToken').mockRejectedValue({ response: { status: 500 } })
    show(waiting())
    await userEvent.click(screen.getByRole('button', { name: '复制链接' }))
    expect(await screen.findByText('复制失败：')).toBeInTheDocument()
  })
})

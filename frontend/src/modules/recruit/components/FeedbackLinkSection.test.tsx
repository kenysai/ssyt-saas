import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { employeeApi, type Employee } from '@/modules/employee/api'
import { wecomApi } from '@/modules/wecom/api'
import { interviewApi, type Interview } from '../api'
import { FeedbackLinkSection } from './FeedbackLinkSection'

const DAY = 86_400_000
const interview = (over: Partial<Interview> = {}): Interview => ({
  id: 9, candidate_id: 5, round_number: 1, appointment_time: '2026-10-14T02:00:00Z', interviewer_name: '王成龙',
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
    // the warning rides on a tooltip the button shows (antd does not put it on the button's own element)
    const regenerate = screen.getByRole('button', { name: '重新生成' })
    await userEvent.hover(regenerate)
    expect(await screen.findByRole('tooltip')).toHaveTextContent('重新生成（旧链接失效）')
    await userEvent.unhover(regenerate)
    await userEvent.click(regenerate)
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

  it('auto-matches interviewer name to WeCom userid and sends notification', async () => {
    vi.spyOn(employeeApi, 'list').mockResolvedValue({
      success: true,
      data: { items: [{ id: 101, name: '王成龙', wecom_userid: 'wangchenglong', status: 'active' } as Employee], total: 1, page: 1, pageSize: 20 },
    })
    vi.spyOn(interviewApi, 'feedbackToken').mockResolvedValue({ success: true, data: token })
    const sendSpy = vi.spyOn(wecomApi.notifications, 'send').mockResolvedValue({ success: true, data: { id: 1 } as never })

    show(waiting())
    await userEvent.click(screen.getByRole('button', { name: '企微推送面试官' }))
    expect(await screen.findByText('已自动匹配面试官「王成龙」的企微账号：wangchenglong')).toBeInTheDocument()
    const input = screen.getByLabelText(/接收人/)
    expect(input).toHaveValue('wangchenglong')

    await userEvent.click(screen.getByRole('button', { name: '立即发送' }))
    await waitFor(() => expect(sendSpy).toHaveBeenCalledWith(expect.objectContaining({
      notification_type: 'markdown',
      to_userids: ['wangchenglong'],
    })))
  })

  it('asks for a recipient under its own box when none was filled in, and sends nothing', async () => {
    vi.spyOn(employeeApi, 'list').mockResolvedValue({ success: true, data: { items: [], total: 0, page: 1, pageSize: 20 } })
    const sendSpy = vi.spyOn(wecomApi.notifications, 'send')
    const issue = vi.spyOn(interviewApi, 'feedbackToken')

    show(waiting())
    await userEvent.click(screen.getByRole('button', { name: '企微推送面试官' }))
    expect(await screen.findByText(/未匹配到面试官/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '立即发送' }))
    expect(await screen.findByText('请填写接收人企微账号')).toBeInTheDocument()
    expect(sendSpy).not.toHaveBeenCalled()
    expect(issue).not.toHaveBeenCalled()
  })

  it('warns when interviewer has no matching WeCom userid and resolves manually typed employee name to userid', async () => {
    const listSpy = vi.spyOn(employeeApi, 'list').mockImplementation(async (params) => {
      if (params?.name === '李四') {
        return {
          success: true,
          data: { items: [{ id: 102, name: '李四', wecom_userid: 'lisi_wecom', status: 'active' } as Employee], total: 1, page: 1, pageSize: 20 },
        }
      }
      return { success: true, data: { items: [], total: 0, page: 1, pageSize: 20 } }
    })
    vi.spyOn(interviewApi, 'feedbackToken').mockResolvedValue({ success: true, data: token })
    const sendSpy = vi.spyOn(wecomApi.notifications, 'send').mockResolvedValue({ success: true, data: { id: 1 } as never })

    show(waiting())
    await userEvent.click(screen.getByRole('button', { name: '企微推送面试官' }))
    expect(await screen.findByText(/未匹配到面试官「王成龙」的企微 UserID/)).toBeInTheDocument()

    const input = screen.getByLabelText(/接收人/)
    await userEvent.type(input, '李四')
    await userEvent.click(screen.getByRole('button', { name: '立即发送' }))

    await waitFor(() => expect(sendSpy).toHaveBeenCalledWith(expect.objectContaining({
      notification_type: 'markdown',
      to_userids: ['lisi_wecom'],
    })))
    // a recipient is someone employed today, not merely a record whose stored status is 'active'
    expect(listSpy).toHaveBeenCalledWith(expect.objectContaining({ name: '李四', employment: 'current' }))
  })
})

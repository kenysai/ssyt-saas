import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { feedbackPublicApi, type FeedbackView } from '../../api'
import { InterviewFeedbackPage } from './InterviewFeedbackPage'

const view = (over: Partial<FeedbackView> = {}): FeedbackView => ({
  candidate_name: '张三', job_title: 'Java 开发', project_team_name: '蚂蚁CMS', round_number: 2, appointment_time: '2026-10-14T02:00:00Z', base_city: '杭州',
  years_of_experience: 5,
  education: { highest_degree: '本科', history: [{ period: '2015-2019', school: '浙江大学', degree: '本科', major: '计算机' }] },
  work_experience: [{ period: '2019-2024', company: '某某公司', title: '后端', duties: '负责支付系统' }],
  project_experience: [{ name: '支付网关', period: '2022', description: '统一收银', responsibilities: '核心开发', tech_stack: ['Go', 'Redis'] }],
  ai_evaluation: { total_score: 88, dimensions: { tech_match: 90, background_match: 80, stability_match: 70 }, core_advantages: ['基础扎实'], interview_suggestions: '追问并发' },
  interview_questions: [{ question: '说说 Go 的调度器', source: 'exam' }],
  already_submitted: false, submitted_at: null, expired: false, ...over,
})

const failure = (status: number, code?: string) => ({ response: { status, data: code ? { error: { code, message: 'x' } } : undefined } })

const renderPage = () =>
  renderWithProviders(
    <Routes><Route path="/public/interview-feedback/:token" element={<InterviewFeedbackPage />} /></Routes>,
    { route: '/public/interview-feedback/tok123' },
  )

afterEach(() => vi.restoreAllMocks())

describe('InterviewFeedbackPage', () => {
  it('shows the candidate, the AI summary, the background and the suggested questions, and the form below', async () => {
    const get = vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: view() })
    renderPage()
    expect(await screen.findByRole('heading', { name: '张三' })).toBeInTheDocument()
    expect(get).toHaveBeenCalledWith('tok123')
    expect(screen.getByText('面试反馈')).toBeInTheDocument()
    expect(screen.getByText(/第 2 轮 · 2026-10-14/)).toBeInTheDocument()
    expect(screen.getByText(/应聘岗位：Java 开发/)).toBeInTheDocument()
    expect(screen.getByText('最高学历：本科')).toBeInTheDocument()
    const ai = screen.getByRole('region', { name: 'AI 评估摘要' })
    expect(within(ai).getByText('88')).toBeInTheDocument()
    expect(within(ai).getByText('基础扎实')).toBeInTheDocument()
    expect(within(ai).getByText('追问并发')).toBeInTheDocument()
    expect(screen.getByText('浙江大学')).toBeInTheDocument()
    expect(screen.getByText('负责支付系统')).toBeInTheDocument()
    expect(screen.getByText('Redis')).toBeInTheDocument()
    expect(screen.getByText('说说 Go 的调度器')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '提交反馈' })).toBeInTheDocument()
  })

  it('shows that it is loading, with no form yet', () => {
    vi.spyOn(feedbackPublicApi, 'get').mockReturnValue(new Promise(() => {}))
    renderPage()
    expect(screen.getByRole('progressbar', { name: '加载中...' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '提交反馈' })).not.toBeInTheDocument()
  })

  it('shows the Base地 of the candidate: the dictionary name when the server sends one, else the city that was typed', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: view({ base_city: '伦敦' }) })
    renderPage()
    expect(await screen.findByText('Base：伦敦')).toBeInTheDocument()
  })

  it('shows the dictionary name of the Base地 when the candidate picked one from it', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: view({ district_name: '浙江 / 杭州', base_city: '' }) })
    renderPage()
    expect(await screen.findByText('Base：浙江 / 杭州')).toBeInTheDocument()
  })

  it('shows nothing of a candidate beyond the background, whatever else an answer carries', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({
      success: true,
      data: { ...view(), phone: '13800001111', email: 'zhang@example.com', expected_salary: '30K', id: 99, resume_text: 'RESUMETEXT' } as FeedbackView,
    })
    renderPage()
    await screen.findByRole('heading', { name: '张三' })
    for (const secret of ['13800001111', 'zhang@example.com', '30K', 'RESUMETEXT']) expect(document.body.textContent).not.toContain(secret)
  })

  it('leaves the AI summary out when the candidate has none, and copes with sections of another shape', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({
      success: true,
      data: view({ ai_evaluation: null, education: [], work_experience: { a: 1 }, project_experience: 'text', interview_questions: null }),
    })
    renderPage()
    expect(await screen.findByRole('heading', { name: '张三' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'AI 评估摘要' })).not.toBeInTheDocument()
    expect(screen.queryByText('教育经历')).not.toBeInTheDocument()
    expect(screen.queryByText('工作经历')).not.toBeInTheDocument()
    expect(screen.queryByText('项目经历')).not.toBeInTheDocument()
    expect(screen.queryByText('AI 建议面试题')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '提交反馈' })).toBeInTheDocument()
  })

  it('leaves the AI summary out when its parts are all empty', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: view({ ai_evaluation: { total_score: null, dimensions: {}, core_advantages: [], interview_suggestions: '' } }) })
    renderPage()
    await screen.findByRole('heading', { name: '张三' })
    expect(screen.queryByRole('region', { name: 'AI 评估摘要' })).not.toBeInTheDocument()
  })

  it('says the link is expired, with what to do', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockRejectedValue(failure(410, 'RECRUIT_FEEDBACK_LINK_EXPIRED'))
    renderPage()
    expect(await screen.findByText('链接已过期')).toBeInTheDocument()
    expect(screen.getByText('反馈链接有效期为 7 天，请联系 HR 重新生成。')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '提交反馈' })).not.toBeInTheDocument()
  })

  it('says the link is invalid for every link that cannot be used', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockRejectedValue(failure(404, 'RECRUIT_FEEDBACK_LINK_INVALID'))
    renderPage()
    expect(await screen.findByText('链接无效')).toBeInTheDocument()
    expect(screen.getByText('该反馈链接不存在，请确认链接是否正确或联系 HR。')).toBeInTheDocument()
  })

  it('shows only that the feedback was given, and when, for a link that was answered', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: { already_submitted: true, submitted_at: '2026-10-14T02:00:00Z' } })
    renderPage()
    expect(await screen.findByText('反馈已提交')).toBeInTheDocument()
    expect(screen.getByText('感谢您的评价！HR 将尽快处理。')).toBeInTheDocument()
    expect(screen.getByText(/提交时间：2026-10-14/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '提交反馈' })).not.toBeInTheDocument()
  })

  it('does not call a failure that says nothing about the link "invalid": it offers to try again', async () => {
    const get = vi.spyOn(feedbackPublicApi, 'get').mockRejectedValueOnce(failure(429, 'TOO_MANY_REQUESTS')).mockResolvedValue({ success: true, data: view() })
    renderPage()
    expect(await screen.findByText('操作太频繁，请稍后再试')).toBeInTheDocument()
    expect(screen.queryByText('链接无效')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { name: '张三' })).toBeInTheDocument()
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('does not show a page for an answer that is not one', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: { unexpected: true } as never })
    renderPage()
    expect(await screen.findByText('加载失败，请稍后重试')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '提交反馈' })).not.toBeInTheDocument()
  })

  it('tells the browser not to send the link on and not to index it, only while the page is open', async () => {
    vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: view() })
    const { unmount } = renderPage()
    await screen.findByRole('heading', { name: '张三' })
    expect(document.head.querySelector('meta[name="referrer"]')).toHaveAttribute('content', 'no-referrer')
    expect(document.head.querySelector('meta[name="robots"]')).toHaveAttribute('content', 'noindex')
    unmount()
    expect(document.head.querySelector('meta[name="referrer"]')).toBeNull()
    expect(document.head.querySelector('meta[name="robots"]')).toBeNull()
  })

  describe('the form', () => {
    const open = async () => {
      vi.spyOn(feedbackPublicApi, 'get').mockResolvedValue({ success: true, data: view() })
      renderPage()
      await screen.findByRole('heading', { name: '张三' })
    }
    const comment = () => screen.getByRole('textbox', { name: /详细评语/ })

    it('takes a rating back when its star is clicked again, and a recommendation when its button is', async () => {
      await open()
      const tech = screen.getByRole('group', { name: '技术能力' })
      await userEvent.click(within(tech).getByRole('button', { name: '3 星' }))
      expect(within(tech).getByRole('button', { name: '3 星' })).toHaveAttribute('aria-pressed', 'true')
      expect(within(tech).getByText('3/5')).toBeInTheDocument()
      await userEvent.click(within(tech).getByRole('button', { name: '4 星' }))
      expect(within(tech).getByRole('button', { name: '3 星' })).toHaveAttribute('aria-pressed', 'false')
      await userEvent.click(within(tech).getByRole('button', { name: '4 星' }))
      expect(within(tech).queryByText(/\/5/)).not.toBeInTheDocument()

      const pass = screen.getByRole('button', { name: '通过' })
      await userEvent.click(pass)
      expect(pass).toHaveAttribute('aria-pressed', 'true')
      await userEvent.click(screen.getByRole('button', { name: '待定' }))
      expect(pass).toHaveAttribute('aria-pressed', 'false')
      await userEvent.click(screen.getByRole('button', { name: '待定' }))
      expect(screen.getByRole('button', { name: '待定' })).toHaveAttribute('aria-pressed', 'false')
    })

    it('counts the characters of the comment', async () => {
      await open()
      await userEvent.type(comment(), '很好')
      expect(screen.getByText('2 / 4000')).toBeInTheDocument()
    })

    it('does not send a comment shorter than ten characters (blanks do not count), and says why', async () => {
      await open()
      const submit = vi.spyOn(feedbackPublicApi, 'submit')
      await userEvent.type(comment(), '  123456789  ')
      await userEvent.click(screen.getByRole('button', { name: '提交反馈' }))
      expect(await screen.findByText('请填写详细评语（至少 10 字）')).toBeInTheDocument()
      expect(submit).not.toHaveBeenCalled()
    })

    it('sends the ratings, the recommendation and the trimmed comment, and then thanks the interviewer', async () => {
      await open()
      const submit = vi.spyOn(feedbackPublicApi, 'submit').mockResolvedValue({ success: true, data: { ok: true, message: 'ok' } })
      await userEvent.click(within(screen.getByRole('group', { name: '技术能力' })).getByRole('button', { name: '5 星' }))
      await userEvent.click(within(screen.getByRole('group', { name: '学习能力' })).getByRole('button', { name: '2 星' }))
      await userEvent.click(screen.getByRole('button', { name: '未通过' }))
      await userEvent.type(comment(), ' 基础扎实，沟通顺畅，推荐进入下一轮 ')
      await userEvent.click(screen.getByRole('button', { name: '提交反馈' }))
      await waitFor(() => expect(submit).toHaveBeenCalledWith('tok123', {
        technical_rating: 5, communication_rating: null, learning_rating: 2, overall_recommendation: '未通过', technical_feedback: '基础扎实，沟通顺畅，推荐进入下一轮',
      }))
      expect(await screen.findByText('反馈已提交')).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: '提交反馈' })).not.toBeInTheDocument()
    })

    it('treats "already submitted" (409) as submitted, "expired" (410) as expired and "invalid" (404) as invalid', async () => {
      for (const [status, code, title] of [
        [409, 'RECRUIT_FEEDBACK_ALREADY_SUBMITTED', '反馈已提交'],
        [410, 'RECRUIT_FEEDBACK_LINK_EXPIRED', '链接已过期'],
        [404, 'RECRUIT_FEEDBACK_LINK_INVALID', '链接无效'],
      ] as const) {
        vi.restoreAllMocks()
        await open()
        vi.spyOn(feedbackPublicApi, 'submit').mockRejectedValue(failure(status, code))
        await userEvent.type(comment(), '这是一段足够长的评语内容')
        await userEvent.click(screen.getByRole('button', { name: '提交反馈' }))
        expect(await screen.findByText(title)).toBeInTheDocument()
        document.body.innerHTML = ''
      }
    })

    it('keeps the form and the text when the submit failed for another reason', async () => {
      await open()
      vi.spyOn(feedbackPublicApi, 'submit').mockRejectedValue(failure(429, 'TOO_MANY_REQUESTS'))
      await userEvent.type(comment(), '这是一段足够长的评语内容')
      await userEvent.click(screen.getByRole('button', { name: '提交反馈' }))
      expect(await screen.findByText('操作太频繁，请稍后再试')).toBeInTheDocument()
      expect(comment()).toHaveValue('这是一段足够长的评语内容')
      expect(screen.getByRole('button', { name: '提交反馈' })).toBeEnabled()
    })

    it('words a server refusal by its code', async () => {
      await open()
      vi.spyOn(feedbackPublicApi, 'submit').mockRejectedValue(failure(400, 'RECRUIT_FEEDBACK_TOO_SHORT'))
      await userEvent.type(comment(), '这是一段足够长的评语内容')
      await userEvent.click(screen.getByRole('button', { name: '提交反馈' }))
      expect(await screen.findByText('请填写详细评语（至少 10 字）')).toBeInTheDocument()
    })
  })
})

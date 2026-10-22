import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import type { Interview } from '../api'
import { InterviewCard } from './InterviewCard'

const interview = (over: Partial<Interview> = {}): Interview => ({
  id: 9, candidate_id: 5, round_number: 2, appointment_time: '2026-10-14T02:00:00Z', interviewer_name: '王成龙', interviewer_user_id: null, interviewer_user_name: null,
  result: '待面试', technical_feedback: '', meeting_link: null, meeting_platform: null, job_id: 7, job_title: 'Java', project_team_name: 'T', recorded_by_user_id: 'u1',
  recorded_by_name: 'HR 小李', created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z', has_feedback_token: false, feedback_token_expiry: null,
  feedback_submitted_at: null, ...over,
})

const show = (i: Interview, canEdit = true) => {
  const fns = { onEdit: vi.fn(), onRecord: vi.fn(), onDelete: vi.fn() }
  renderWithProviders(<InterviewCard interview={i} candidate={{ id: 5, name: '张三', job_title: 'Java' }} canEdit={canEdit} {...fns} />)
  return fns
}

const names = () => screen.queryAllByRole('button').map((b) => b.getAttribute('aria-label') || b.textContent)

describe('InterviewCard', () => {
  it('shows the round, the result, the time, the interviewer, the platform and who scheduled it', () => {
    show(interview({ meeting_platform: '腾讯会议' }))
    expect(screen.getByText('第 2 轮')).toBeInTheDocument()
    expect(screen.getByText('待面试')).toBeInTheDocument()
    expect(screen.getByText(/2026-10-14 /)).toBeInTheDocument()
    expect(screen.getByText('王成龙')).toBeInTheDocument()
    expect(screen.getByText('腾讯会议')).toBeInTheDocument()
    expect(screen.getByText('安排人：HR 小李')).toBeInTheDocument()
  })

  it('says "recorded by" once there is a result, and falls back to the user id for a name it does not have', () => {
    show(interview({ result: '通过', recorded_by_name: null, recorded_by_user_id: 'u77' }))
    expect(screen.getByText('录入人：#u77')).toBeInTheDocument()
  })

  it.each([
    ['待面试', ['录入结果', '编辑', '取消该场面试']],
    ['待定', ['确定结果', '编辑', '删除该记录']],
    ['爽约', ['编辑', '删除该记录']],
    ['通过', ['编辑']], // a passed or failed interview cannot be deleted, only corrected
    ['未通过', ['编辑']],
  ] as const)('with the result %s, offers %j', (result, expected) => {
    show(interview({ result }))
    // the feedback link section has a button of its own at the end ("generate")
    expect(names().filter((n) => n !== '生成面试官反馈链接')).toEqual(expected)
  })

  it('offers nothing to change to someone who may only view', () => {
    show(interview(), false)
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('calls back for edit, record and delete', async () => {
    const f = show(interview())
    await userEvent.click(screen.getByRole('button', { name: '录入结果' }))
    await userEvent.click(screen.getByRole('button', { name: '编辑' }))
    await userEvent.click(screen.getByRole('button', { name: '取消该场面试' }))
    expect([f.onRecord, f.onEdit, f.onDelete].map((fn) => fn.mock.calls.length)).toEqual([1, 1, 1])
  })

  it('opens a meeting link in a new tab without handing the page on', () => {
    show(interview({ meeting_link: 'https://meeting.tencent.com/dm/abc' }))
    const link = screen.getByRole('link', { name: /meeting.tencent.com\/dm\/abc/ })
    expect(link).toHaveAttribute('href', 'https://meeting.tencent.com/dm/abc')
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  })

  it('never makes a link of an address that is not http(s)', () => {
    show(interview({ meeting_link: 'javascript:alert(1)' }))
    expect(screen.getByText('javascript:alert(1)')).toBeInTheDocument()
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })

  it('shows the feedback with its line breaks', () => {
    show(interview({ result: '通过', technical_feedback: '1. 编码题\n2. 系统设计' }))
    const text = screen.getByText(/1\. 编码题/)
    expect(text.textContent).toBe('1. 编码题\n2. 系统设计')
    expect(text).toHaveStyle({ whiteSpace: 'pre-wrap' })
    expect(screen.getByText('技术反馈评语')).toBeInTheDocument()
  })
})

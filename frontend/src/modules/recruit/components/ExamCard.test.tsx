import { describe, expect, it, vi } from 'vitest'
import { act, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { exam, graded, grade, inProgress, sent, submitted } from '../examTestData'
import type { ExamView } from '../examApi'
import { ExamCard } from './ExamCard'

const show = (e: ExamView, props: Partial<Parameters<typeof ExamCard>[0]> = {}) => {
  const handlers = { onSend: vi.fn(), onGrade: vi.fn(), onReview: vi.fn(), onToggle: vi.fn(), onDelete: vi.fn() }
  renderWithProviders(<ExamCard exam={e} canEdit busy={false} grading={false} expanded={false} {...handlers} {...props} />)
  return handlers
}
const buttons = () => screen.getAllByRole('button').map((b) => b.textContent)

describe('ExamCard: what each state shows and offers', () => {
  it('a draft is "not sent": it can be given a link, looked at and withdrawn, not graded', () => {
    show(exam())
    expect(screen.getByTestId('exam-state')).toHaveTextContent('待发送')
    expect(screen.getByText('中级 · 4 题 · 100 分')).toBeInTheDocument()
    expect(screen.getByText('限时 60 分钟')).toBeInTheDocument()
    expect(buttons()).toEqual(['生成链接', '详情', '作废'])
    expect(screen.getByText(/HR 小李/)).toBeInTheDocument()
  })

  it('a sent exam shows until when its link is valid, and warns that copying makes a new link', () => {
    show(sent())
    expect(screen.getByTestId('exam-state')).toHaveTextContent('已发送')
    expect(screen.getByText(/链接有效至 2099-01-01/)).toBeInTheDocument()
    expect(buttons()).toEqual(['复制链接', '详情', '作废'])
    expect(screen.getByText('将生成新链接，旧链接失效')).toBeInTheDocument()
  })

  it('an expired exam says so and still offers a new link', () => {
    show(sent({ token_expiry: '2020-01-01T00:00:00Z' }))
    expect(screen.getByTestId('exam-state')).toHaveTextContent('已过期')
    expect(screen.getByText('链接已过期，请重新生成链接。')).toBeInTheDocument()
    expect(buttons()).toContain('复制链接')
  })

  it('an exam in progress shows the candidate answering, with the time left counting down', () => {
    vi.useFakeTimers()
    try {
      show(inProgress({ deadline_at: new Date(Date.now() + 90_000).toISOString() }))
      expect(screen.getByTestId('exam-state')).toHaveTextContent('作答中')
      expect(screen.getByTestId('exam-remaining')).toHaveTextContent('候选人正在作答，剩余 01:30')
      act(() => { vi.advanceTimersByTime(10_000) })
      expect(screen.getByTestId('exam-remaining')).toHaveTextContent('剩余 01:20')
    } finally {
      vi.useRealTimers()
    }
  })

  it('an unlimited exam in progress has no countdown', () => {
    show(inProgress({ time_limit_seconds: 0, deadline_at: '2099-01-01T00:00:00Z' }))
    expect(screen.queryByTestId('exam-remaining')).not.toBeInTheDocument()
    expect(screen.getByText('候选人正在作答（不限时）')).toBeInTheDocument()
  })

  it('a handed-in exam shows the objective score and waits to be graded: grade, review, look, withdraw', () => {
    show(submitted())
    expect(screen.getByTestId('exam-state')).toHaveTextContent('待判卷')
    expect(screen.getByText('客观题 20/40，主观题待判卷')).toBeInTheDocument()
    expect(buttons()).toEqual(['AI 判卷', '人工复核', '详情', '作废'])
    expect(screen.queryByText('将生成新链接，旧链接失效')).not.toBeInTheDocument()
  })

  it('a graded exam shows the score and the suggestion as the system own, and offers to grade again', () => {
    show(graded())
    expect(screen.getByTestId('exam-state')).toHaveTextContent('已判卷')
    expect(screen.getByTestId('exam-total')).toHaveTextContent('得分 72')
    expect(screen.getByTestId('exam-recommendation')).toHaveTextContent('推荐进面')
    expect(screen.getByText('系统建议')).toBeInTheDocument()
    expect(buttons()).toEqual(['重新判卷', '人工复核', '详情', '作废'])
  })

  it('says when HR changed the recommendation', () => {
    show(graded({ ai_recommendation: '谨慎', grade_result: { ...grade, recommendation: '谨慎', recommendation_by: 'hr' } }))
    expect(screen.getByTestId('exam-recommendation')).toHaveTextContent('谨慎')
    expect(screen.getByText('HR 已调整')).toBeInTheDocument()
    expect(screen.queryByText('系统建议')).not.toBeInTheDocument()
  })

  it('shows the link that was just made once, with a field to copy it from', () => {
    show(sent(), { link: { url: 'http://x/public/exam/abc', copied: true } })
    const box = screen.getByTestId('exam-link-box')
    expect(within(box).getByText(/已生成并复制到剪贴板/)).toBeInTheDocument()
    expect(within(box).getByLabelText('笔试链接')).toHaveValue('http://x/public/exam/abc')
    expect(within(box).getByText(/只在这里显示一次/)).toBeInTheDocument()
  })

  it('asks for a manual copy when the clipboard did not take the link', () => {
    show(sent(), { link: { url: 'http://x/public/exam/abc', copied: false } })
    expect(screen.getByText(/没能复制到剪贴板，请手动复制/)).toBeInTheDocument()
  })

  it('is read-only for a viewer who may not edit: only "details" is left', () => {
    show(graded(), { canEdit: false })
    expect(buttons()).toEqual(['详情'])
  })

  it('waits while another call is on its way, and while this exam is being graded', () => {
    show(submitted(), { busy: true })
    expect(screen.getByRole('button', { name: 'AI 判卷' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '人工复核' })).toBeDisabled()
  })

  it('shows "grading..." on the exam being graded', () => {
    show(submitted(), { grading: true })
    expect(screen.getByRole('button', { name: '判卷中...' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '作废' })).toBeDisabled()
  })

  it('calls the handlers of its buttons', async () => {
    const h = show(graded())
    await userEvent.click(screen.getByRole('button', { name: '重新判卷' }))
    await userEvent.click(screen.getByRole('button', { name: '人工复核' }))
    await userEvent.click(screen.getByRole('button', { name: '详情' }))
    await userEvent.click(screen.getByRole('button', { name: '作废' }))
    expect([h.onGrade, h.onReview, h.onToggle, h.onDelete].map((f) => f.mock.calls.length)).toEqual([1, 1, 1, 1])
  })

  it('shows its detail only when opened', () => {
    show(exam(), { children: <p>详情内容</p> })
    expect(screen.queryByText('详情内容')).not.toBeInTheDocument()
  })

  it('shows its detail when it is expanded', () => {
    show(exam(), { expanded: true, children: <p>详情内容</p> })
    expect(screen.getByText('详情内容')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '收起' })).toHaveAttribute('aria-expanded', 'true')
  })
})

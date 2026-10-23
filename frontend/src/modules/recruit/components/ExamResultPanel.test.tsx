import { describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { grade, graded, submitted } from '../examTestData'
import type { ExamView } from '../examApi'
import { ExamResultPanel } from './ExamResultPanel'

const show = (e: ExamView, props: Partial<Parameters<typeof ExamResultPanel>[0]> = {}) => {
  const h = { onAdd: vi.fn(), onRemove: vi.fn() }
  renderWithProviders(<ExamResultPanel exam={e} interviewList={[]} canEdit busyQuestion={null} {...h} {...props} />)
  return h
}

describe('ExamResultPanel: the signals', () => {
  it('says nothing unusual was seen, and that signals are not a verdict', () => {
    show(submitted())
    const bar = screen.getByTestId('exam-signals')
    expect(bar).toHaveTextContent('诚信信号： 未发现异常')
    expect(bar).toHaveTextContent('用时 40 分钟')
    expect(bar).toHaveTextContent('不是作弊结论')
  })

  it('counts the switches, the large pastes and the exits from full screen', () => {
    show(submitted({ switch_count: 3, paste_count: 2, fullscreen_exits: 1 }))
    expect(screen.getByTestId('exam-signals')).toHaveTextContent('切屏 3 次 · 大段粘贴 2 次 · 退出全屏 1 次')
  })

  it('tells an automatic hand-in, a hand-in by the system, a late one and the mostly pasted questions', () => {
    show(submitted({ auto_submitted: true, late_seconds: 12, signals: { large_paste_questions: [2, 4] } }))
    const bar = screen.getByTestId('exam-signals')
    expect(bar).toHaveTextContent('超时自动交卷')
    expect(bar).toHaveTextContent('晚交 12 秒')
    expect(bar).toHaveTextContent('第 2、4 题')
  })

  it('tells a hand-in made by the system with the last saved answers (and not also "automatic")', () => {
    show(submitted({ auto_submitted: true, submit_kind: 'server_timeout' }))
    const bar = screen.getByTestId('exam-signals')
    expect(bar).toHaveTextContent('系统按最后保存的答案交卷')
    expect(bar).not.toHaveTextContent('超时自动交卷')
  })
})

describe('ExamResultPanel: before and after grading', () => {
  it('says the objective score and that the rest is not graded', () => {
    show(submitted())
    expect(screen.getByText(/客观题 20\/40，主观题尚未判卷/)).toBeInTheDocument()
    expect(screen.queryByTestId('exam-result-total')).not.toBeInTheDocument()
  })

  it('shows the total, the system suggestion, the dimensions, the words and who graded', () => {
    show(graded())
    expect(screen.getByTestId('exam-result-total')).toHaveTextContent('总分 72')
    expect(screen.getByText('系统建议')).toBeInTheDocument()
    expect(within(screen.getByTestId('exam-dimensions')).getByText('简历真实性核验 22/30')).toBeInTheDocument()
    expect(screen.getByText('基础扎实，项目细节略少。')).toBeInTheDocument()
    expect(screen.getByText('思路清晰')).toBeInTheDocument()
    expect(screen.getByText('缺少风险意识')).toBeInTheDocument()
    expect(screen.getByText(/判卷方式：AI 判卷 · fake-model/)).toBeInTheDocument()
  })

  it('shows what the system suggested when HR changed it', () => {
    show(graded({ grade_result: { ...grade, recommendation: '谨慎', recommendation_by: 'hr' } }))
    expect(screen.getByText('HR 已调整（系统建议：推荐进面）')).toBeInTheDocument()
  })

  it('shows an exam graded by hand as that', () => {
    show(graded({ grade_result: { ...grade, grader: 'manual', model: undefined } }))
    expect(screen.getByText(/判卷方式：HR 人工判卷/)).toBeInTheDocument()
  })
})

describe('ExamResultPanel: the follow-up questions', () => {
  it('adds a follow-up to the interview questions, and removes one that is there', async () => {
    const h = show(graded(), { interviewList: [{ question: '追问二：线上事故怎么复盘？', source: '笔试' }] })
    const list = screen.getByTestId('exam-followups')
    await userEvent.click(within(list).getByRole('button', { name: /把这道追问加入面试题：追问一/ }))
    expect(h.onAdd).toHaveBeenCalledWith('追问一：请讲讲你说的缓存策略。')
    await userEvent.click(within(list).getByRole('button', { name: /从面试题中移除：追问二/ }))
    expect(h.onRemove).toHaveBeenCalledWith('追问二：线上事故怎么复盘？')
    expect(within(list).getByText('已加入 ✓ 点击移除')).toBeInTheDocument()
  })

  it('shows the follow-ups without buttons to a viewer who may not edit', () => {
    show(graded(), { canEdit: false })
    expect(screen.getByText('追问一：请讲讲你说的缓存策略。')).toBeInTheDocument()
    expect(within(screen.getByTestId('exam-followups')).queryByRole('button')).not.toBeInTheDocument()
  })

  it('waits on the follow-up whose call is on its way', () => {
    show(graded(), { busyQuestion: '追问一：请讲讲你说的缓存策略。' })
    expect(screen.getByRole('button', { name: /把这道追问加入面试题：追问一/ })).toBeDisabled()
    expect(screen.getByRole('button', { name: /把这道追问加入面试题：追问二/ })).toBeEnabled()
  })
})

describe('ExamResultPanel: the shadow (only an administrator gets it)', () => {
  it('shows nothing about TypeSafe when the result has no shadow', () => {
    show(graded())
    expect(screen.queryByTestId('exam-shadow')).not.toBeInTheDocument()
  })

  it('shows the shadow as a record that changes nothing', () => {
    show(graded({ grade_result: { ...grade, shadow: { grader: 'typesafe', at: '2026-10-23T09:00:00Z', questions: [{ id: 3, got: 15, full: 30, llm_got: 22, needs_review: true, injection: 0.1 }] } } }))
    const box = screen.getByTestId('exam-shadow')
    expect(box).toHaveTextContent('仅管理员可见')
    expect(box).toHaveTextContent('不影响分数和推荐')
    expect(box).toHaveTextContent('第 3 题：TypeSafe 15/30，AI 22')
    expect(box).toHaveTextContent('需人工复核')
  })

  it('shows why the shadow failed', () => {
    show(graded({ grade_result: { ...grade, shadow: { grader: 'typesafe', at: '2026-10-23T09:00:00Z', error: 'RECRUIT_AI_FAILED' } } }))
    expect(screen.getByTestId('exam-shadow')).toHaveTextContent('影子评分失败：RECRUIT_AI_FAILED')
  })
})

import { describe, expect, it } from 'vitest'
import { screen, within } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { grade, paper } from '../examTestData'
import { ExamQuestionList } from './ExamQuestionList'

const answers = { 1: 'A', 2: ['A'], 3: '<b>我的做法</b>\n分两步', 4: '' }
const items = () => screen.getAllByTestId('exam-detail-question')

describe('ExamQuestionList', () => {
  it('shows the reference answer of a choice question and the scoring points of the others, before anything is handed in', () => {
    renderWithProviders(<ExamQuestionList paper={paper} answers={{}} grade={null} showAnswers={false} />)
    expect(items()).toHaveLength(4)
    expect(within(items()[0]).getByText('A. 甲')).toBeInTheDocument()
    expect(within(items()[0]).getByText(/参考答案：/)).toHaveTextContent('参考答案：A')
    expect(within(items()[1]).getByText(/参考答案：/)).toHaveTextContent('参考答案：A,C')
    expect(within(items()[2]).getByText('说明整体思路')).toBeInTheDocument()
    expect(within(items()[3]).getByText('指出问题所在')).toBeInTheDocument()
    expect(screen.queryByText('候选人作答')).not.toBeInTheDocument()
  })

  it('shows what the candidate answered, a wrong choice and a blank answer included', () => {
    renderWithProviders(<ExamQuestionList paper={paper} answers={answers} grade={null} showAnswers />)
    expect(items()[0]).toHaveTextContent('候选人作答A')
    expect(items()[1]).toHaveTextContent('候选人作答A') // multiple choice: only A, the reference has A and C
    expect(within(items()[3]).getByText('（未作答）')).toBeInTheDocument()
  })

  it('shows an answer as text, even when it is made of tags', () => {
    const { container } = renderWithProviders(<ExamQuestionList paper={paper} answers={answers} grade={null} showAnswers />)
    expect(screen.getAllByTestId('exam-answer-text')[0]).toHaveTextContent('<b>我的做法</b> 分两步')
    expect(container.querySelector('[data-testid="exam-answer-text"] b')).toBeNull()
  })

  it('shows the score of each question, the grader comment, HR change and the review flag', () => {
    const g = {
      ...grade,
      per_question: grade.per_question.map((q) => (q.id === 3 ? { ...q, got: 25, ai_got: 22, overridden: true, review_comment: '补充了风险' } : q)),
    }
    renderWithProviders(<ExamQuestionList paper={paper} answers={answers} grade={g} showAnswers />)
    expect(within(items()[0]).getByText('20/20 分')).toBeInTheDocument()
    expect(within(items()[2]).getByText('25/30 分')).toBeInTheDocument()
    expect(within(items()[2]).getByText('HR 已改分（原 22 分）')).toBeInTheDocument()
    expect(within(items()[2]).getByText('思路清晰，缺风险')).toBeInTheDocument()
    expect(within(items()[2]).getByText('HR 评语：补充了风险')).toBeInTheDocument()
    expect(within(items()[2]).getByText('需人工复核')).toBeInTheDocument()
  })

  it('says so when the paper has no questions (a row written by hand)', () => {
    renderWithProviders(<ExamQuestionList paper={{ ...paper, questions: [] }} answers={{}} grade={null} showAnswers={false} />)
    expect(screen.getByText('这套试卷没有题目')).toBeInTheDocument()
  })
})

import { describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { grade, graded, submitted } from '../examTestData'
import type { ExamView, ReviewExamRequest } from '../examApi'
import { ExamReviewDialog } from './ExamReviewDialog'

const show = (e: ExamView, save: (req: ReviewExamRequest) => Promise<ExamView> = () => Promise.resolve(graded())) => {
  const onSave = vi.fn(save)
  const onClose = vi.fn()
  renderWithProviders(<ExamReviewDialog exam={e} onClose={onClose} onSave={onSave} />)
  return { onSave, onClose }
}
const score = (n: number) => screen.getByLabelText(`第 ${n} 题得分`) as HTMLInputElement
const type = async (el: HTMLElement, text: string) => {
  await userEvent.clear(el)
  if (text) await userEvent.type(el, text)
}
const saveButton = () => screen.getByRole('button', { name: '保存' })
// antd keeps the clickable option in the popup and a hidden copy in the combobox's own listbox, so the option is
// taken the way the conventions describe: by the title the popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

describe('ExamReviewDialog: starting values', () => {
  it('starts a graded exam with the scores it has, and an exam not graded with the choice scores the code gives and no score for the others', () => {
    show(graded())
    expect([1, 2, 3, 4].map((n) => score(n).value)).toEqual(['20', '0', '22', '30'])
  })

  it('works out the choice scores of an exam that is not graded from the answers, and leaves the written ones empty', () => {
    show(submitted())
    // 1: A is right (20), 2: only A of A+C is wrong (0)
    expect([1, 2, 3, 4].map((n) => score(n).value)).toEqual(['20', '0', '', ''])
    expect(screen.getByText(/全部打完后，这套试卷会成为“已判卷”/)).toBeInTheDocument()
  })

  it('shows HR own score and comment where there is one, with the AI score beside it', () => {
    show(graded({ review: { questions: { 3: { got: 25, comment: '补充了风险' } } }, grade_result: { ...grade, per_question: grade.per_question.map((q) => (q.id === 3 ? { ...q, got: 25, ai_got: 22, overridden: true } : q)) } }))
    expect(score(3).value).toBe('25')
    expect(screen.getByLabelText('第 3 题评语')).toHaveValue('补充了风险')
    expect(screen.getByText(/AI 给 22 分/)).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: '撤销改分' })).toHaveLength(1)
  })

  it('says the choice questions are graded by the system', () => {
    show(graded())
    expect(screen.getAllByText(/选择题由系统判分/)).toHaveLength(2)
  })

  it('has nothing to save until something changed', () => {
    show(graded())
    expect(saveButton()).toBeDisabled()
  })
})

describe('ExamReviewDialog: scoring', () => {
  it('sends only the questions that were changed, with their comments', async () => {
    const { onSave } = show(graded())
    await type(score(3), '28')
    await type(screen.getByLabelText('第 3 题评语'), '  补充了风险  ')
    await userEvent.click(saveButton())
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1))
    expect(onSave).toHaveBeenCalledWith({ questions: { 3: { got: 28, comment: '补充了风险' } } })
  })

  it('refuses a score above the full score of the question, and one that is not a whole number', async () => {
    show(graded())
    await type(score(3), '31')
    expect(screen.getByText('请输入 0–30 的整数')).toBeInTheDocument()
    expect(saveButton()).toBeDisabled()
    await type(score(3), '2.5')
    expect(saveButton()).toBeDisabled()
    await type(score(3), '30')
    expect(saveButton()).toBeEnabled()
  })

  it('refuses a negative score', async () => {
    show(graded())
    await type(score(1), '-3')
    expect(saveButton()).toBeDisabled()
  })

  it('takes HR override of a question away with null', async () => {
    const { onSave } = show(graded({ review: { questions: { 3: { got: 25 } } }, grade_result: { ...grade, per_question: grade.per_question.map((q) => (q.id === 3 ? { ...q, got: 25, ai_got: 22, overridden: true } : q)) } }))
    await userEvent.click(screen.getByRole('button', { name: '撤销改分' }))
    expect(screen.getByText('保存后恢复为系统分')).toBeInTheDocument()
    await userEvent.click(saveButton())
    await waitFor(() => expect(onSave).toHaveBeenCalled())
    expect(onSave).toHaveBeenCalledWith({ questions: { 3: null } })
  })

  it('does not send a question again that was only looked at', async () => {
    const { onSave } = show(submitted())
    await type(score(3), '15')
    await type(score(4), '20')
    await userEvent.click(saveButton())
    await waitFor(() => expect(onSave).toHaveBeenCalled())
    expect(Object.keys(onSave.mock.calls[0][0].questions)).toEqual(['3', '4'])
  })
})

describe('ExamReviewDialog: the recommendation', () => {
  it('keeps the system suggestion by default and sends a recommendation only when it was changed', async () => {
    const { onSave } = show(graded())
    await userEvent.click(screen.getByRole('combobox', { name: '推荐结论' }))
    await pickOption('谨慎')
    await userEvent.click(saveButton())
    await waitFor(() => expect(onSave).toHaveBeenCalled())
    expect(onSave).toHaveBeenCalledWith({ questions: {}, recommendation: '谨慎' })
  })

  it('goes back to the system suggestion with an empty recommendation', async () => {
    const { onSave } = show(graded({ review: { recommendation: '谨慎' } }))
    // antd's combobox input carries no text: the chosen option is drawn next to it, in the select.
    expect(screen.getByRole('combobox', { name: '推荐结论' }).closest('.ant-select')).toHaveTextContent('谨慎')
    await userEvent.click(screen.getByRole('combobox', { name: '推荐结论' }))
    await pickOption('沿用系统建议')
    await userEvent.click(saveButton())
    await waitFor(() => expect(onSave).toHaveBeenCalled())
    expect(onSave).toHaveBeenCalledWith({ questions: {}, recommendation: '' })
  })
})

describe('ExamReviewDialog: the result', () => {
  it('shows the total and the suggestion the server worked out, and then only offers to close', async () => {
    const { onClose } = show(graded(), () => Promise.resolve(graded({ total_score: 80, grade_result: { ...grade, total_score: 80, recommendation: '推荐进面' } })))
    await type(score(3), '30')
    await userEvent.click(saveButton())
    expect(await screen.findByTestId('review-saved')).toHaveTextContent('已保存。总分 80 · 推荐进面')
    expect(screen.queryByRole('button', { name: '保存' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '关闭' }))
    expect(onClose).toHaveBeenCalled()
  })

  it('says when the exam still has written questions without a score', async () => {
    show(submitted(), () => Promise.resolve(submitted()))
    await type(score(3), '10')
    await userEvent.click(saveButton())
    expect(await screen.findByTestId('review-saved')).toHaveTextContent('还有简答题或代码题没有分数')
  })

  it('tells why the server refused, in words, and keeps what was typed', async () => {
    show(graded(), () => Promise.reject({ response: { status: 409, data: { error: { code: 'RECRUIT_EXAM_REVIEW_STATE' } } } }))
    await type(score(3), '10')
    await userEvent.click(saveButton())
    expect(await screen.findByText('候选人交卷后才能复核')).toBeInTheDocument()
    expect(score(3).value).toBe('10')
    expect(saveButton()).toBeEnabled()
  })

  it('says so when the call failed without an answer', async () => {
    show(graded(), () => Promise.reject(new Error('Network Error')))
    await type(score(3), '10')
    await userEvent.click(saveButton())
    expect(await screen.findByText('保存失败')).toBeInTheDocument()
  })

  it('cancels without saving', async () => {
    const { onSave, onClose } = show(graded())
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '取消' }))
    expect(onClose).toHaveBeenCalled()
    expect(onSave).not.toHaveBeenCalled()
  })
})

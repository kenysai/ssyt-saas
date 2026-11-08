import { describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { ExamGenerateForm } from './ExamGenerateForm'

const show = (props: Partial<Parameters<typeof ExamGenerateForm>[0]> = {}) => {
  const onGenerate = vi.fn()
  renderWithProviders(<ExamGenerateForm busy={false} onGenerate={onGenerate} {...props} />)
  return onGenerate
}
const field = (name: string) => screen.getByLabelText(name) as HTMLInputElement
const setNumber = async (name: string, value: string) => {
  const el = field(name)
  await userEvent.clear(el)
  if (value) await userEvent.type(el, value)
}

describe('ExamGenerateForm', () => {
  it("starts with rims' defaults: a medium paper of 3 single choices, 4 short answers and 1 code question, no limit", async () => {
    const onGenerate = show()
    expect(field('单选题')).toHaveValue(3)
    expect(field('多选题')).toHaveValue(0)
    expect(field('简答题')).toHaveValue(4)
    expect(field('代码题')).toHaveValue(1)
    expect(field('限时（分钟）')).toHaveValue(0)
    await userEvent.click(screen.getByRole('button', { name: 'AI 出题' }))
    expect(onGenerate).toHaveBeenCalledWith({ difficulty: '中级', single_choice: 3, multiple_choice: 0, short_answer: 4, code: 1, time_limit_minutes: 0 })
  })

  it('sends what was entered, the difficulty included', async () => {
    const onGenerate = show()
    await userEvent.click(screen.getByRole('combobox', { name: '难度' }))
    // antd draws the options twice: a hidden list for screen readers (role=option) and the items that take the click.
    await userEvent.click(screen.getByTitle('高级'))
    await setNumber('多选题', '2')
    await setNumber('限时（分钟）', '45')
    await userEvent.click(screen.getByRole('button', { name: 'AI 出题' }))
    expect(onGenerate).toHaveBeenCalledWith({ difficulty: '高级', single_choice: 3, multiple_choice: 2, short_answer: 4, code: 1, time_limit_minutes: 45 })
  })

  it('refuses a count out of range and says what the range is', async () => {
    const onGenerate = show()
    await setNumber('单选题', '21')
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeDisabled()
    expect(screen.getByText(/数量要在范围内/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'AI 出题' })) // a disabled button takes no click
    expect(onGenerate).not.toHaveBeenCalled()
  })

  it('refuses a blank box, since a blank is not a number', async () => {
    show()
    await setNumber('代码题', '')
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeDisabled()
  })

  it('warns when the counts add up to more than 30 questions', async () => {
    show()
    await setNumber('单选题', '20')
    await setNumber('多选题', '10')
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeDisabled()
    expect(screen.getByText('题目总数最多 30 题。')).toBeInTheDocument()
  })

  it('says what zero of everything means', async () => {
    show()
    for (const n of ['单选题', '简答题', '代码题']) await setNumber(n, '0')
    expect(screen.getByText('四种题型都是 0：由 AI 在 6–8 题里自行分配。')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeEnabled()
  })

  it('is off while a paper is being written, and says so', () => {
    show({ busy: true })
    expect(screen.getByRole('button', { name: '出题中...' })).toBeDisabled()
    expect(field('单选题')).toBeDisabled()
  })

  it('is off for a viewer who may not edit', () => {
    show({ disabled: true })
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeDisabled()
  })
})

import { describe, expect, it, vi } from 'vitest'
import { useState } from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ExamAnswer, ExamPublicQuestion } from '../examApi'
import { ExamQuestionInput } from './ExamQuestionInput'

const base = { id: 3, dimension: '基础知识', question: '题干 ' + '`x`', score: 8 }
const single: ExamPublicQuestion = { ...base, type: 'single_choice', options: ['A. 甲', 'B. 乙', 'C. 丙'] }
const multi: ExamPublicQuestion = { ...base, type: 'multiple_choice', options: ['A. 甲', 'B. 乙', 'C. 丙'] }
const short: ExamPublicQuestion = { ...base, type: 'short_answer' }
const code: ExamPublicQuestion = { ...base, type: 'code', language: 'python' }

describe('ExamQuestionInput', () => {
  it('shows the number, the dimension, the kind and the score of a question', () => {
    render(<ExamQuestionInput index={2} question={single} value={undefined} onChange={() => undefined} onPaste={() => undefined} />)
    expect(screen.getByText('3.')).toBeInTheDocument()
    expect(screen.getByText('基础知识 · 单选题 · 8 分')).toBeInTheDocument()
  })

  it('answers a single choice with the letter of the option', async () => {
    const onChange = vi.fn()
    render(<ExamQuestionInput index={0} question={single} value="A" onChange={onChange} onPaste={() => undefined} />)
    expect(screen.getByRole('radio', { name: 'A. 甲' })).toBeChecked()
    await userEvent.click(screen.getByRole('radio', { name: 'C. 丙' }))
    expect(onChange).toHaveBeenCalledWith('C')
  })

  it('answers a multiple choice with the sorted letters, and takes one away again', async () => {
    const onChange = vi.fn()
    render(<ExamQuestionInput index={0} question={multi} value={['C']} onChange={onChange} onPaste={() => undefined} />)
    expect(screen.getByRole('checkbox', { name: 'C. 丙' })).toBeChecked()
    await userEvent.click(screen.getByRole('checkbox', { name: 'A. 甲' }))
    expect(onChange).toHaveBeenLastCalledWith(['A', 'C'])
    await userEvent.click(screen.getByRole('checkbox', { name: 'C. 丙' }))
    expect(onChange).toHaveBeenLastCalledWith([])
  })

  it('has a text box for a short answer, and reports a paste with its length', async () => {
    const onChange = vi.fn()
    const onPaste = vi.fn()
    render(<ExamQuestionInput index={0} question={short} value="" onChange={onChange} onPaste={onPaste} />)
    const box = screen.getByPlaceholderText('请输入您的回答')
    await userEvent.type(box, 'a')
    expect(onChange).toHaveBeenCalledWith('a')
    fireEvent.paste(box, { clipboardData: { getData: () => '粘贴来的一段文字'.repeat(4) } })
    expect(onPaste).toHaveBeenCalledWith(32)
  })

  it('has a monospace box for code, named with its language, that writes two spaces on Tab and keeps the focus', async () => {
    let value = 'ab'
    const onChange = vi.fn((v: ExamAnswer) => { value = v as string })
    const { rerender } = render(<ExamQuestionInput index={0} question={code} value={value} onChange={onChange} onPaste={() => undefined} />)
    expect(screen.getByText('python')).toBeInTheDocument()
    const box = screen.getByPlaceholderText(/在这里写代码/) as HTMLTextAreaElement
    expect(box.style.fontFamily).toBe('monospace')
    box.focus()
    box.setSelectionRange(1, 1)
    await userEvent.keyboard('{Tab}')
    expect(onChange).toHaveBeenCalledWith('a  b')
    rerender(<ExamQuestionInput index={0} question={code} value={value} onChange={onChange} onPaste={() => undefined} />)
    expect(box).toHaveFocus()
  })

  it('keeps the caret after the two spaces for the very next key, however fast it comes (the caret is not set on a later frame)', async () => {
    function Box() {
      const [v, setV] = useState('def f(x):\n')
      return <ExamQuestionInput index={0} question={code} value={v} onChange={(x) => setV(x as string)} onPaste={() => undefined} />
    }
    render(<Box />)
    const box = screen.getByPlaceholderText(/在这里写代码/) as HTMLTextAreaElement
    await userEvent.click(box)
    await userEvent.keyboard('{Control>}{End}{/Control}')
    await userEvent.keyboard('{Tab}return x + 1')
    expect(box.value).toBe('def f(x):\n  return x + 1')
  })

  it('lets Tab leave the code box after Escape, for the keyboard user', async () => {
    const onChange = vi.fn()
    render(<ExamQuestionInput index={0} question={code} value="x" onChange={onChange} onPaste={() => undefined} />)
    screen.getByPlaceholderText(/在这里写代码/).focus()
    await userEvent.keyboard('{Escape}{Tab}')
    expect(onChange).not.toHaveBeenCalled()
  })

  it('has no text box for a choice question, so there is nothing to paste into', () => {
    render(<ExamQuestionInput index={0} question={single} value={undefined} onChange={() => undefined} onPaste={() => undefined} />)
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
  })
})

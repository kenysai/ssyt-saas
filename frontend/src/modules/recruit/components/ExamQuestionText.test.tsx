import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { ExamQuestionText } from './ExamQuestionText'

describe('ExamQuestionText', () => {
  it('shows a tag in a question as the characters it is made of, not as HTML', () => {
    const { container } = render(<ExamQuestionText text={'说明 <script>window.__pwned = 1</script> 与 <img src=x onerror="window.__pwned = 2"> 结束'} />)
    expect(screen.getByTestId('exam-question-text')).toHaveTextContent('<script>window.__pwned = 1</script>')
    expect(screen.getByTestId('exam-question-text')).toHaveTextContent('<img src=x onerror="window.__pwned = 2">')
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('img')).toBeNull()
    expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined()
  })

  it('shows markup inside a code fence and an inline code span as text too', () => {
    const { container } = render(<ExamQuestionText text={'看：`<b>x</b>`\n```html\n<iframe src="javascript:alert(1)"></iframe>\n```'} />)
    expect(container.querySelector('iframe')).toBeNull()
    expect(container.querySelector('b')).toBeNull()
    expect(screen.getByText('<b>x</b>').tagName).toBe('CODE')
    const block = container.querySelector('pre code')!
    expect(block.textContent).toBe('<iframe src="javascript:alert(1)"></iframe>')
  })

  it('renders prose, an inline code span and a fenced block with its language', () => {
    const { container } = render(<ExamQuestionText text={'调用 `f(1)` 的结果是？\n```python\ndef f(x):\n    return x + 1\n```'} />)
    expect(screen.getByText('f(1)').tagName).toBe('CODE')
    const pre = container.querySelector('pre')!
    expect(pre).toHaveAttribute('data-lang', 'python')
    expect(pre.textContent).toBe('def f(x):\n    return x + 1')
  })

  it('does not drop text that comes after an unclosed fence', () => {
    const { container } = render(<ExamQuestionText text={'前文\n```\n没有结束的代码'} />)
    expect(container.querySelector('pre')!.textContent).toBe('没有结束的代码')
    expect(screen.getByText('前文')).toBeInTheDocument()
  })
})

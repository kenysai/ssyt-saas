import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Text } from './Text'

// A page's first line must start where the panel's padding puts it. The browser's own margins on
// headings and paragraphs would push it down; the type scale is the only spacing there is.
describe('Text', () => {
  it('leaves no browser margin on a heading or a paragraph', () => {
    render(
      <>
        <Text variant="h5">标题</Text>
        <Text variant="body2">正文</Text>
      </>,
    )
    const heading = screen.getByRole('heading', { name: '标题' })
    expect(heading.tagName).toBe('H5')
    expect(getComputedStyle(heading).marginTop).toBe('0px')
    expect(getComputedStyle(screen.getByText('正文')).marginTop).toBe('0px')
  })

  it('keeps gutterBottom as the only bottom margin', () => {
    render(
      <Text variant="body2" gutterBottom>
        说明
      </Text>,
    )
    expect(getComputedStyle(screen.getByText('说明')).marginBottom).not.toBe('0px')
  })
})

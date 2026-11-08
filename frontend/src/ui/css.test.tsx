import { describe, expect, it, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Box, Text } from './index'
import { resetSxCache, sxClass } from './css'

// The raw stylesheet text: jsdom re-formats parsed rules (spaces, rgb()), and the
// assertions below are about what we generate.
function rules(): string {
  return document.querySelector('style[data-ui-styles]')?.textContent ?? ''
}

beforeEach(() => resetSxCache())

describe('sx compilation', () => {
  it('turns spacing shorthands into pixels at the 8px unit', () => {
    sxClass({ p: 2, mx: 1, gap: 1.5 })
    expect(rules()).toContain('padding:16px')
    expect(rules()).toContain('margin-left:8px')
    expect(rules()).toContain('margin-right:8px')
    expect(rules()).toContain('gap:12px')
  })

  it('resolves palette paths and keeps numbers unitless where they have no unit', () => {
    sxClass({ color: 'text.secondary', bgcolor: 'grey.50', fontWeight: 600, width: 96 })
    expect(rules()).toContain('color:#71717A')
    expect(rules()).toContain('background-color:#FAFAFA')
    expect(rules()).toContain('font-weight:600')
    expect(rules()).toContain('width:96px')
  })

  it('scales borderRadius with the shape radius, like the theme does', () => {
    const className = sxClass({ borderRadius: 1 })
    expect(rules()).toContain('border-radius:6px')
    expect(className).toMatch(/^ui-/)
  })

  it('draws a numeric border as a hairline of the current colour', () => {
    sxClass({ border: 1, borderTop: 1, borderColor: 'divider' })
    const css = rules()
    expect(css).toContain('border:1px solid')
    expect(css).toContain('border-top:1px solid')
    expect(css).toContain('border-color:#E4E4E7')
  })

  it('expands nested selectors against the generated class', () => {
    const className = sxClass({ '&:hover': { bgcolor: 'grey.50' }, '& .row': { color: 'text.disabled' } })
    const css = rules()
    expect(css).toContain(`.${className}:hover`)
    expect(css).toContain(`.${className} .row`)
  })

  it('turns breakpoint arrays into min-width media queries', () => {
    sxClass({ width: [100, 200] })
    const css = rules()
    expect(css).toContain('width:100px')
    expect(css).toContain('@media (min-width:600px)')
    expect(css).toContain('width:200px')
  })

  it('turns breakpoint objects into a base value and min-width media queries', () => {
    sxClass({ p: { xs: 1.5, sm: 2, md: 3 } })
    const css = rules()
    expect(css).toContain('padding:12px')
    expect(css).toContain('@media (min-width:600px)')
    expect(css).toContain('@media (min-width:900px)')
    expect(css).toContain('padding:24px')
  })

  it('leaves out the base value when a breakpoint object starts above xs', () => {
    const className = sxClass({ mt: { md: 2 } })
    const css = rules()
    expect(css).toContain(`@media (min-width:900px){.${className}{margin-top:16px}}`)
    // nothing is declared for the widths below md
    expect(css.trim().startsWith('@media')).toBe(true)
  })

  it('reuses one class for identical styles and a new one for different styles', () => {
    expect(sxClass({ p: 1 })).toBe(sxClass({ p: 1 }))
    expect(sxClass({ p: 1 })).not.toBe(sxClass({ p: 2 }))
  })

  it('keeps unknown values untouched so CSS can decide', () => {
    sxClass({ display: 'flex', overflowX: 'auto' })
    expect(rules()).toContain('overflow-x:auto')
  })
})

describe('Box and Text', () => {
  it('Box renders the element asked for, with its class and the sx class', () => {
    render(<Box component="section" aria-label="panel" className="extra" sx={{ p: 1 }}>content</Box>)
    const panel = screen.getByLabelText('panel')
    expect(panel.tagName).toBe('SECTION')
    expect(panel.className).toContain('extra')
    expect(panel.className).toMatch(/ui-/)
  })

  it('Text renders the semantic element of the variant and keeps the type scale', () => {
    render(<Text variant="h5" color="text.secondary">标题</Text>)
    const heading = screen.getByRole('heading', { name: '标题' })
    expect(heading.tagName).toBe('H5')
    expect(heading.className).toMatch(/ui-/)
  })

  it('Text keeps the paragraph/span mapping of the smaller variants', () => {
    const { rerender } = render(<Text variant="body2">正文</Text>)
    expect(screen.getByText('正文').tagName).toBe('P')
    rerender(<Text variant="caption">说明</Text>)
    expect(screen.getByText('说明').tagName).toBe('SPAN')
  })
})

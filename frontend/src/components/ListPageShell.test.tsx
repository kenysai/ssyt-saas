import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { ListPageShell } from './ListPageShell'
import { PageToolbar } from './PageToolbar'
import { SelectionBar } from './SelectionBar'

describe('ListPageShell', () => {
  it('shows the filters and the actions in the header row, and the children below it', () => {
    renderWithProviders(
      <ListPageShell filters={<input aria-label="搜索" />} actions={<button>新建</button>}>
        <p>表格</p>
      </ListPageShell>,
    )
    expect(screen.getByRole('textbox', { name: '搜索' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '新建' })).toBeInTheDocument()
    expect(screen.getByText('表格')).toBeInTheDocument()
  })

  it('has no header row without filters and actions', () => {
    renderWithProviders(<ListPageShell><p>表格</p></ListPageShell>)
    expect(screen.getByText('表格')).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
  })

  // The layout's panel pads the page; a shell that padded too would double it (see e2e/layout-padding.spec.ts).
  it('adds no padding of its own around the header row or the content', () => {
    renderWithProviders(
      <ListPageShell filters={<input aria-label="搜索" />}>
        <p>表格</p>
      </ListPageShell>,
    )
    for (const el of [screen.getByTestId('list-page-header'), screen.getByText('表格').parentElement]) {
      const style = getComputedStyle(el as HTMLElement)
      expect([style.paddingLeft, style.paddingRight, style.paddingTop].map(parseFloat)).toEqual([0, 0, 0])
    }
  })

  // A horizontal filter strip clips its padding box, so the controls keep their focus ring
  // inside it: the strip leaves a few pixels of padding (cancelled by a negative margin) and
  // its children must never shrink, otherwise a select would collapse instead of scrolling.
  it('reserves clearance on the scrollable filter strip and keeps every control at its own width', () => {
    const { unmount } = renderWithProviders(
      <ListPageShell filters={<input aria-label="搜索" />}>
        <p>表格</p>
      </ListPageShell>,
    )
    const shellStrip = screen.getByTestId('list-page-filters')
    const shellStyle = getComputedStyle(shellStrip)
    expect(parseFloat(shellStyle.paddingTop)).toBeGreaterThan(0)
    expect(parseFloat(shellStyle.marginTop)).toBe(-parseFloat(shellStyle.paddingTop))
    expect(shellStyle.overflowX).toBe('auto')
    expect(getComputedStyle(screen.getByRole('textbox', { name: '搜索' })).flexShrink).toBe('0')
    unmount()

    renderWithProviders(<PageToolbar filters={<input aria-label="搜索" />} />)
    const toolbarStrip = screen.getByTestId('page-toolbar-filters')
    const toolbarStyle = getComputedStyle(toolbarStrip)
    expect(parseFloat(toolbarStyle.paddingTop)).toBeGreaterThan(0)
    expect(parseFloat(toolbarStyle.marginTop)).toBe(-parseFloat(toolbarStyle.paddingTop))
    expect(getComputedStyle(screen.getByRole('textbox', { name: '搜索' })).flexShrink).toBe('0')
  })

  // The page named itself nowhere: the panel opened on the filter row, at body size.
  it('names the page from the route, as a page heading', () => {
    renderWithProviders(
      <ListPageShell filters={<input aria-label="搜索" />}>
        <p>表格</p>
      </ListPageShell>,
      { route: '/employees' },
    )
    expect(screen.getByRole('heading', { level: 1, name: '员工管理' })).toBeInTheDocument()
  })

  // A list that is one tab of another page must not repeat the enclosing page's title.
  it('leaves the title to the page above when showTitle is off', () => {
    renderWithProviders(
      <ListPageShell showTitle={false} filters={<input aria-label="搜索" />}>
        <p>表格</p>
      </ListPageShell>,
      { route: '/employees' },
    )
    expect(screen.queryByRole('heading', { level: 1 })).not.toBeInTheDocument()
  })

  it('renders the selectionBar only when count > 0 and triggers onClear', async () => {
    const onClear = vi.fn()
    const { rerender } = renderWithProviders(
      <ListPageShell
        filters={<input aria-label="搜索" />}
        selectionBar={<SelectionBar count={0} onClear={onClear}><button>批量删除</button></SelectionBar>}
      >
        <p>表格</p>
      </ListPageShell>,
    )
    expect(screen.queryByText(/已选/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '批量删除' })).not.toBeInTheDocument()

    rerender(
      <ListPageShell
        filters={<input aria-label="搜索" />}
        selectionBar={<SelectionBar count={3} onClear={onClear}><button>批量删除</button></SelectionBar>}
      >
        <p>表格</p>
      </ListPageShell>,
    )
    expect(screen.getByText('已选择 3 项')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '批量删除' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '取消选择' }))
    expect(onClear).toHaveBeenCalledTimes(1)
  })
})

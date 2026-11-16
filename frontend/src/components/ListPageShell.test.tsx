import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { FilterBar } from './antd/FilterBar'
import { ListPageShell } from './ListPageShell'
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

  // A filter names itself inside the control (see FilterControls.tsx), which makes the row wider than it used to be.
  // It wraps instead of clipping: a control that no longer fits moves to the next line, so no filter is scrolled
  // out of sight, and the children must never shrink either (a select would collapse, not fit). One component draws
  // this row for every shell, so the shell and a bare FilterBar are checked against the same strip.
  it('wraps a filter strip that no longer fits, and keeps every control at its own width', () => {
    const { unmount } = renderWithProviders(
      <ListPageShell filters={<input aria-label="搜索" />}>
        <p>表格</p>
      </ListPageShell>,
    )
    const shellStrip = getComputedStyle(screen.getByTestId('list-page-filters'))
    expect(shellStrip.flexWrap).toBe('wrap')
    expect(parseFloat(shellStrip.paddingTop)).toBe(0) // no clip, so no clearance trick
    expect(getComputedStyle(screen.getByRole('textbox', { name: '搜索' })).flexShrink).toBe('0')
    unmount()

    renderWithProviders(<FilterBar filters={<input aria-label="搜索" />} />)
    const barStrip = getComputedStyle(screen.getByTestId('list-page-filters'))
    expect(barStrip.flexWrap).toBe('wrap')
    expect(parseFloat(barStrip.paddingTop)).toBe(0)
    expect(getComputedStyle(screen.getByRole('textbox', { name: '搜索' })).flexShrink).toBe('0')
  })

  // The page used to repeat its own name at the top of the panel, one line under the AppBar breadcrumb that
  // already names it. The panel opens on the filter row instead.
  it('renders no page title of its own, in the route or with a label', () => {
    renderWithProviders(
      <ListPageShell filters={<input aria-label="搜索" />}>
        <p>表格</p>
      </ListPageShell>,
      { route: '/employees' },
    )
    expect(screen.queryByRole('heading')).not.toBeInTheDocument()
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

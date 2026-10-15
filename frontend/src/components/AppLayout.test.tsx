import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { AppLayout } from './AppLayout'

function BrokenPage(): never {
  throw new TypeError('object is not iterable')
}

beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: 'Tester', roles: ['admin'] }, menus: [], permissions: [] })
})
afterEach(() => vi.restoreAllMocks())

describe('AppLayout', () => {
  it('keeps the layout and tells the user when the routed page throws, instead of a white screen', () => {
    renderWithProviders(
      <Routes>
        <Route element={<AppLayout />}>
          <Route path="*" element={<BrokenPage />} />
        </Route>
      </Routes>,
      { route: '/anything' },
    )
    expect(screen.getByText('页面出错了')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重新加载' })).toBeInTheDocument()
    expect(screen.getAllByRole('navigation').length).toBeGreaterThanOrEqual(2) // the breadcrumb and the side menu are still there
  })

  describe('the allocation sub-menu', () => {
    const at = (route: string) =>
      renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route },
      )

    it('lists the overview and the change history, and selects only the change history on its page', () => {
      at('/allocation/changes')
      expect(screen.getByRole('button', { name: '分配概览' })).not.toHaveClass('Mui-selected')
      expect(screen.getByRole('button', { name: '变更记录' })).toHaveClass('Mui-selected')
      // the breadcrumb names the page under the allocation entry
      const crumbs = screen.getAllByRole('navigation')[0]
      expect(crumbs).toHaveTextContent('人员分配')
      expect(crumbs).toHaveTextContent('变更记录')
    })

    it('selects only the overview on /allocation itself', () => {
      at('/allocation')
      expect(screen.getByRole('button', { name: '分配概览' })).toHaveClass('Mui-selected')
      expect(screen.getByRole('button', { name: '变更记录' })).not.toHaveClass('Mui-selected')
    })
  })
})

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
})

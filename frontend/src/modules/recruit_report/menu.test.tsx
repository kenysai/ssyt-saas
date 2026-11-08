import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { Route, Routes } from 'react-router-dom'
import { AppLayout } from '@/components/AppLayout'
import { useAuthStore } from '@/store/authStore'
import { renderWithProviders } from '@/test/render'

beforeEach(() => vi.spyOn(console, 'error').mockImplementation(() => {}))
afterEach(() => vi.restoreAllMocks())

const at = (permissions: string[], roles: string[] = ['hr'], route = '/hr/candidates') => {
  useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: 'T', roles }, menus: ['menu:hr'], permissions })
  return renderWithProviders(
    <Routes>
      <Route element={<AppLayout />}>
        <Route path="*" element={<div>page</div>} />
      </Route>
    </Routes>,
    { route },
  )
}

describe('the dashboard entry of the recruiting menu', () => {
  it('is listed for who holds recruit:report', () => {
    at(['recruit:view', 'recruit:report'])
    expect(screen.getByRole('button', { name: '数据大屏' })).toBeInTheDocument()
  })

  it('is not listed without it, and the rest of the menu is', () => {
    at(['recruit:view'])
    expect(screen.getByRole('button', { name: '候选人管理' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '数据大屏' })).not.toBeInTheDocument()
  })

  it('is listed for an administrator whose permission list is empty', () => {
    at([], ['admin'])
    expect(screen.getByRole('button', { name: '数据大屏' })).toBeInTheDocument()
  })

  it('is the first entry of the recruiting menu, and is the selected one on its page', () => {
    at(['recruit:view', 'recruit:report'], ['hr'], '/hr/overview')
    const entries = screen.getAllByRole('button').map((b) => b.textContent)
    expect(entries.indexOf('数据大屏')).toBeGreaterThan(-1)
    expect(entries.indexOf('数据大屏')).toBeLessThan(entries.indexOf('候选人管理'))
    expect(screen.getByRole('button', { name: '数据大屏' })).toHaveAttribute('aria-current', 'page')
  })
})

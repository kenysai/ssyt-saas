import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { authApi } from '@/api/client'
import { useAuthStore } from '@/store/authStore'
import { MockIdentitySwitcher } from './MockIdentitySwitcher'

const roles = [
  { code: 'admin', name: '系统管理员' },
  { code: 'finance', name: '财务' },
]

const signInWith = (token: string) =>
  useAuthStore.setState({ token, isAuthenticated: true, user: { user_id: 'u', name: 'U', roles: ['admin'] } })

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ token: null, user: null, menus: [], permissions: [] })
  localStorage.clear()
})

describe('MockIdentitySwitcher', () => {
  it('shows nothing for a real sign-in and never asks the server for roles', () => {
    const spy = vi.spyOn(authApi, 'mockRoles')
    signInWith('a.real.jwt')
    const { container } = renderWithProviders(<MockIdentitySwitcher rail={false} />)
    expect(container).toBeEmptyDOMElement()
    expect(spy).not.toHaveBeenCalled()
  })

  it('shows nothing when the server has no mock login (404)', async () => {
    vi.spyOn(authApi, 'mockRoles').mockRejectedValue(new Error('404'))
    signInWith('mock-dev-token')
    const { container } = renderWithProviders(<MockIdentitySwitcher rail={false} />)
    await waitFor(() => expect(authApi.mockRoles).toHaveBeenCalled())
    expect(container).toBeEmptyDOMElement()
  })

  it('names the current role and switches to another by changing the token', async () => {
    vi.spyOn(authApi, 'mockRoles').mockResolvedValue({ success: true, data: roles })
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    const loadUserMenus = vi.fn().mockResolvedValue(undefined)
    useAuthStore.setState({ loadUserMenus })
    signInWith('mock-dev-token')

    renderWithProviders(<MockIdentitySwitcher rail={false} />)
    const button = await screen.findByRole('button', { name: '切换身份' })
    expect(button).toHaveTextContent('系统管理员') // the bare token is the administrator

    await userEvent.click(button)
    await userEvent.click(await screen.findByRole('menuitem', { name: '财务' }))

    await waitFor(() => expect(assign).toHaveBeenCalledWith('/'))
    expect(useAuthStore.getState().token).toBe('mock-dev-token:finance')
    expect(localStorage.getItem('access_token')).toBe('mock-dev-token:finance')
    expect(useAuthStore.getState().user).toMatchObject({ user_id: 'mock_finance', name: 'Mock · 财务', roles: ['finance'] })
    expect(loadUserMenus).toHaveBeenCalled() // the new role's menus load before the page reloads
    vi.unstubAllGlobals()
  })

  it('does nothing when the current role is chosen again', async () => {
    vi.spyOn(authApi, 'mockRoles').mockResolvedValue({ success: true, data: roles })
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    signInWith('mock-dev-token:finance')

    renderWithProviders(<MockIdentitySwitcher rail={false} />)
    const button = await screen.findByRole('button', { name: '切换身份' })
    expect(button).toHaveTextContent('财务')
    await userEvent.click(button)
    await userEvent.click(await screen.findByRole('menuitem', { name: '财务' }))
    expect(assign).not.toHaveBeenCalled()
    vi.unstubAllGlobals()
  })
})

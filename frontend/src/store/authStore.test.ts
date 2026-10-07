import { beforeEach, describe, expect, it } from 'vitest'
import { useAuthStore } from './authStore'

const user = (roles?: string[]) => ({ user_id: 'u1', name: 'U', roles })

describe('authStore', () => {
  beforeEach(() => {
    useAuthStore.getState().logout()
  })

  it('admin has every menu and permission', () => {
    useAuthStore.getState().login('t', 'r', user(['admin']))
    expect(useAuthStore.getState().hasMenu('menu:anything')).toBe(true)
    expect(useAuthStore.getState().hasPermission('x:y')).toBe(true)
  })

  it('non-admin is limited to granted menus/permissions', () => {
    const s = useAuthStore.getState()
    s.login('t', 'r', user(['viewer']))
    s.setMenus(['menu:employees'])
    s.setPermissions(['employee:read'])
    expect(useAuthStore.getState().hasMenu('menu:employees')).toBe(true)
    expect(useAuthStore.getState().hasMenu('menu:reports')).toBe(false)
    expect(useAuthStore.getState().hasPermission('employee:read')).toBe(true)
    expect(useAuthStore.getState().hasPermission('employee:delete')).toBe(false)
  })

  it('logout clears the session and storage', () => {
    useAuthStore.getState().login('t', 'r', user(['viewer']))
    useAuthStore.getState().logout()
    expect(useAuthStore.getState().isAuthenticated).toBe(false)
    expect(localStorage.getItem('access_token')).toBeNull()
  })
})

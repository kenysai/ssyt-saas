import { create } from 'zustand'
import { apiClient } from '@/api/client'

interface User {
  user_id: string
  employee_id?: number
  name: string
  avatar?: string
  roles?: string[]
}

interface AuthState {
  isAuthenticated: boolean
  user: User | null
  token: string | null
  refreshToken: string | null
  menus: string[]  // User's allowed menu permissions
  permissions: string[]  // User's all permissions
  login: (token: string, refreshToken: string, user: User) => void
  logout: () => void
  updateUser: (user: User) => void
  setMenus: (menus: string[]) => void
  setPermissions: (permissions: string[]) => void
  loadUserMenus: () => Promise<void>
  hasMenu: (menuCode: string) => boolean
  hasPermission: (permCode: string) => boolean
}

export const useAuthStore = create<AuthState>((set, get) => ({
  isAuthenticated: !!localStorage.getItem('access_token'),
  user: JSON.parse(localStorage.getItem('user') || 'null'),
  token: localStorage.getItem('access_token'),
  refreshToken: localStorage.getItem('refresh_token'),
  menus: JSON.parse(localStorage.getItem('user_menus') || '[]'),
  permissions: JSON.parse(localStorage.getItem('user_permissions') || '[]'),

  login: (token: string, refreshToken: string, user: User) => {
    localStorage.setItem('access_token', token)
    localStorage.setItem('refresh_token', refreshToken)
    localStorage.setItem('user', JSON.stringify(user))
    set({ isAuthenticated: true, token, refreshToken, user })
  },

  logout: () => {
    localStorage.removeItem('access_token')
    localStorage.removeItem('refresh_token')
    localStorage.removeItem('user')
    localStorage.removeItem('user_menus')
    localStorage.removeItem('user_permissions')
    set({
      isAuthenticated: false,
      token: null,
      refreshToken: null,
      user: null,
      menus: [],
      permissions: [],
    })
  },

  updateUser: (user: User) => {
    localStorage.setItem('user', JSON.stringify(user))
    set({ user })
  },

  setMenus: (menus: string[]) => {
    localStorage.setItem('user_menus', JSON.stringify(menus))
    set({ menus })
  },

  setPermissions: (permissions: string[]) => {
    localStorage.setItem('user_permissions', JSON.stringify(permissions))
    set({ permissions })
  },

  loadUserMenus: async () => {
    try {
      const [menusRes, permsRes] = await Promise.all([
        apiClient.get('/api/auth/me/menus') as Promise<{ success: boolean; data?: { menus: string[] } }>,
        apiClient.get('/api/auth/me/permissions') as Promise<{ success: boolean; data?: { permissions: string[] } }>,
      ])

      if (menusRes.success && menusRes.data) {
        get().setMenus(menusRes.data.menus || [])
      }
      if (permsRes.success && permsRes.data) {
        get().setPermissions(permsRes.data.permissions || [])
      }
    } catch (error) {
      console.error('Failed to load user menus:', error)
    }
  },

  hasMenu: (menuCode: string) => {
    const { menus, user } = get()
    // Admin role has all menus
    if (user?.roles?.includes('admin')) return true
    return menus.includes(menuCode)
  },

  hasPermission: (permCode: string) => {
    const { permissions, user } = get()
    // Admin role has all permissions
    if (user?.roles?.includes('admin')) return true
    return permissions.includes(permCode)
  },
}))

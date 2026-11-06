import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Types
export interface User {
  id: string
  employee_id?: number
  employee_name?: string
  name: string
  avatar?: string
  status: string
  auth_type: 'local' | 'wework'
  username?: string
  passkey_count?: number // only in the user list
  last_login_at?: string
  created_at: string
  updated_at: string
  roles: Role[]
  employee?: {
    id: number
    name: string
    employee_no: string
  }
}

export interface Role {
  id: number
  code: string
  name: string
  description?: string
  menu_codes?: string[]
  is_system: boolean
  data_scope: string // 'all' | 'department' | 'own'
  recruit_data_scope: string // 'all' | 'department' | 'own': whose candidates the recruitment pages show
  project_data_scope: string // 'bu' | 'own': which projects the project pages show (people are data_scope)
}

// A sidebar menu as the role editor offers it. `needs` lists what a role must also hold for the page behind it to
// load: each inner list is satisfied by any one of its permissions.
export interface MenuDef {
  code: string
  name: string
  needs: string[][] | null
}

export interface Permission {
  id: number
  code: string
  name: string
  resource: string
  action: string
  parent_code?: string
  description?: string
}

// API
export const userApi = {
  listUsers: async (params?: {
    status?: string
    role_code?: string
    search?: string
    sort?: string
    order?: 'asc' | 'desc'
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<User>>> => {
    const query = new URLSearchParams()
    if (params?.status) query.set('status', params.status)
    if (params?.role_code) query.set('role_code', params.role_code)
    if (params?.search) query.set('search', params.search)
    if (params?.sort) query.set('sort', params.sort)
    if (params?.order) query.set('order', params.order)
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/users?${query}`) as Promise<ApiResponse<PaginatedResponse<User>>>
  },

  getUser: async (id: string): Promise<ApiResponse<User>> => {
    return apiClient.get(`/api/users/${id}`) as Promise<ApiResponse<User>>
  },

  createUser: async (data: {
    id?: string
    employee_id?: number
    name: string
    avatar?: string
    username?: string
  }): Promise<ApiResponse<User>> => {
    return apiClient.post('/api/users', data) as Promise<ApiResponse<User>>
  },

  // Issue (or re-issue) the one-time activation link for an account. The earlier unused
  // link stops working. The link is shown once; only its hash is kept on the server.
  createInvitation: async (id: string): Promise<ApiResponse<{ url: string; path: string; expires_at: string }>> => {
    return apiClient.post(`/api/users/${id}/invitation`) as Promise<ApiResponse<{ url: string; path: string; expires_at: string }>>
  },

  updateUser: async (id: string, data: {
    employee_id?: number | null
    name?: string
    avatar?: string
    status?: string
  }): Promise<ApiResponse<User>> => {
    return apiClient.put(`/api/users/${id}`, data) as Promise<ApiResponse<User>>
  },

  deleteUser: async (id: string): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/users/${id}`) as Promise<ApiResponse<null>>
  },

  setUserRoles: async (userId: string, roleIds: number[]): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/users/${userId}/roles`, { role_ids: roleIds }) as Promise<ApiResponse<null>>
  },

  getUserMenus: async (userId: string): Promise<ApiResponse<{ menus: string[] }>> => {
    return apiClient.get(`/api/users/${userId}/menus`) as Promise<ApiResponse<{ menus: string[] }>>
  },

  getUserPermissions: async (userId: string): Promise<ApiResponse<{ permissions: string[] }>> => {
    return apiClient.get(`/api/users/${userId}/permissions`) as Promise<ApiResponse<{ permissions: string[] }>>
  },

  listRoles: async (): Promise<ApiResponse<{ items: Role[]; total: number }>> => {
    return apiClient.get('/api/roles') as Promise<ApiResponse<{ items: Role[]; total: number }>>
  },

  getRole: async (id: number): Promise<ApiResponse<Role>> => {
    return apiClient.get(`/api/roles/${id}`) as Promise<ApiResponse<Role>>
  },

  createRole: async (data: {
    code: string
    name: string
    description?: string
    menu_codes: string[]
    data_scope?: string
    recruit_data_scope?: string
    project_data_scope?: string
  }): Promise<ApiResponse<Role>> => {
    return apiClient.post('/api/roles', data) as Promise<ApiResponse<Role>>
  },

  updateRole: async (id: number, data: {
    name?: string
    description?: string
    menu_codes?: string[]
    data_scope?: string
    recruit_data_scope?: string
    project_data_scope?: string
  }): Promise<ApiResponse<Role>> => {
    return apiClient.put(`/api/roles/${id}`, data) as Promise<ApiResponse<Role>>
  },

  deleteRole: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/roles/${id}`) as Promise<ApiResponse<null>>
  },

  // The sidebar's menus: the one list of menu codes a role can be given.
  listMenus: async (): Promise<ApiResponse<MenuDef[]>> => {
    return apiClient.get('/api/menus') as Promise<ApiResponse<MenuDef[]>>
  },

  listPermissions: async (): Promise<ApiResponse<{ items: Permission[] }>> => {
    return apiClient.get('/api/permissions') as Promise<ApiResponse<{ items: Permission[] }>>
  },

  getRolePermissions: async (roleId: number): Promise<ApiResponse<{ permission_codes: string[] }>> => {
    return apiClient.get(`/api/roles/${roleId}/permissions`) as Promise<ApiResponse<{ permission_codes: string[] }>>
  },

  setRolePermissions: async (roleId: number, permission_codes: string[]): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/roles/${roleId}/permissions`, { permission_codes }) as Promise<ApiResponse<null>>
  },
}

// ── Personal settings ─────────────────────────────────────────────────────
export interface MeProfile {
  id: string
  name: string
  username?: string
  auth_type: 'local' | 'wework'
  wecom_user_id: string | null
  avatar?: string
  employee_id?: number
}

export const meApi = {
  getProfile: (): Promise<ApiResponse<MeProfile>> =>
    apiClient.get('/api/auth/me/profile') as Promise<ApiResponse<MeProfile>>,

  bindWecom: (code: string): Promise<ApiResponse<{ wecom_user_id: string }>> =>
    apiClient.post('/api/auth/me/wecom/bind', { code }) as Promise<ApiResponse<{ wecom_user_id: string }>>,

  unbindWecom: (): Promise<ApiResponse<null>> =>
    apiClient.delete('/api/auth/me/wecom/bind') as Promise<ApiResponse<null>>,
}

// ── Passkey management ─────────────────────────────────────────────────────
export interface PasskeyInfo {
  id: number
  name: string
  credential_id: string
  created_at: string
  last_used_at: string | null
}

export const passkeyApi = {
  list: (): Promise<ApiResponse<PasskeyInfo[]>> =>
    apiClient.get('/api/auth/passkey') as Promise<ApiResponse<PasskeyInfo[]>>,

  registerBegin: (): Promise<ApiResponse<unknown>> =>
    apiClient.post('/api/auth/passkey/register/begin', {}) as Promise<ApiResponse<unknown>>,

  registerFinish: (credential: unknown, name: string): Promise<ApiResponse<{ message: string }>> =>
    apiClient.post('/api/auth/passkey/register/finish', { credential, name }) as Promise<ApiResponse<{ message: string }>>,

  delete: (id: number): Promise<ApiResponse<null>> =>
    apiClient.delete(`/api/auth/passkey/${id}`) as Promise<ApiResponse<null>>,

  loginBegin: (): Promise<ApiResponse<{ options: unknown; challenge: string }>> =>
    apiClient.post('/api/auth/passkey/login/begin', {}) as Promise<ApiResponse<{ options: unknown; challenge: string }>>,

  loginFinish: (challenge: string, assertion: unknown): Promise<ApiResponse<{ access_token: string; refresh_token: string; user: unknown }>> =>
    apiClient.post('/api/auth/passkey/login/finish', { challenge, assertion }) as Promise<ApiResponse<{ access_token: string; refresh_token: string; user: unknown }>>,
}

// Public: the person opening an activation link has no session yet.
export const activationApi = {
  preview: (token: string): Promise<ApiResponse<{ name: string; username?: string; expires_at: string }>> =>
    apiClient.get(`/api/auth/activate/${encodeURIComponent(token)}`) as Promise<ApiResponse<{ name: string; username?: string; expires_at: string }>>,

  begin: (token: string): Promise<ApiResponse<unknown>> =>
    apiClient.post(`/api/auth/activate/${encodeURIComponent(token)}/begin`, {}) as Promise<ApiResponse<unknown>>,

  finish: (token: string, credential: unknown, name: string): Promise<ApiResponse<{ access_token: string; refresh_token: string; user: { user_id: string; name: string; roles?: string[] } }>> =>
    apiClient.post(`/api/auth/activate/${encodeURIComponent(token)}/finish`, { credential, name }) as Promise<ApiResponse<{ access_token: string; refresh_token: string; user: { user_id: string; name: string; roles?: string[] } }>>,

  // For a device that cannot hold a Passkey: the link is spent binding the holder's WeCom identity, and
  // the answer is the same signed-in body the other paths return.
  wecom: (token: string, code: string, type: 'qr' | 'oauth'): Promise<ApiResponse<{ access_token: string; refresh_token: string; user: { user_id: string; name: string; roles?: string[] } }>> =>
    apiClient.post(`/api/auth/activate/${encodeURIComponent(token)}/wecom`, { code, type }) as Promise<ApiResponse<{ access_token: string; refresh_token: string; user: { user_id: string; name: string; roles?: string[] } }>>,
}

import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Types
export interface User {
  id: string
  employee_id?: number
  name: string
  avatar?: string
  status: string
  auth_type: 'local' | 'wework'
  username?: string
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
}

// API
export const userApi = {
  listUsers: async (params?: {
    status?: string
    role_code?: string
    search?: string
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<User>>> => {
    const query = new URLSearchParams()
    if (params?.status) query.set('status', params.status)
    if (params?.role_code) query.set('role_code', params.role_code)
    if (params?.search) query.set('search', params.search)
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
    password?: string
  }): Promise<ApiResponse<User>> => {
    return apiClient.post('/api/users', data) as Promise<ApiResponse<User>>
  },

  updateUser: async (id: string, data: {
    employee_id?: number
    name?: string
    avatar?: string
    status?: string
    password?: string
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
  }): Promise<ApiResponse<Role>> => {
    return apiClient.post('/api/roles', data) as Promise<ApiResponse<Role>>
  },

  updateRole: async (id: number, data: {
    name?: string
    description?: string
    menu_codes?: string[]
  }): Promise<ApiResponse<Role>> => {
    return apiClient.put(`/api/roles/${id}`, data) as Promise<ApiResponse<Role>>
  },

  deleteRole: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/roles/${id}`) as Promise<ApiResponse<null>>
  },
}

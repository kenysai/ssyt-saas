import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Types
export interface Department {
  id: number
  name: string
  parent_id?: number
  leader_id?: number
  wecom_id?: number              // 企业微信部门ID
  wecom_parent_id?: number       // 企业微信父部门ID
  order_index: number            // 排序
  department_leader?: string     // 部门负责人UserID列表，逗号分隔
  hide_dept?: boolean            // 是否隐藏该部门
  member_count?: number          // 本部门自己的在职人数(不含下级部门);只有部门树接口返回
  created_at: string
  updated_at: string
  children?: Department[]
  leader?: {
    id: number
    name: string
    employee_no: string
    position?: string
  }
}

export interface CreateDepartmentRequest {
  name: string
  parent_id?: number
  leader_id?: number
  wecom_id?: number
  wecom_parent_id?: number
  order_index?: number
  department_leader?: string
  hide_dept?: boolean
}

export interface UpdateDepartmentRequest {
  name?: string
  parent_id?: number
  leader_id?: number
  order_index?: number
  department_leader?: string
  hide_dept?: boolean
}

// What still points at a department: it cannot be deleted while people are in it or a WeCom department stands for
// it, unless they are handed to another department.
export interface DepartmentUsage {
  member_count: number
  mapping_count: number
  child_count: number
  project_count: number         // projects attributed to it as their BU
}

export interface ImportDepartmentRow {
  name: string
  parent_path: string
  order_index?: number
  hide_dept?: boolean
}

export interface ImportDepartmentResultRow {
  name: string
  path: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportDepartmentResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportDepartmentResultRow[]
}

// API
export const departmentApi = {
  list: async (params?: {
    name?: string
    parent_id?: number
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<Department>>> => {
    const query = new URLSearchParams()
    if (params?.name) query.set('name', params.name)
    if (params?.parent_id) query.set('parent_id', String(params.parent_id))
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/departments?${query}`) as Promise<ApiResponse<PaginatedResponse<Department>>>
  },

  tree: async (): Promise<ApiResponse<{ departments: Department[] }>> => {
    return apiClient.get('/api/departments/tree') as Promise<ApiResponse<{ departments: Department[] }>>
  },

  get: async (id: number): Promise<ApiResponse<Department>> => {
    return apiClient.get(`/api/departments/${id}`) as Promise<ApiResponse<Department>>
  },

  create: async (data: CreateDepartmentRequest): Promise<ApiResponse<Department>> => {
    return apiClient.post('/api/departments', data) as Promise<ApiResponse<Department>>
  },

  update: async (id: number, data: UpdateDepartmentRequest): Promise<ApiResponse<Department>> => {
    return apiClient.put(`/api/departments/${id}`, data) as Promise<ApiResponse<Department>>
  },

  usage: async (id: number): Promise<ApiResponse<DepartmentUsage>> => {
    return apiClient.get(`/api/departments/${id}/usage`) as Promise<ApiResponse<DepartmentUsage>>
  },

  // moveTo: the department that takes over the people (and WeCom mappings) of the one deleted
  delete: async (id: number, moveTo?: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/departments/${id}`, { params: moveTo ? { move_to: moveTo } : undefined }) as Promise<ApiResponse<null>>
  },

  // Puts a department under another parent (null = the top level) at a position among its new siblings; its people
  // and sub-departments go with it.
  move: async (id: number, data: { parent_id: number | null; index?: number }): Promise<ApiResponse<Department>> => {
    return apiClient.put(`/api/departments/${id}/move`, data) as Promise<ApiResponse<Department>>
  },

  import: async (rows: ImportDepartmentRow[], overwrite: boolean): Promise<ApiResponse<ImportDepartmentResult>> => {
    return apiClient.post('/api/departments/import', { rows, overwrite }) as Promise<ApiResponse<ImportDepartmentResult>>
  },
}
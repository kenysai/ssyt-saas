import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export interface PositionConfig {
  id: number
  name: string
  category: string
  sort_order: number
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface CreatePositionConfigRequest {
  name: string
  category?: string
  sort_order?: number
}

export interface UpdatePositionConfigRequest {
  name?: string
  category?: string
  sort_order?: number
  is_active?: boolean
}

export interface ReorderItem {
  id: number
  sort_order: number
}

export interface ImportPositionRow {
  name: string
  category?: string
  sort_order?: number
}

export interface ImportPositionResultRow {
  name: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportPositionResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportPositionResultRow[]
}

export const positionConfigApi = {
  list: async (params?: { category?: string; is_active?: boolean }): Promise<ApiResponse<{ items: PositionConfig[]; total: number }>> => {
    const query = new URLSearchParams()
    if (params?.category) query.set('category', params.category)
    if (params?.is_active !== undefined) query.set('is_active', String(params.is_active))
    return apiClient.get(`/api/position-configs?${query}`) as Promise<ApiResponse<{ items: PositionConfig[]; total: number }>>
  },

  getActive: async (): Promise<ApiResponse<PositionConfig[]>> => {
    return apiClient.get('/api/position-configs/active') as Promise<ApiResponse<PositionConfig[]>>
  },

  create: async (data: CreatePositionConfigRequest): Promise<ApiResponse<PositionConfig>> => {
    return apiClient.post('/api/position-configs', data) as Promise<ApiResponse<PositionConfig>>
  },

  update: async (id: number, data: UpdatePositionConfigRequest): Promise<ApiResponse<PositionConfig>> => {
    return apiClient.put(`/api/position-configs/${id}`, data) as Promise<ApiResponse<PositionConfig>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/position-configs/${id}`) as Promise<ApiResponse<null>>
  },

  reorder: async (items: ReorderItem[]): Promise<ApiResponse<null>> => {
    return apiClient.put('/api/position-configs/reorder', { items }) as Promise<ApiResponse<null>>
  },

  import: async (rows: ImportPositionRow[], overwrite: boolean): Promise<ApiResponse<ImportPositionResult>> => {
    return apiClient.post('/api/position-configs/import', { rows, overwrite }) as Promise<ApiResponse<ImportPositionResult>>
  },
}
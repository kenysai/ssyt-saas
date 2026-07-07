import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export interface TechStackConfig {
  id: number
  name: string
  sort_order: number
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface TechStackListResponse {
  items: TechStackConfig[]
  total: number
}

export interface ReorderItem {
  id: number
  sort_order: number
}

export interface ImportTechStackRow {
  name: string
  sort_order?: number
}

export interface ImportTechStackResultRow {
  name: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportTechStackResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportTechStackResultRow[]
}

export const techStackConfigApi = {
  list: async (): Promise<ApiResponse<TechStackListResponse>> =>
    apiClient.get('/api/tech-stack-configs') as Promise<ApiResponse<TechStackListResponse>>,

  listActive: async (): Promise<ApiResponse<TechStackConfig[]>> =>
    apiClient.get('/api/tech-stack-configs/active') as Promise<ApiResponse<TechStackConfig[]>>,

  create: async (name: string, sort_order?: number): Promise<ApiResponse<TechStackConfig>> =>
    apiClient.post('/api/tech-stack-configs', { name, sort_order: sort_order ?? 0 }) as Promise<ApiResponse<TechStackConfig>>,

  update: async (id: number, data: { name?: string; sort_order?: number; is_active?: boolean }): Promise<ApiResponse<TechStackConfig>> =>
    apiClient.put(`/api/tech-stack-configs/${id}`, data) as Promise<ApiResponse<TechStackConfig>>,

  delete: async (id: number): Promise<ApiResponse<null>> =>
    apiClient.delete(`/api/tech-stack-configs/${id}`) as Promise<ApiResponse<null>>,

  reorder: async (items: ReorderItem[]): Promise<ApiResponse<null>> =>
    apiClient.put('/api/tech-stack-configs/reorder', { items }) as Promise<ApiResponse<null>>,

  import: async (rows: ImportTechStackRow[], overwrite: boolean): Promise<ApiResponse<ImportTechStackResult>> =>
    apiClient.post('/api/tech-stack-configs/import', { rows, overwrite }) as Promise<ApiResponse<ImportTechStackResult>>,
}

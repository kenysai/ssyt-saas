import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export interface Workplace {
  id: number
  company_id: number
  company_name: string
  name: string
  alias: string // '' when none
  address: string // '' when none
  display_name: string // the alias when there is one, otherwise the name
  sort_order: number
  is_active: boolean
  employee_count: number
  created_at: string
  updated_at: string
}

export interface SaveWorkplaceRequest {
  company_id?: number // required on create; on update it must equal the current company
  name: string
  alias?: string
  address?: string
  sort_order: number
  is_active: boolean
}

export interface WorkplaceListParams {
  company_id?: number
  active?: boolean
  q?: string
}

export const workplaceApi = {
  list: async (params?: WorkplaceListParams): Promise<ApiResponse<Workplace[]>> => {
    const query: Record<string, string> = {}
    if (params?.company_id) query.company_id = String(params.company_id)
    if (params?.active) query.active = 'true'
    if (params?.q) query.q = params.q
    return apiClient.get('/api/workplaces', { params: query }) as Promise<ApiResponse<Workplace[]>>
  },

  create: async (data: SaveWorkplaceRequest): Promise<ApiResponse<Workplace>> => {
    return apiClient.post('/api/workplaces', data) as Promise<ApiResponse<Workplace>>
  },

  update: async (id: number, data: SaveWorkplaceRequest): Promise<ApiResponse<Workplace>> => {
    return apiClient.put(`/api/workplaces/${id}`, data) as Promise<ApiResponse<Workplace>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/workplaces/${id}`) as Promise<ApiResponse<null>>
  },
}

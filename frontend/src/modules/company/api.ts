import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export interface Company {
  id: number
  name: string
  employee_no_prefix: string
  employee_no_width: number
  employee_no_next: number
  is_wecom_synced: boolean
  employee_count: number
  created_at: string
  updated_at: string
}

export interface CreateCompanyRequest {
  name: string
  employee_no_prefix: string
  employee_no_width: number
  employee_no_next: number
  is_wecom_synced: boolean
}

export type UpdateCompanyRequest = CreateCompanyRequest

export const companyApi = {
  list: async (): Promise<ApiResponse<Company[]>> => {
    return apiClient.get('/api/companies') as Promise<ApiResponse<Company[]>>
  },

  create: async (data: CreateCompanyRequest): Promise<ApiResponse<Company>> => {
    return apiClient.post('/api/companies', data) as Promise<ApiResponse<Company>>
  },

  update: async (id: number, data: UpdateCompanyRequest): Promise<ApiResponse<Company>> => {
    return apiClient.put(`/api/companies/${id}`, data) as Promise<ApiResponse<Company>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/companies/${id}`) as Promise<ApiResponse<null>>
  },
}

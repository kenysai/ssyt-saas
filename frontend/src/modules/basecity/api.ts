import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// The maintained suggestions for an employee's Base地. employees.base_city is free text and is not linked to
// this list: renaming, deactivating or deleting an entry never changes an employee.
export interface BaseCity {
  id: number
  name: string
  sort_order: number
  is_active: boolean
  employee_count: number // employees whose Base地 is this city (case and spaces ignored)
  created_at: string
  updated_at: string
}

export interface SaveBaseCityRequest {
  name: string
  sort_order?: number // omitted: appended at the end (create) / unchanged (update)
  is_active: boolean
}

export const baseCityApi = {
  list: async (): Promise<ApiResponse<BaseCity[]>> => {
    return apiClient.get('/api/base-cities') as Promise<ApiResponse<BaseCity[]>>
  },

  create: async (data: SaveBaseCityRequest): Promise<ApiResponse<BaseCity>> => {
    return apiClient.post('/api/base-cities', data) as Promise<ApiResponse<BaseCity>>
  },

  update: async (id: number, data: SaveBaseCityRequest): Promise<ApiResponse<BaseCity>> => {
    return apiClient.put(`/api/base-cities/${id}`, data) as Promise<ApiResponse<BaseCity>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/base-cities/${id}`) as Promise<ApiResponse<null>>
  },

  // ids = every city in the new order; answers with the whole list in that order
  reorder: async (ids: number[]): Promise<ApiResponse<BaseCity[]>> => {
    return apiClient.post('/api/base-cities/reorder', { ids }) as Promise<ApiResponse<BaseCity[]>>
  },
}

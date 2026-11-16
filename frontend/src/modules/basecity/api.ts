import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// The Base地 cities a company keeps to hand: this list is a preference over the 省-市 dictionary (every row points at
// a district by code) and owns nothing but the order and whether a city is still offered. The city itself - its name
// above all - is the dictionary's, which is where it is changed. An employee's own Base地 is a different thing: it is
// a district code of its own, or free text for a place the dictionary does not hold.
export interface BaseCity {
  id: number
  // The dictionary row this list row stands for; null for an older row that holds a name of its own (a city the
  // dictionary does not have). Such a row is shown as 不在字典中 and can only be deleted.
  district_code: string | null
  name: string
  level?: 1 | 2 | null // of the dictionary row: 1 = province / municipality / SAR, 2 = city
  parent_name?: string | null // the province above a city (浙江 for 杭州); null for a province or a row without a code
  sort_order: number
  is_active: boolean
  // employed people whose Base地 is this city; a province also counts everyone in the cities under it
  employee_count: number
  created_at: string
  updated_at: string
}

// POST /base-cities: the city is a row of the dictionary, named by its code (the server takes the name from there).
export interface CreateBaseCityRequest {
  district_code: string
  sort_order?: number // omitted: appended at the end
  is_active?: boolean // omitted: true
}
// PUT /base-cities/:id: what a row of this list owns. A city is not renamed here - the dictionary does that.
export interface UpdateBaseCityRequest {
  sort_order?: number // omitted: unchanged
  is_active: boolean
}

export const baseCityApi = {
  list: async (): Promise<ApiResponse<BaseCity[]>> => {
    return apiClient.get('/api/base-cities') as Promise<ApiResponse<BaseCity[]>>
  },

  create: async (data: CreateBaseCityRequest): Promise<ApiResponse<BaseCity>> => {
    return apiClient.post('/api/base-cities', data) as Promise<ApiResponse<BaseCity>>
  },

  update: async (id: number, data: UpdateBaseCityRequest): Promise<ApiResponse<BaseCity>> => {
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

import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// 'own' = 我司, 'isv' = ISV, 'onsite' = 驻场 (at a client's site); lists come 我司 first, then by name in pinyin order
export type WorkplaceType = 'own' | 'isv' | 'onsite'

export interface Workplace {
  id: number
  company_id: number | null // set for own and isv, null for onsite
  company_name: string
  client_id: number | null // set for onsite, null for own and isv
  client_name: string
  client_short_name: string
  name: string // unique across all workplaces, ignoring case and spaces
  type: WorkplaceType
  // Where the workplace is, as the 省-市 dictionary (districts) has it: a city, or a province on its own (北京/香港).
  // null = no dictionary city; `district_name` is what a list shows (浙江 / 杭州, or 香港 for a province), and
  // `district_name_en` in English (empty for a workplace with no dictionary city). The street stays in `address`: a
  // workplace has no hand-typed city column of its own.
  district_code: string | null
  district_name?: string | null
  district_name_en?: string | null
  address: string // the 详细地址; '' when none
  // What an offer taking this workplace as its base starts with; '' = nothing is filled in
  offer_salary_structure: string
  offer_social_insurance_note: string
  is_active: boolean
  employee_count: number
  created_at: string
  updated_at: string
}

export interface SaveWorkplaceRequest {
  company_id?: number // own and isv; ignored and cleared for onsite
  client_id?: number // onsite; ignored and cleared for own and isv
  name: string
  type?: WorkplaceType // create: defaults to 'own'; update: omitted = unchanged
  // create: omitted = no city. update: omitted = unchanged, '' = cleared (the way an empty address is).
  district_code?: string | null
  address?: string // update: omitted = unchanged
  offer_salary_structure?: string // update: omitted = unchanged; at most 500 characters
  offer_social_insurance_note?: string // update: omitted = unchanged; at most 1000 characters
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

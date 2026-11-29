import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export interface Company {
  id: number
  name: string
  employee_no_prefix: string
  employee_no_width: number
  employee_no_next: number
  is_wecom_synced: boolean
  is_own: boolean // our own company: the one whose people the dashboard counts as ours (at most one)
  employee_count: number
  created_at: string
  updated_at: string
  // The company as the issuer of recruitment offers.
  display_name: string // what the letter calls the company; the legal name when none was set
  hr_phone: string // '' when none
  is_active: boolean // false: no new offer may be issued in its name (employees are not affected)
  is_default: boolean // the company the offer form lists first (at most one)
  version: number // the edit form's optimistic lock
  offer_count: number
  // The sentences of the offer letter that are this company's own; empty = left out of the letter.
  offer_payroll_bank: string
  offer_internship_clause: string
  offer_valid_days: number | null // 1 to 90
  offer_documents: string // one item per line
}

export interface CreateCompanyRequest {
  name: string
  employee_no_prefix: string
  employee_no_width: number
  employee_no_next: number
  is_wecom_synced: boolean
  is_own: boolean
  // Optional: a field that is left out keeps its stored value (a new company: the display name is the name).
  display_name?: string
  hr_phone?: string
  version?: number // when sent and out of date the server answers 409 COMPANY_VERSION_CONFLICT
  offer_payroll_bank?: string
  offer_internship_clause?: string
  offer_valid_days?: number | null // null clears it
  offer_documents?: string
}

export type UpdateCompanyRequest = CreateCompanyRequest

export const companyApi = {
  list: async (): Promise<ApiResponse<Company[]>> => {
    return apiClient.get('/api/companies') as Promise<ApiResponse<Company[]>>
  },

  // Only the companies that may still issue offers.
  listActive: async (): Promise<ApiResponse<Company[]>> => {
    return apiClient.get('/api/companies', { params: { active_only: true } }) as Promise<ApiResponse<Company[]>>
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

  // Mark this company as the one whose employees WeCom mirrors (marking another one clears it), or clear it.
  setWeComSynced: async (id: number, synced: boolean): Promise<ApiResponse<Company>> => {
    return apiClient.put(`/api/companies/${id}/wecom-synced`, { is_wecom_synced: synced }) as Promise<ApiResponse<Company>>
  },

  setDefault: async (id: number): Promise<ApiResponse<Company>> => {
    return apiClient.post(`/api/companies/${id}/default`) as Promise<ApiResponse<Company>>
  },

  disable: async (id: number): Promise<ApiResponse<Company>> => {
    return apiClient.post(`/api/companies/${id}/disable`) as Promise<ApiResponse<Company>>
  },

  enable: async (id: number): Promise<ApiResponse<Company>> => {
    return apiClient.post(`/api/companies/${id}/enable`) as Promise<ApiResponse<Company>>
  },
}

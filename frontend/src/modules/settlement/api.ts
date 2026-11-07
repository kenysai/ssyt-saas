import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// One price of one level, in effect from valid_from until the next price of the same level. Rows are only ever
// added: a price that was already in effect cannot be entered later, so the months behind us keep their rate.
export interface RateCard {
  id: number
  base_level: string
  monthly_rate: number
  valid_from: string // YYYY-MM-DD
  created_by: string // the user id that entered it
  created_by_name: string
  created_at: string
}

export interface CreateRateCardRequest {
  base_level: string
  monthly_rate: number
  valid_from: string // YYYY-MM-DD
}

// A department of kind bu: the side that lends a person and the side that pays for them.
export interface SettlementBU {
  id: number
  name: string
}

// One row of a month: a person's man-months on a project, charged from the BU of their department to the BU of the
// project. A regular line belongs to the month it is in; an adjustment carries the difference the closing month
// found in an earlier, already closed month, and names it in adjusts_month.
export interface SettlementLine {
  id: number
  kind: 'regular' | 'adjustment'
  adjusts_month?: string // YYYY-MM, adjustments only
  employee_id: number
  employee_name: string
  employee_no: string
  project_id: number
  project_name: string
  supply_bu: SettlementBU
  demand_bu: SettlementBU
  base_level: string
  manmonths: number
  rate: number
  amount: number
  created_at: string
}

// A fact the month cannot price - the reason is in the org data, not on this page.
export interface SettlementAnomaly {
  month: string // YYYY-MM: a close can be stopped by an older month it adjusts
  employee_id: number
  employee_name: string
  employee_no: string
  project_id: number
  project_name: string
  department_id: number
  department_name: string
  supply_bu_id: number // 0 when the department could not be placed in a BU
  reason: string
  manmonths: number
}

// One month of internal settlement: closed (read back from the lines its close wrote) or still a draft (computed now).
export interface SettlementMonth {
  month: string // YYYY-MM
  status: 'draft' | 'closed'
  closed_by?: string
  closed_by_name?: string
  closed_at?: string
  closed_through?: string // the latest closed month, YYYY-MM
  can_close: boolean
  blocked_reason?: 'anomalies' | 'order' | 'before_launch'
  total: number
  lines: SettlementLine[]
  anomalies: SettlementAnomaly[]
}

export const settlementApi = {
  correctContext: async (month: string, reason: string): Promise<void> => {
    await apiClient.post(`/api/settlement/months/${month}/context-correction`, { reason })
  },
  // every price, level ascending and the newest date of each level first
  listRates: async (): Promise<ApiResponse<RateCard[]>> => {
    return apiClient.get('/api/settlement/rates') as Promise<ApiResponse<RateCard[]>>
  },

  createRate: async (data: CreateRateCardRequest): Promise<ApiResponse<RateCard>> => {
    return apiClient.post('/api/settlement/rates', data) as Promise<ApiResponse<RateCard>>
  },

  // the latest closed month, YYYY-MM or empty: a form dated a change inside it must say where the difference lands
  closedThrough: async (): Promise<ApiResponse<{ closed_through: string }>> => {
    return apiClient.get('/api/settlement/closed-through') as Promise<ApiResponse<{ closed_through: string }>>
  },

  // one month, priced now while it is a draft and frozen once closed
  month: async (month: string): Promise<ApiResponse<SettlementMonth>> => {
    return apiClient.get(`/api/settlement/months/${month}`) as Promise<ApiResponse<SettlementMonth>>
  },

  // freezes the month and writes the corrections it found in the months already closed
  closeMonth: async (month: string): Promise<ApiResponse<SettlementMonth>> => {
    return apiClient.post(`/api/settlement/months/${month}/close`) as Promise<ApiResponse<SettlementMonth>>
  },

  // the month as a file. The download needs the bearer token, so the bytes are fetched here and handed to the
  // browser under the month's own name.
  exportMonth: async (month: string, format: 'xlsx' | 'csv'): Promise<void> => {
    const blob = (await apiClient.get(`/api/settlement/months/${month}/export`, {
      params: { format },
      responseType: 'blob',
      timeout: 60_000,
    })) as unknown as Blob
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `settlement-${month}.${format}`
    document.body.appendChild(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 10_000)
  },
}

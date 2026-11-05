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

export const settlementApi = {
  // every price, level ascending and the newest date of each level first
  listRates: async (): Promise<ApiResponse<RateCard[]>> => {
    return apiClient.get('/api/settlement/rates') as Promise<ApiResponse<RateCard[]>>
  },

  createRate: async (data: CreateRateCardRequest): Promise<ApiResponse<RateCard>> => {
    return apiClient.post('/api/settlement/rates', data) as Promise<ApiResponse<RateCard>>
  },
}

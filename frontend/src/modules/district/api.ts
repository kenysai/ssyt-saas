import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// The 省-市 dictionary (districts, GB/T 2260 codes): what an employee's Base地 points at once it is not free text.
// `code` is the division code and is what the rest of the system stores, so a rename in the dictionary never
// changes who is where; `name` is the short name (杭州, 内蒙古, 阿坝藏族羌族自治州 - no 市/省 suffix) and `en_name` the
// English one (Hangzhou, Inner Mongolia) — empty for the long names that read better in their own language.
export interface District {
  code: string
  name: string
  // The API always sends it; optional here so a test fixture need not carry one (the label falls back to `name`).
  en_name?: string
  level: 1 | 2 // 1 = province / municipality / SAR, 2 = city
  parent_code: string | null // the province of a city; null for a province
}

export const districtApi = {
  // The whole dictionary as one flat list, ordered by code; callers build the two-level tree themselves (and share
  // it through the query cache, so one page asks once).
  list: async (): Promise<ApiResponse<District[]>> => {
    return apiClient.get('/api/districts') as Promise<ApiResponse<District[]>>
  },
}

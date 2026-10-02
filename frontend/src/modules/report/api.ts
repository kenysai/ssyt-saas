import { apiClient } from '@/api/client'

// The reporting service returns raw JSON (no ApiResponse wrapper); apiClient's
// response interceptor already unwraps to response.data, so the body is returned as-is.

export interface DashboardStats {
  total_employees: number
  active_employees: number
  total_projects: number
  active_projects: number
  total_clients: number
  open_positions: number
  pending_approvals: number
  allocation_issues: number
}

export interface DashboardData {
  stats: DashboardStats
  allocation_summary: { name: string; employee_count: number; avg_allocation: number }[]
  project_status_distribution: { status: string; count: number }[]
  recruitment_pipeline: { status: string; count: number }[]
}

export interface MonthlyTrendResponse {
  data: { month: string; value: number }[]
}

export const reportApi = {
  dashboard: async (): Promise<DashboardData> => {
    return apiClient.get('/api/reports/dashboard') as Promise<DashboardData>
  },

  monthlyTrend: async (params: { metric: string; start_month: string; end_month: string }): Promise<MonthlyTrendResponse> => {
    return apiClient.get('/api/reports/monthly-trend', { params }) as Promise<MonthlyTrendResponse>
  },
}

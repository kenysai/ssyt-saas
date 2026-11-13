import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// The Go report endpoints reply with the standard {success, data} envelope; apiClient's
// response interceptor unwraps axios' response.data, so reportApi unwraps the envelope's `data`.

export interface DashboardStats {
  total_employees: number
  active_employees: number
  total_projects: number
  active_projects: number
  total_clients: number
  open_positions: number
  pending_approvals: number
  allocation_issues: number // over + idle + under
  allocation_over: number // total allocation above 100%
  allocation_idle: number // nothing assigned
  allocation_under: number // something, under 100%
  // Our own company (the one wearing the is_own marker): how many of our roster belongs to it. Left out of a
  // department-scoped request, and zero when no company is marked as ours.
  own_company_id: number
  own_company_name: string
  own_company_employees: number // employed today
}

// What is about to go wrong; company-wide, so absent for a department-scoped request.
export interface DashboardAttention {
  projects_ending_30d: number
  assets_borrow_overdue: number
  ending_projects: { id: number; name: string; estimated_end_date: string }[] // soonest first, at most 10
  projects_missing_end_date: number // running projects with no estimated end date
}

export interface DashboardData {
  // The request is limited to some departments: only the figures of people are there; projects, clients, assets and
  // recruitment are left out.
  scoped: boolean
  stats: DashboardStats
  attention: DashboardAttention
  // Structures of the active staff. An empty label / name means "not filled in" / "no department".
  position_structure: { label: string; count: number }[]
  level_structure: { label: string; count: number }[]
  unit_structure: { name: string; busy: number; idle: number; other: number }[]
  client_share: { name: string; short_name: string; fte: number }[] // allocation of the people on a client's projects, 100% = 1
  recruitment_pipeline: { status: string; count: number }[]
}

export interface MonthlyTrendResponse {
  data: { month: string; value: number }[]
}

export interface ExportReportRequest {
  report_type: string
  format: 'xlsx' | 'csv'
  filters: Record<string, unknown>
  include_charts: boolean
}

export interface ExportReportResult {
  file_path: string // e.g. "/reports/download?name=..." (relative to the /api prefix)
  file_name?: string
  file_size?: number
  created_at?: string
}

// Exports and downloads can take longer than apiClient's default 10s timeout.
const EXPORT_TIMEOUT_MS = 60000

// The report endpoints cap page_size at 100.
const REPORT_MAX_PAGE_SIZE = 100

interface ReportPage<T> {
  items: T[]
  total_pages: number
}

async function getJson<T>(path: string, params?: Record<string, unknown>): Promise<T> {
  const res = (await apiClient.get(`/api/reports${path}`, { params })) as ApiResponse<T>
  return res.data
}

export const reportApi = {
  get: getJson,

  // Paged report endpoints return one page (default 20 rows); the report tables
  // and their summary stats need every row, so fetch all pages.
  getAllPages: async <T>(path: string, params?: Record<string, unknown>): Promise<T[]> => {
    const first = await getJson<ReportPage<T>>(path, { ...params, page: 1, page_size: REPORT_MAX_PAGE_SIZE })
    const rest = await Promise.all(
      Array.from({ length: Math.max(first.total_pages - 1, 0) }, (_, i) =>
        getJson<ReportPage<T>>(path, { ...params, page: i + 2, page_size: REPORT_MAX_PAGE_SIZE }),
      ),
    )
    return [first, ...rest].flatMap((p) => p.items)
  },

  exportReport: async (data: ExportReportRequest): Promise<ExportReportResult> => {
    const res = (await apiClient.post('/api/reports/export', data, { timeout: EXPORT_TIMEOUT_MS })) as ApiResponse<ExportReportResult>
    return res.data
  },

  download: async (filePath: string): Promise<Blob> => {
    return apiClient.get(`/api${filePath}`, { responseType: 'blob', timeout: EXPORT_TIMEOUT_MS }) as Promise<Blob>
  },

  dashboard: async (): Promise<DashboardData> => {
    return getJson<DashboardData>('/dashboard')
  },

  monthlyTrend: async (params: { metric: string; start_month: string; end_month: string }): Promise<MonthlyTrendResponse> => {
    return getJson<MonthlyTrendResponse>('/monthly-trend', params)
  },
}

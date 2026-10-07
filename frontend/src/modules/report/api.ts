import { apiClient, apiBaseURL, refreshAccessToken } from '@/api/client'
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

export interface AISummaryEvent {
  stage: string
  text?: string
  used_ai?: boolean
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

  /**
   * Streams the recruitment-funnel AI summary (SSE). Uses fetch instead of
   * EventSource so the Authorization header can be sent; refreshes the access
   * token once on 401, mirroring apiClient's interceptor.
   */
  streamFunnelAISummary: async (
    params: { status?: string },
    onEvent: (event: AISummaryEvent) => void,
    signal?: AbortSignal,
  ): Promise<void> => {
    const url = new URL(`${apiBaseURL}/api/reports/recruitment-funnel/ai-summary-stream`, window.location.origin)
    if (params.status) url.searchParams.set('status', params.status)

    const get = (token: string | null) =>
      fetch(url.toString(), {
        headers: {
          Accept: 'text/event-stream',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        signal,
      })

    let res = await get(localStorage.getItem('access_token'))
    if (res.status === 401) {
      const refreshed = await refreshAccessToken()
      if (refreshed) res = await get(refreshed)
    }
    if (!res.ok || !res.body) {
      throw new Error(`SSE request failed: ${res.status}`)
    }

    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const frames = buffer.split('\n\n')
      buffer = frames.pop() ?? ''
      for (const frame of frames) {
        const dataLine = frame.split('\n').find((line) => line.startsWith('data:'))
        if (!dataLine) continue
        const payload = dataLine.slice(5).trim()
        if (!payload) continue
        onEvent(JSON.parse(payload) as AISummaryEvent)
      }
    }
  },

  dashboard: async (): Promise<DashboardData> => {
    return getJson<DashboardData>('/dashboard')
  },

  monthlyTrend: async (params: { metric: string; start_month: string; end_month: string }): Promise<MonthlyTrendResponse> => {
    return getJson<MonthlyTrendResponse>('/monthly-trend', params)
  },
}

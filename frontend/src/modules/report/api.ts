import { apiClient, apiBaseURL, refreshAccessToken } from '@/api/client'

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

export interface ExportReportRequest {
  report_type: string
  format: 'xlsx' | 'csv'
  filters: Record<string, unknown>
  include_charts: boolean
}

export interface ExportReportResult {
  file_path: string // e.g. "/reports/download?path=..." (relative to the reporting service root)
  file_name?: string
}

export interface AISummaryEvent {
  stage: string
  text?: string
  used_ai?: boolean
}

// Exports and downloads can take longer than apiClient's default 10s timeout.
const EXPORT_TIMEOUT_MS = 60000

export const reportApi = {
  get: async <T>(path: string, params?: Record<string, unknown>): Promise<T> => {
    return apiClient.get(`/api/reports${path}`, { params }) as Promise<T>
  },

  exportReport: async (data: ExportReportRequest): Promise<ExportReportResult> => {
    return apiClient.post('/api/reports/export', data, { timeout: EXPORT_TIMEOUT_MS }) as Promise<ExportReportResult>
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
    return apiClient.get('/api/reports/dashboard') as Promise<DashboardData>
  },

  monthlyTrend: async (params: { metric: string; start_month: string; end_month: string }): Promise<MonthlyTrendResponse> => {
    return apiClient.get('/api/reports/monthly-trend', { params }) as Promise<MonthlyTrendResponse>
  },
}

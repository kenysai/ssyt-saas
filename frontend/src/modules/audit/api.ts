import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// The audit trail viewer (read-only; there is no API that changes or deletes an event). Everything needs audit:view.

export type AuditCategory = 'auth' | 'security' | 'write' | 'export' | 'read'
export type AuditOutcome = 'success' | 'failure' | 'denied' | 'error'

export const AUDIT_CATEGORIES: AuditCategory[] = ['auth', 'security', 'write', 'export', 'read']
export const AUDIT_OUTCOMES: AuditOutcome[] = ['success', 'failure', 'denied', 'error']

export interface AuditEvent {
  id: number
  occurred_at: string
  category: AuditCategory
  action: string
  outcome: AuditOutcome
  user_id: string | null // null for an anonymous request
  user_name: string | null
  ip: string | null
  method: string
  route: string
  path: string
  query: string
  resource: string
  resource_id: string | null
  status: number
  duration_ms: number
  repeat_count: number // identical reads by the same user within a minute are merged into one row
  summary: string | null
  request_id: string | null
}

// One full event (the detail view).
export interface AuditEventDetail extends AuditEvent {
  employee_id: number | null
  roles: string[] | null
  data_scope: string | null
  user_agent: string | null
  details: Record<string, unknown> | null
}

// A page of events, newest first. There is no total (counting the whole table is expensive); next_cursor is
// the keyset position of the next page.
export interface AuditEventPage {
  items: AuditEvent[]
  next_cursor?: string
  has_more: boolean
}

export interface AuditEventFilter {
  from?: string // RFC 3339; default: the last 7 days; the span is at most 92 days
  to?: string
  user?: string // a user id, or part of a name
  category?: AuditCategory
  action?: string
  outcome?: AuditOutcome
  ip?: string
  q?: string // matches the summary, the path and the query string
  resource?: string // also matches its sub-resources (candidates -> candidates/trash)
}

export interface AuditEventParams extends AuditEventFilter {
  cursor?: string
  page_size?: number // 1..100, default 50
}

export interface AuditStatus {
  enabled: boolean
  log_reads: boolean
  retention_days: number
  queue_depth: number
  counters: {
    enqueued: number
    written: number
    dropped_read: number
    failed_batches: number
    spilled_to_log: number
    queue_depth: number
  }
  oldest_event_at: string | null
}

export interface AuditExportResult {
  blob: Blob
  truncated: boolean // the export holds only the newest 50000 events of the range
}

const EXPORT_TIMEOUT_MS = 60000

export const auditApi = {
  list: async (params: AuditEventParams): Promise<ApiResponse<AuditEventPage>> => {
    return apiClient.get('/api/audit/events', { params }) as Promise<ApiResponse<AuditEventPage>>
  },

  // occurredAt narrows the lookup to one monthly partition.
  get: async (id: number, occurredAt?: string): Promise<ApiResponse<AuditEventDetail>> => {
    return apiClient.get(`/api/audit/events/${id}`, { params: occurredAt ? { occurred_at: occurredAt } : undefined }) as Promise<ApiResponse<AuditEventDetail>>
  },

  status: async (): Promise<ApiResponse<AuditStatus>> => {
    return apiClient.get('/api/audit/status') as Promise<ApiResponse<AuditStatus>>
  },

  // The CSV of the filtered events (at most 50000). apiClient hands back the body only, so the truncation header is
  // read in transformResponse, which runs before that.
  exportCsv: async (filter: AuditEventFilter): Promise<AuditExportResult> => {
    let truncated = false
    const blob = (await apiClient.get('/api/audit/export', {
      params: filter,
      responseType: 'blob',
      timeout: EXPORT_TIMEOUT_MS,
      transformResponse: [(data: unknown, headers) => {
        truncated = String(headers?.['x-audit-truncated'] ?? '') === 'true'
        return data
      }],
    })) as Blob
    return { blob, truncated }
  },
}

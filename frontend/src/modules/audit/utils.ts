import dayjs from 'dayjs'
import type { AuditEventFilter, AuditCategory, AuditOutcome } from './api'

export type RangePreset = '24h' | '7d' | '30d' | '90d' | 'custom'
export const RANGE_PRESETS: RangePreset[] = ['24h', '7d', '30d', '90d', 'custom']

const PRESET_HOURS: Record<Exclude<RangePreset, 'custom'>, number> = { '24h': 24, '7d': 7 * 24, '30d': 30 * 24, '90d': 90 * 24 }
const MAX_RANGE_MS = 92 * 24 * 3600 * 1000 // what the server accepts

// What the filter bar holds. Text fields are as typed; empty means "no filter".
export interface AuditFilterState {
  range: RangePreset
  from: string // custom range, as <input type="datetime-local"> gives it: "2026-10-16T09:30"
  to: string
  user: string
  category: AuditCategory | ''
  action: string
  resource: string
  outcome: AuditOutcome | ''
  ip: string
  q: string
}

export const EMPTY_FILTERS: AuditFilterState = { range: '7d', from: '', to: '', user: '', category: '', action: '', resource: '', outcome: '', ip: '', q: '' }

export type FilterProblem = 'rangeIncomplete' | 'rangeOrder' | 'rangeTooLong' | 'ip'

// The value an <input type="datetime-local"> takes for an instant, in the browser's time zone.
export function toLocalInput(d: Date): string {
  return dayjs(d).format('YYYY-MM-DDTHH:mm')
}

export function isValidIP(value: string): boolean {
  const v = value.trim()
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(v)) return v.split('.').every((n) => Number(n) <= 255)
  return v.includes(':') && /^[0-9a-fA-F:.]{2,45}$/.test(v)
}

// The query the server is asked, or what is wrong with the filter bar (nothing is sent then: a half-typed IP
// address or an impossible range must not show an unfiltered list that looks like a result).
export function buildFilter(s: AuditFilterState, now: Date): { filter: AuditEventFilter; problem?: undefined } | { filter?: undefined; problem: FilterProblem } {
  let from: Date
  let to: Date
  if (s.range === 'custom') {
    if (!s.from || !s.to) return { problem: 'rangeIncomplete' }
    from = new Date(s.from)
    to = new Date(s.to)
    if (Number.isNaN(from.getTime()) || Number.isNaN(to.getTime())) return { problem: 'rangeIncomplete' }
    if (from.getTime() > to.getTime()) return { problem: 'rangeOrder' }
    if (to.getTime() - from.getTime() > MAX_RANGE_MS) return { problem: 'rangeTooLong' }
  } else {
    to = now
    from = new Date(now.getTime() - PRESET_HOURS[s.range] * 3600 * 1000)
  }
  const ip = s.ip.trim()
  if (ip && !isValidIP(ip)) return { problem: 'ip' }

  const filter: AuditEventFilter = { from: from.toISOString(), to: to.toISOString() }
  if (s.user.trim()) filter.user = s.user.trim()
  if (s.category) filter.category = s.category
  if (s.action) filter.action = s.action
  if (s.resource) filter.resource = s.resource
  if (s.outcome) filter.outcome = s.outcome
  if (ip) filter.ip = ip
  if (s.q.trim()) filter.q = s.q.trim()
  return { filter }
}

// Every action the server can record (see the route classification in backend/internal/pkg/audit and the
// writeAudit events; route-actions.json is generated from the real routes and checked against this list); each has
// a wording in audit.action.*. An action not in the list shows as the raw value.
export const AUDIT_ACTIONS = [
  'login', 'login_failed', 'logout', 'token_refresh', 'activate', 'activate_failed',
  'view', 'list', 'create', 'update', 'delete', 'import', 'export', 'download',
  'approve', 'approve_all_new', 'reject', 'restore', 'status', 'add_note', 'invite', 'sync', 'diff', 'map_employees',
  'assign', 'unassign', 'transfer', 'leave', 'withdraw', 'resign', 'to_pool', 'recommend', 'void',
  'update_pool', 'purge_expired', // M5 talent pool and historical resume library
  'outbound', 'repair_start', 'repair_end', 'rebalance', 'reorder', 'bind', 'begin', 'finish',
  'recalculate', // its route is gone (000228); kept for the events recorded while it existed
  'verify', 'callback', 'wecom',
  'upload_resume', 'reupload_resume', 'batch_upload', 'rescore', 'parse_structure', 'reanalyze',
  'feedback_token', 'parse_link', 'submit_feedback',
  'send', 'accept', 'decline', 'generate_link', 'default', 'disable', 'enable', 'create_employee', 'link_employee',
  'audit.purge', 'invitation.created', 'first_admin.created', 'passkeys.revoked',
  'ai_summary',
  'generate', 'grade', 'start_exam', 'submit_exam',
  'close', 'context_correction', // settlement close and explicit historical ownership correction
  'apply', // writing the selected employees into the WeCom address book
  'link', // pointing a WeCom new member at an existing employee
] as const

// The first path segment of every resource, i.e. what the resource filter offers (it also finds the sub-resources).
export const AUDIT_RESOURCES = [
  'employees', 'departments', 'companies', 'workplaces', 'base-cities', 'projects', 'clients', 'project-teams',
  'allocations', 'candidates', 'jobs', 'assets', 'certifications', 'client-certifications',
  'invoices', 'invoice-sellers', 'invoice-parties', 'reports', 'users', 'roles', 'permissions', 'menus',
  'position-configs', 'tech-stack-configs', 'wecom', 'admin', 'auth', 'audit', 'offer-link', 'onboarding-overview',
  'resume', 'recruit',
  'resume-archive', // M5
  'interviews', 'interview-feedback',
  'exam-link',
] as const

// i18n keys cannot contain the key separator: "audit.purge" is audit_purge, "candidates/trash" is candidates_trash.
export const keyPart = (s: string): string => s.replace(/[./]/g, '_')

const SECONDS_FORMAT = 'YYYY-MM-DD HH:mm:ss'

// An instant to the second, in the browser's time zone. An audit trail is read second by second.
export function formatAuditTime(value?: string | null): string {
  if (!value) return '-'
  const d = dayjs(value)
  return d.isValid() ? d.format(SECONDS_FORMAT) : '-'
}

export function outcomeColor(o: AuditOutcome): 'success' | 'warning' | 'error' | 'default' {
  switch (o) {
    case 'success': return 'success'
    case 'failure': return 'warning'
    case 'denied': return 'error'
    case 'error': return 'error'
    default: return 'default'
  }
}

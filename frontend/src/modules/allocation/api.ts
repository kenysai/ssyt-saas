import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Types
export interface ProjectAssignment {
  id: number
  employee_id: number
  project_id: number
  role?: string
  status: string
  join_date: string
  leave_date?: string
  planned_leave?: string
  allocation_pct: number
  project_level?: string
  external_employee_no?: string
  business_domain?: string
  client_contact?: string
  mentor_name?: string
  notes?: string
  tracking_note_count?: number
  latest_tracking_note?: string
  pinned_tracking_note?: boolean
  project_certifications?: {
    id: number
    employee_id: number
    project_id: number
    level: string
    certified_at?: string
    notes?: string
  }[]
  client_certifications?: {
    id: number
    employee_id: number
    client_id: number
    level: string
    certified_at?: string
    notes?: string
  }[]
  created_at: string
  updated_at: string
  employee?: {
    id: number
    name: string
    employee_no: string
  }
  project?: {
    id: number
    name: string
    code?: string
    client_id?: number
    client_name?: string
  }
}

export interface MonthlyAllocation {
  employee_id: number
  employee_name: string
  month: string
  total_pct: number
  is_valid: boolean
  // the department the month ended in (for a period, the one it ended in); absent when no record covers it
  department_id?: number
  department_name?: string
  // where the person stands today (over, idle or under), only when the range includes today: the state the dashboard
  // counted and links here with ?state=. Absent for someone it did not count
  today_state?: 'over' | 'idle' | 'under'
  // period queries only
  abnormal_months?: { month: string; total_pct: number }[]
  months?: number
  projects: {
    project_id: number
    project_name: string
    project_code?: string
    percentage: number
    role?: string
  }[]
}

export interface AllocationAdjustment {
  id: number
  assignment_id: number
  employee_id: number
  project_id: number
  month: string
  original_pct: number
  adjusted_pct: number
  reason: string
  approved_by?: number
  approved_at?: string
  created_by: string
  created_at: string
}

export interface AllocationValidationResult {
  month: string
  total_employees: number
  valid_count: number
  invalid_count: number
  issues: {
    employee_id: number
    employee_name: string
    total_pct: number
    issue_type: string
    message: string
    months?: { month: string; total_pct: number; issue_type: string }[]
  }[]
}

export interface AssignmentShare {
  assignment_id: number
  allocation_pct: number
}

export interface RebalanceRequest {
  employee_id: number
  shares: AssignmentShare[]
}

export interface CreateAssignmentRequest {
  employee_id: number
  project_id: number
  role?: string
  join_date: string
  planned_leave?: string
  allocation_pct: number
  project_level?: string
  external_employee_no?: string
  business_domain?: string
  client_contact?: string
  mentor_name?: string
  rebalance?: AssignmentShare[]
  notes?: string
}

export interface UpdateAssignmentRequest {
  role?: string
  allocation_pct?: number
  planned_leave?: string
  project_level?: string
  external_employee_no?: string
  business_domain?: string
  client_contact?: string
  mentor_name?: string
  notes?: string
}

export type TrackingNoteCategory = 'general' | 'cert' | 'billing' | 'transfer' | 'onboarding'

export interface AssignmentTrackingNote {
  id: number
  employee_id: number
  project_id?: number
  assignment_id?: number
  category: TrackingNoteCategory | string
  event_date: string
  content: string
  is_pinned: boolean
  created_by: string
  updated_by: string
  created_at: string
  updated_at: string
  employee_name?: string
  employee_no?: string
  project_name?: string
}

export interface CreateTrackingNoteRequest {
  employee_id: number
  project_id?: number
  assignment_id?: number
  category?: string
  event_date?: string
  content: string
  is_pinned?: boolean
}

export interface UpdateTrackingNoteRequest {
  category?: string
  event_date?: string
  content?: string
  is_pinned?: boolean
}

export interface WithdrawResult {
  employee_id: number
  // the person's other assignments over the same days no longer total 100%
  rebalance_needed: boolean
}

export interface LeaveProjectRequest {
  leave_date: string
  reason?: string
}

// Moves a person to another project from a date: the old project ends the day before, the new one starts on it.
export interface TransferRequest {
  target_project_id: number
  effective_date: string
  allocation_pct?: number // share moved; omitted = all of it (less than the assignment's own leaves the rest on the old project)
  role?: string // on the new project; default: the old role
}

export interface TransferResult {
  from: ProjectAssignment
  to: ProjectAssignment
  remaining?: ProjectAssignment
}

export interface CreateAdjustmentRequest {
  assignment_id: number
  month: string
  adjusted_pct: number
  reason: string
}

// One row of the assignment change history. before/after hold only the values that changed (dates as YYYY-MM-DD);
// the client renders them in the user's language (see ChangeSummary), so no sentence comes from the server.
export type ChangeAction =
  | 'join'
  | 'leave'
  | 'transfer'
  | 'withdraw'
  | 'rebalance'
  | 'update'
  | 'adjustment_create'
  | 'adjustment_approve'
  | 'remark'

export const CHANGE_ACTIONS: ChangeAction[] = [
  'join', 'leave', 'transfer', 'withdraw', 'rebalance', 'update', 'adjustment_create', 'adjustment_approve', 'remark',
]

export interface AssignmentChangeLog {
  id: number
  occurred_at: string
  action: ChangeAction
  employee_id: number
  employee_name: string
  employee_no: string | null
  project_id: number | null
  project_name: string | null
  to_project_id: number | null
  to_project_name: string | null
  assignment_id: number | null
  related_assignment_ids: number[]
  batch_id: string | null
  effective_date: string | null
  before: Record<string, unknown> | null
  after: Record<string, unknown> | null
  remark: string | null
  operator_id: string | null
  operator_name: string | null // null: unknown (rows rebuilt from older data)
  source: 'live' | 'backfill'
}

export interface AssignmentChangeLogPage {
  items: AssignmentChangeLog[]
  total: number
  page: number
  page_size: number
}

export interface ChangeLogFilter {
  project?: string
  employee?: string
  project_id?: number
  employee_id?: number
  operator?: string
  action?: ChangeAction[]
  start_date?: string // Beijing day, YYYY-MM-DD
  end_date?: string
  has_remark?: boolean
  sort?: 'occurred_at' | 'effective_date'
  order?: 'asc' | 'desc'
  page?: number
  page_size?: number
}

export interface AddChangeRemarkRequest {
  employee_id: number
  project_id?: number
  assignment_id?: number
  remark: string // 1 to 500 characters
}

// A remark is at most this many characters (the server counts characters, not bytes).
export const CHANGE_REMARK_MAX = 500

// A single month ('YYYY-MM') or a period ({start, end}); start === end is sent as a single month.
export type MonthQuery = string | { start: string; end: string }

function monthParams(q: MonthQuery): Record<string, string> {
  if (typeof q === 'string') return { month: q }
  if (q.start === q.end) return { month: q.start }
  return { start_month: q.start, end_month: q.end }
}

// API
export const allocationApi = {
  // Assignments
  listAssignments: async (params?: {
    employee_id?: number
    project_id?: number
    status?: string
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<ProjectAssignment>>> => {
    const query = new URLSearchParams()
    if (params?.employee_id) query.set('employee_id', String(params.employee_id))
    if (params?.project_id) query.set('project_id', String(params.project_id))
    if (params?.status) query.set('status', params.status)
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/allocations/assignments?${query}`) as Promise<ApiResponse<PaginatedResponse<ProjectAssignment>>>
  },

  createAssignment: async (data: CreateAssignmentRequest): Promise<ApiResponse<ProjectAssignment>> => {
    return apiClient.post('/api/allocations/assignments', data) as Promise<ApiResponse<ProjectAssignment>>
  },

  updateAssignment: async (assignmentId: number, data: UpdateAssignmentRequest): Promise<ApiResponse<ProjectAssignment>> => {
    return apiClient.put(`/api/allocations/assignments/${assignmentId}`, data) as Promise<ApiResponse<ProjectAssignment>>
  },

  rebalance: async (data: RebalanceRequest): Promise<ApiResponse<ProjectAssignment[]>> => {
    return apiClient.post('/api/allocations/rebalance', data) as Promise<ApiResponse<ProjectAssignment[]>>
  },

  leaveProject: async (assignmentId: number, data: LeaveProjectRequest): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/allocations/assignments/${assignmentId}/leave`, data) as Promise<ApiResponse<null>>
  },

  transferAssignment: async (assignmentId: number, data: TransferRequest): Promise<ApiResponse<TransferResult>> => {
    return apiClient.post(`/api/allocations/assignments/${assignmentId}/transfer`, data) as Promise<ApiResponse<TransferResult>>
  },

  // Takes back an assignment that was a mistake (needs allocation:withdraw); a stint that really happened and
  // ended is left with leaveProject instead.
  withdrawAssignment: async (assignmentId: number, reason: string): Promise<ApiResponse<WithdrawResult>> => {
    return apiClient.post(`/api/allocations/assignments/${assignmentId}/withdraw`, { reason }) as Promise<ApiResponse<WithdrawResult>>
  },

  // Monthly Allocations
  getMonthlyAllocations: async (month: MonthQuery): Promise<ApiResponse<MonthlyAllocation[]>> => {
    return apiClient.get('/api/allocations/monthly', { params: monthParams(month) }) as Promise<ApiResponse<MonthlyAllocation[]>>
  },

  getEmployeeMonthlyAllocation: async (employeeId: number, month: string): Promise<ApiResponse<MonthlyAllocation>> => {
    return apiClient.get(`/api/allocations/employee/${employeeId}?month=${month}`) as Promise<ApiResponse<MonthlyAllocation>>
  },

  getProjectMonthlyAllocation: async (projectId: number, month: string): Promise<ApiResponse<MonthlyAllocation[]>> => {
    return apiClient.get(`/api/allocations/project/${projectId}?month=${month}`) as Promise<ApiResponse<MonthlyAllocation[]>>
  },

  getUnallocatedEmployees: async (month: string): Promise<ApiResponse<{ employees: { id: number; name: string; employee_no: string }[] }>> => {
    return apiClient.get(`/api/allocations/unallocated?month=${month}`) as Promise<ApiResponse<{ employees: { id: number; name: string; employee_no: string }[] }>>
  },

  getAllocationAnomalies: async (month: MonthQuery): Promise<ApiResponse<AllocationValidationResult>> => {
    return apiClient.get('/api/allocations/anomalies', { params: monthParams(month) }) as Promise<ApiResponse<AllocationValidationResult>>
  },

  recalculate: async (month: MonthQuery): Promise<ApiResponse<null>> => {
    return apiClient.post('/api/allocations/recalculate', monthParams(month)) as Promise<ApiResponse<null>>
  },

  // Adjustments
  createAdjustment: async (data: CreateAdjustmentRequest): Promise<ApiResponse<AllocationAdjustment>> => {
    return apiClient.post('/api/allocations/adjustments', data) as Promise<ApiResponse<AllocationAdjustment>>
  },

  listAdjustments: async (params?: {
    employee_id?: number
    project_id?: number
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<AllocationAdjustment>>> => {
    const query = new URLSearchParams()
    if (params?.employee_id) query.set('employee_id', String(params.employee_id))
    if (params?.project_id) query.set('project_id', String(params.project_id))
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/allocations/adjustments?${query}`) as Promise<ApiResponse<PaginatedResponse<AllocationAdjustment>>>
  },

  // Change history
  listChanges: async (filter: ChangeLogFilter): Promise<ApiResponse<AssignmentChangeLogPage>> => {
    const { action, ...rest } = filter
    const params: Record<string, string | number | boolean> = {}
    for (const [key, value] of Object.entries(rest)) {
      if (value !== undefined && value !== '' && value !== false) params[key] = value as string | number | boolean
    }
    if (action?.length) params.action = action.join(',')
    return apiClient.get('/api/allocations/changes', { params }) as Promise<ApiResponse<AssignmentChangeLogPage>>
  },

  // Appends a remark to a person's history (needs allocation:edit); remarks cannot be edited or deleted.
  addChangeRemark: async (data: AddChangeRemarkRequest): Promise<ApiResponse<AssignmentChangeLog>> => {
    return apiClient.post('/api/allocations/changes/remarks', data) as Promise<ApiResponse<AssignmentChangeLog>>
  },

  // Editable tracking notes for project assignments / members
  listTrackingNotes: async (params: {
    employee_id?: number
    project_id?: number
    assignment_id?: number
    category?: string
  }): Promise<ApiResponse<AssignmentTrackingNote[]>> => {
    return apiClient.get('/api/allocations/tracking-notes', { params }) as Promise<ApiResponse<AssignmentTrackingNote[]>>
  },

  createTrackingNote: async (data: CreateTrackingNoteRequest): Promise<ApiResponse<AssignmentTrackingNote>> => {
    return apiClient.post('/api/allocations/tracking-notes', data) as Promise<ApiResponse<AssignmentTrackingNote>>
  },

  updateTrackingNote: async (id: number, data: UpdateTrackingNoteRequest): Promise<ApiResponse<AssignmentTrackingNote>> => {
    return apiClient.put(`/api/allocations/tracking-notes/${id}`, data) as Promise<ApiResponse<AssignmentTrackingNote>>
  },

  deleteTrackingNote: async (id: number): Promise<ApiResponse<{ message: string }>> => {
    return apiClient.delete(`/api/allocations/tracking-notes/${id}`) as Promise<ApiResponse<{ message: string }>>
  },
}

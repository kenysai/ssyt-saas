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
  notes?: string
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
  }
}

export interface MonthlyAllocation {
  employee_id: number
  employee_name: string
  month: string
  total_pct: number
  is_valid: boolean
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
  rebalance?: AssignmentShare[]
  notes?: string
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
}

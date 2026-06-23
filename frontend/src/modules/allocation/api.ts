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
  }[]
}

export interface CreateAssignmentRequest {
  employee_id: number
  project_id: number
  role?: string
  join_date: string
  planned_leave?: string
  allocation_pct: number
  notes?: string
}

export interface LeaveProjectRequest {
  leave_date: string
  reason?: string
}

export interface CreateAdjustmentRequest {
  assignment_id: number
  month: string
  adjusted_pct: number
  reason: string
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

  leaveProject: async (assignmentId: number, data: LeaveProjectRequest): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/allocations/assignments/${assignmentId}/leave`, data) as Promise<ApiResponse<null>>
  },

  // Monthly Allocations
  getMonthlyAllocations: async (month: string): Promise<ApiResponse<MonthlyAllocation[]>> => {
    return apiClient.get(`/api/allocations/monthly?month=${month}`) as Promise<ApiResponse<MonthlyAllocation[]>>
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

  getAllocationAnomalies: async (month: string): Promise<ApiResponse<AllocationValidationResult>> => {
    return apiClient.get(`/api/allocations/anomalies?month=${month}`) as Promise<ApiResponse<AllocationValidationResult>>
  },

  recalculate: async (month: string): Promise<ApiResponse<null>> => {
    return apiClient.post('/api/allocations/recalculate', { month }) as Promise<ApiResponse<null>>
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

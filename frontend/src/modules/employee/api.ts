import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Types
export type BaseLevel = 'intern' | 'junior' | 'mid' | 'senior' | 'staff' | 'expert'

export const BASE_LEVEL_LABELS: Record<BaseLevel, string> = {
  intern: '实习',
  junior: '初级',
  mid: '中级',
  senior: '高级',
  staff: '资深',
  expert: '专家',
}

export interface Employee {
  id: number
  name: string
  employee_no: string
  wecom_userid?: string
  email?: string
  phone?: string
  avatar?: string
  thumb_avatar?: string
  qrcode?: string
  gender?: string
  english_name?: string
  position?: string
  external_position?: string
  main_department_id?: number
  hide_mobile?: boolean
  is_project_resource: boolean
  base_level: BaseLevel
  tech_stack?: string[]
  status: 'active' | 'inactive' | 'resigned' | 'pending'
  wecom_status?: number
  hire_date?: string
  resign_date?: string
  birth_date?: string
  address?: string
  emergency_contact?: string
  emergency_phone?: string
  created_at: string
  updated_at: string
  departments?: EmployeeDepartment[]
  company_id?: number
  company?: { id: number; name: string; display_name?: string }
  workplace_id?: number
  workplace?: EmployeeWorkplace
  base_city?: string
  // The Base地 as the 省-市 dictionary has it (`district_code`); a name typed by hand lives in `base_city`, and only
  // one of the two is ever set. `district_name` is what a list shows: 浙江 / 杭州, or 香港 for a province.
  district_code: string | null
  district_name?: string | null
  // Running project assignments; the list endpoint fills these, other endpoints leave them out.
  projects?: EmployeeProject[]
}

export interface EmployeeProject {
  id: number
  name: string
  code?: string
  assignment_id: number
  allocation_pct: number
  role?: string
  join_date: string
}

// The workplace as an employee row carries it; still filled when the workplace was deleted after it was picked.
export interface EmployeeWorkplace {
  id: number
  name: string
}

// One option of the Base地 field: the maintained active cities first (listed, in the list's order),
// then other texts employees already use.
export interface BaseCitySuggestion {
  value: string
  count: number
  listed: boolean
}

// Where the person was posted, oldest first: a transfer ends one stretch the day it opens the next, so
// [from, to) are the days that belong to it. to = null means it still runs.
export interface TimelinePosting {
  department_id: number
  department_name: string
  is_primary: boolean
  from: string
  to: string | null
}

// One stay on one project: the percentage that was agreed when they joined, not what a month worked out to.
export interface TimelineAssignment {
  id: number
  project_id: number
  project_name: string
  status: string
  percentage: number
  join_date: string
  leave_date: string | null
  planned_leave: string | null
}

// The history of one person as it was written, which today's departments and assignments cannot say.
export interface EmployeeTimeline {
  postings: TimelinePosting[]
  assignments: TimelineAssignment[]
}

export interface EmployeeDepartment {
  id: number
  employee_id: number
  department_id: number
  is_primary: boolean
  department?: {
    id: number
    name: string
  }
}

// The little a person picker needs; open to the pages that only let someone choose a person.
export interface EmployeeOption {
  id: number
  name: string
  employee_no: string
  status: string
  position: string
  department_ids: number[] // primary first
  department_name: string // the primary department's name
  district_code?: string | null
  district_name?: string | null
}

export interface CreateEmployeeRequest {
  name: string
  employee_no?: string
  company_id?: number
  workplace_id?: number // must belong to company_id
  base_city?: string
  // The 省-市 dictionary's code; `base_city` and it are two answers to one question and only one may be sent.
  district_code?: string | null
  wecom_userid?: string
  email?: string
  phone?: string
  avatar?: string
  thumb_avatar?: string
  qrcode?: string
  gender?: string
  english_name?: string
  position?: string
  external_position?: string
  main_department_id?: number
  hide_mobile?: boolean
  is_project_resource?: boolean
  base_level?: BaseLevel
  tech_stack?: string[]
  hire_date?: string
  birth_date?: string
  identity_number?: string
  address?: string
  emergency_contact?: string
  emergency_phone?: string
  department_ids?: number[]
  primary_dept_id?: number
  project_id?: number
}

export interface UpdateEmployeeRequest {
  name?: string
  company_id?: number
  workplace_id?: number // omitted = unchanged, 0 = clear
  base_city?: string // omitted = unchanged, '' = clear
  district_code?: string | null // omitted = unchanged, null = clear; sending one side clears the other
  email?: string
  phone?: string
  avatar?: string
  thumb_avatar?: string
  qrcode?: string
  gender?: string
  english_name?: string
  position?: string
  external_position?: string
  main_department_id?: number
  hide_mobile?: boolean
  is_project_resource?: boolean
  base_level?: BaseLevel
  tech_stack?: string[]
  hire_date?: string
  birth_date?: string
  identity_number?: string
  address?: string
  emergency_contact?: string
  emergency_phone?: string
  department_ids?: number[]
  primary_dept_id?: number
  // The day the departments of this edit apply from (YYYY-MM-DD); omitted = today. It is what records a transfer
  // that was decided after the fact, so the month it belongs to can be corrected.
  effective_date?: string
}

// Project Assignment with level
export interface ProjectAssignment {
  id: number
  employee_id: number
  project_id: number
  role?: string
  status: 'active' | 'left' | 'planned' | 'suspended'
  join_date: string
  leave_date?: string
  planned_leave?: string
  allocation_pct: number
  project_level?: string  // 员工在该项目的等级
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

// Employee Project Certification
export interface EmployeeProjectCertification {
  id: number
  employee_id: number
  project_id: number
  level: string           // 认证等级，如 L1, L2, L3
  certified_at: string    // 认证时间
  notes?: string
  created_at: string
  updated_at?: string
  deleted_at?: string
  project?: {
    id: number
    name: string
    code?: string
  }
  employee?: {
    id: number
    name: string
    employee_no: string
  }
}

// Employee Client Certification
export interface EmployeeClientCertification {
  id: number
  employee_id: number
  client_id: number
  level: string           // 认证等级，如 L1, L2, L3
  certified_at: string    // 认证时间
  notes?: string
  created_at: string
  updated_at: string
  deleted_at?: string
  client?: {
    id: number
    name: string
  }
  employee?: {
    id: number
    name: string
    employee_no: string
  }
}

// Employee All Certifications (client + project)
export interface EmployeeAllCertifications {
  client_certifications: EmployeeClientCertification[]
  project_certifications: EmployeeProjectCertification[]
  client_certifications_by_client?: Record<number, EmployeeClientCertification[]>
  project_certifications_by_project?: Record<number, EmployeeProjectCertification[]>
}

export interface CreateCertificationRequest {
  employee_id: number
  project_id: number
  level: string
  certified_at: string    // YYYY-MM-DD
  notes?: string
}

export interface CreateClientCertificationRequest {
  employee_id: number
  client_id: number
  level: string
  certified_at: string    // YYYY-MM-DD
  notes?: string
}

export interface UpdateCertificationRequest {
  level?: string
  certified_at?: string    // YYYY-MM-DD
  notes?: string
}

// Certification API (Project)
export const certificationApi = {
  list: async (params?: { employee_id?: number; project_id?: number }): Promise<ApiResponse<EmployeeProjectCertification[]>> => {
    const query = new URLSearchParams()
    if (params?.employee_id) query.set('employee_id', String(params.employee_id))
    if (params?.project_id) query.set('project_id', String(params.project_id))
    return apiClient.get(`/api/certifications?${query}`) as Promise<ApiResponse<EmployeeProjectCertification[]>>
  },

  create: async (data: CreateCertificationRequest): Promise<ApiResponse<EmployeeProjectCertification>> => {
    return apiClient.post('/api/certifications', data) as Promise<ApiResponse<EmployeeProjectCertification>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/certifications/${id}`) as Promise<ApiResponse<null>>
  },

  // 获取员工所有认证（客户认证 + 项目认证）
  getAllByEmployee: async (employeeId: number): Promise<ApiResponse<EmployeeAllCertifications>> => {
    return apiClient.get(`/api/allocations/certifications/employee/${employeeId}`) as Promise<ApiResponse<EmployeeAllCertifications>>
  },

  // The same for several employees at once (at most 1000), as two flat lists: one request instead of one per person.
  getByEmployees: async (employeeIds: number[]): Promise<ApiResponse<EmployeeAllCertifications>> => {
    return apiClient.get('/api/allocations/certifications/employees', { params: { ids: employeeIds.join(',') } }) as Promise<ApiResponse<EmployeeAllCertifications>>
  },
}

// Client Certification API
export const clientCertificationApi = {
  list: async (params?: { employee_id?: number; client_id?: number }): Promise<ApiResponse<EmployeeClientCertification[]>> => {
    const query = new URLSearchParams()
    if (params?.employee_id) query.set('employee_id', String(params.employee_id))
    if (params?.client_id) query.set('client_id', String(params.client_id))
    return apiClient.get(`/api/client-certifications?${query}`) as Promise<ApiResponse<EmployeeClientCertification[]>>
  },

  create: async (data: CreateClientCertificationRequest): Promise<ApiResponse<EmployeeClientCertification>> => {
    return apiClient.post('/api/client-certifications', data) as Promise<ApiResponse<EmployeeClientCertification>>
  },

  update: async (id: number, data: UpdateCertificationRequest): Promise<ApiResponse<EmployeeClientCertification>> => {
    return apiClient.put(`/api/client-certifications/${id}`, data) as Promise<ApiResponse<EmployeeClientCertification>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/client-certifications/${id}`) as Promise<ApiResponse<null>>
  },
}

// Assignment API (extended)
export const assignmentApi = {
  list: async (params?: { employee_id?: number; project_id?: number; status?: string }): Promise<ApiResponse<{ items: ProjectAssignment[]; total: number }>> => {
    const query = new URLSearchParams()
    if (params?.employee_id) query.set('employee_id', String(params.employee_id))
    if (params?.project_id) query.set('project_id', String(params.project_id))
    if (params?.status) query.set('status', params.status)
    return apiClient.get(`/api/allocations/assignments?${query}`) as Promise<ApiResponse<{ items: ProjectAssignment[]; total: number }>>
  },

  update: async (id: number, data: { project_level?: string; role?: string; allocation_pct?: number }): Promise<ApiResponse<ProjectAssignment>> => {
    return apiClient.put(`/api/allocations/assignments/${id}`, data) as Promise<ApiResponse<ProjectAssignment>>
  },
}

export interface AssignDepartmentRequest {
  department_id: number
  is_primary?: boolean
}

export interface ResignRequest {
  resign_date: string
  reason?: string
  // also return the assets the employee holds; the assignments always end on the resign date
  return_assets?: boolean
}

export type ResignResponse = Employee & { ended_assignments: number; returned_assets: number }

export interface ImportEmployeeRow {
  name: string
  employee_no: string
  wecom_userid?: string   // 企业微信账号
  gender?: string
  email?: string
  phone?: string
  telephone?: string      // 座机
  english_name?: string   // 英文名
  alias?: string          // 别名
  position?: string
  base_level?: string
  tech_stack?: string[]   // 技术栈
  hire_date?: string
  department_ids?: number[]
  department_unmatched?: string[] // client only (stripped before sending): department names in the file that matched no single department
  primary_dept_id?: number
  base_city?: string      // Base地
  workplace?: string      // 职场名称（在该行所属公司内匹配）
  role?: string           // 人员管控表的「角色」，仅在按角色更新技术栈时使用
}

export interface ImportResultRow {
  employee_no: string
  name: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportResultRow[]
  duplicates?: string[]
}

export interface AuditLog {
  id: number
  employee_id: number
  action: string
  field_name?: string
  old_value?: string
  new_value?: string
  changed_by: string
  changed_at: string
  remark?: string
}

// Pay history (employee:view-salary reads, employee:edit-salary writes). The first record of an employee is the
// onboarding pay, the next ones are adjustments; status says which one is in force today.
export interface EmployeeSalaryRecord {
  id: number
  employee_id: number
  kind: 'onboarding' | 'adjustment'
  salary: number
  salary_frequency: 'monthly' | 'annual' | 'hourly'
  effective_date: string
  reason: string
  created_by: string
  created_at: string
  status: 'current' | 'pending' | 'past'
}

export type DisciplineKind = 'reward' | 'penalty'

// Rewards and penalties (employee:view-discipline reads, employee:edit-discipline writes).
export interface EmployeeDisciplineRecord {
  id: number
  employee_id: number
  kind: DisciplineKind
  category: string
  amount: number | null
  occurred_on: string
  reason: string
  created_by: string
  created_at: string
  attachment_count: number
}

export interface CreateDisciplineRecordRequest {
  kind: DisciplineKind
  category: string
  amount?: number
  occurred_on: string
  reason: string
}

export interface DisciplineAttachment {
  id: number
  record_id: number
  file_name: string
  content_type: string
  size: number
  uploaded_by: string
  uploaded_at: string
}

export const DISCIPLINE_CATEGORIES: Record<DisciplineKind, string[]> = {
  reward: ['commendation', 'bonus', 'honor'],
  penalty: ['notice', 'warning', 'demerit', 'fine', 'other'],
}
export const MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024
export const MAX_ATTACHMENTS = 5

export interface CreateSalaryRecordRequest {
  salary: number
  salary_frequency: string
  effective_date: string // YYYY-MM-DD
  reason?: string
}

// API
export const employeeApi = {
  // People to choose from (employed today by default; ?status= or ?employment= overrides). Needs no right to read
  // employee records.
  options: async (params?: { name?: string; status?: string; employment?: string; limit?: number }): Promise<ApiResponse<EmployeeOption[]>> => {
    return apiClient.get('/api/employees/options', { params }) as Promise<ApiResponse<EmployeeOption[]>>
  },

  // Options of the Base地 field, within the caller's data scope
  baseCities: async (): Promise<ApiResponse<BaseCitySuggestion[]>> => {
    return apiClient.get('/api/employees/base-cities') as Promise<ApiResponse<BaseCitySuggestion[]>>
  },

  list: async (params?: {
    name?: string
    employee_no?: string
    department_id?: number
    project_id?: number
    company_id?: number
    workplace_id?: number // -1 = without a workplace
    base_city?: string
    district_code?: string // a district code: a province takes in every city under it, a city is exact
    no_base_city?: boolean // true = neither a Base地 nor a hand-typed city
    status?: string
    // on the payroll today / already left / everyone; the stored status is a different question
    employment?: 'current' | 'upcoming' | 'left' | 'all'
    gender?: string
    position?: string
    base_level?: string
    sort?: string
    order?: 'asc' | 'desc'
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<Employee>>> => {
    const query = new URLSearchParams()
    if (params?.name) query.set('name', params.name)
    if (params?.employee_no) query.set('employee_no', params.employee_no)
    if (params?.department_id !== undefined && params.department_id !== 0) query.set('department_id', String(params.department_id))
    if (params?.project_id !== undefined && params.project_id !== 0) query.set('project_id', String(params.project_id))
    if (params?.company_id) query.set('company_id', String(params.company_id))
    if (params?.workplace_id) query.set('workplace_id', String(params.workplace_id))
    if (params?.no_base_city) query.set('no_base_city', 'true')
    else if (params?.base_city) query.set('base_city', params.base_city)
    if (params?.district_code) query.set('district_code', params.district_code)
    if (params?.status) query.set('status', params.status)
    if (params?.employment) query.set('employment', params.employment)
    if (params?.gender) query.set('gender', params.gender)
    if (params?.position) query.set('position', params.position)
    if (params?.base_level) query.set('base_level', params.base_level)
    if (params?.sort) query.set('sort', params.sort)
    if (params?.order) query.set('order', params.order)
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/employees?${query}`) as Promise<ApiResponse<PaginatedResponse<Employee>>>
  },

  get: async (id: number): Promise<ApiResponse<Employee>> => {
    return apiClient.get(`/api/employees/${id}`) as Promise<ApiResponse<Employee>>
  },

  create: async (data: CreateEmployeeRequest): Promise<ApiResponse<Employee>> => {
    return apiClient.post('/api/employees', data) as Promise<ApiResponse<Employee>>
  },

  update: async (id: number, data: UpdateEmployeeRequest): Promise<ApiResponse<Employee>> => {
    return apiClient.put(`/api/employees/${id}`, data) as Promise<ApiResponse<Employee>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/employees/${id}`) as Promise<ApiResponse<null>>
  },

  // Where the person was posted and what they worked on, as the record has it
  timeline: async (id: number): Promise<ApiResponse<EmployeeTimeline>> => {
    return apiClient.get(`/api/employees/${id}/timeline`) as Promise<ApiResponse<EmployeeTimeline>>
  },

  assignDepartment: async (id: number, data: AssignDepartmentRequest): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/employees/${id}/departments`, data) as Promise<ApiResponse<null>>
  },

  removeDepartment: async (id: number, deptId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/employees/${id}/departments/${deptId}`) as Promise<ApiResponse<null>>
  },

  resign: async (id: number, data: ResignRequest): Promise<ApiResponse<ResignResponse>> => {
    return apiClient.post(`/api/employees/${id}/resign`, data) as Promise<ApiResponse<ResignResponse>>
  },

  getAuditLogs: async (id: number, limit?: number): Promise<ApiResponse<{ items: AuditLog[]; total: number }>> => {
    const query = limit ? `?limit=${limit}` : ''
    return apiClient.get(`/api/employees/${id}/audit-logs${query}`) as Promise<ApiResponse<{ items: AuditLog[]; total: number }>>
  },

  import: async (rows: ImportEmployeeRow[], overwrite: boolean): Promise<ApiResponse<ImportResult>> => {
    return apiClient.post('/api/employees/import', { rows, overwrite }) as Promise<ApiResponse<ImportResult>>
  },

  listSalaryRecords: async (id: number): Promise<ApiResponse<EmployeeSalaryRecord[]>> => {
    return apiClient.get(`/api/employees/${id}/salary-records`) as Promise<ApiResponse<EmployeeSalaryRecord[]>>
  },

  createSalaryRecord: async (id: number, data: CreateSalaryRecordRequest): Promise<ApiResponse<EmployeeSalaryRecord>> => {
    return apiClient.post(`/api/employees/${id}/salary-records`, data) as Promise<ApiResponse<EmployeeSalaryRecord>>
  },

  deleteSalaryRecord: async (id: number, recordId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/employees/${id}/salary-records/${recordId}`) as Promise<ApiResponse<null>>
  },
  listDisciplineRecords: async (id: number): Promise<ApiResponse<EmployeeDisciplineRecord[]>> => {
    return apiClient.get(`/api/employees/${id}/discipline-records`) as Promise<ApiResponse<EmployeeDisciplineRecord[]>>
  },

  createDisciplineRecord: async (id: number, data: CreateDisciplineRecordRequest): Promise<ApiResponse<EmployeeDisciplineRecord>> => {
    return apiClient.post(`/api/employees/${id}/discipline-records`, data) as Promise<ApiResponse<EmployeeDisciplineRecord>>
  },

  deleteDisciplineRecord: async (id: number, recordId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/employees/${id}/discipline-records/${recordId}`) as Promise<ApiResponse<null>>
  },

  listDisciplineAttachments: async (id: number, recordId: number): Promise<ApiResponse<DisciplineAttachment[]>> => {
    return apiClient.get(`/api/employees/${id}/discipline-records/${recordId}/attachments`) as Promise<ApiResponse<DisciplineAttachment[]>>
  },

  uploadDisciplineAttachment: async (id: number, recordId: number, file: File): Promise<ApiResponse<DisciplineAttachment>> => {
    const form = new FormData()
    form.append('file', file)
    // naming multipart/form-data keeps the FormData a form (the default JSON header turns it into a JSON object)
    return apiClient.post(`/api/employees/${id}/discipline-records/${recordId}/attachments`, form, { timeout: 120_000, headers: { 'Content-Type': 'multipart/form-data' } }) as Promise<ApiResponse<DisciplineAttachment>>
  },

  downloadDisciplineAttachment: async (id: number, recordId: number, attachmentId: number): Promise<Blob> => {
    return apiClient.get(`/api/employees/${id}/discipline-records/${recordId}/attachments/${attachmentId}`, { responseType: 'blob', timeout: 120_000 }) as Promise<Blob>
  },

  deleteDisciplineAttachment: async (id: number, recordId: number, attachmentId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/employees/${id}/discipline-records/${recordId}/attachments/${attachmentId}`) as Promise<ApiResponse<null>>
  },

}

import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Types
export interface Job {
  id: number
  title: string
  code?: string
  department_id?: number
  location?: string
  employment_type: string
  status: string
  headcount: number
  filled_count: number
  min_salary?: number
  max_salary?: number
  currency?: string
  min_experience?: number
  max_experience?: number
  min_education?: string
  responsibilities?: string
  requirements?: string
  benefits?: string
  posted_at?: string
  closed_at?: string
  created_at: string
  updated_at: string
  department?: {
    id: number
    name: string
  }
}

export interface Candidate {
  id: number
  name: string
  email?: string
  phone: string
  source: string
  source_detail?: string
  status: string
  current_company?: string
  current_title?: string
  experience?: number
  education?: string
  location?: string
  expected_salary?: number
  currency?: string
  available_date?: string
  resume_url?: string
  linkedin_url?: string
  notes?: string
  created_at: string
  updated_at: string
  applications?: Application[]
}

export interface Application {
  id: number
  candidate_id: number
  job_id: number
  status: string
  applied_at: string
  updated_at: string
  candidate?: Candidate
  job?: Job
}

export interface Interview {
  id: number
  application_id: number
  type: string
  round: number
  status: string
  scheduled_at?: string
  duration?: number
  location?: string
  notes?: string
  feedback?: string
  rating?: number
  recommendation?: string
  created_at: string
  updated_at: string
  interviewers?: Interviewer[]
}

export interface Interviewer {
  id: number
  interview_id: number
  employee_id: number
  is_primary: boolean
  feedback?: string
  rating?: number
}

export interface Offer {
  id: number
  application_id: number
  status: string
  position_title: string
  department_id?: number
  salary: number
  currency: string
  salary_frequency: string
  bonus?: number
  start_date?: string
  probation_months?: number
  work_location?: string
  benefits?: string
  notes?: string
  wecom_approval_instance_id?: string
  sent_at?: string
  expires_at?: string
  responded_at?: string
  created_at: string
  updated_at: string
  application?: Application
}

export interface CandidateTrackLog {
  id: number
  candidate_id: number
  action: string
  from_stage?: string
  to_stage?: string
  note?: string
  operator_id?: number
  created_at: string
}

export interface CandidateAttachment {
  id: number
  candidate_id: number
  name: string
  file_type?: string
  file_url?: string
  file_size?: number
  uploaded_by?: number
  uploaded_at: string
}

// Request types
export interface CreateJobRequest {
  title: string
  code?: string
  department_id?: number
  location?: string
  employment_type: string
  headcount?: number
  min_salary?: number
  max_salary?: number
  currency?: string
  min_experience?: number
  max_experience?: number
  min_education?: string
  responsibilities?: string
  requirements?: string
  benefits?: string
}

export interface CreateCandidateRequest {
  name: string
  email?: string
  phone: string
  source: string
  source_detail?: string
  current_company?: string
  current_title?: string
  experience?: number
  education?: string
  location?: string
  expected_salary?: number
  currency?: string
  available_date?: string
  resume_url?: string
  linkedin_url?: string
  notes?: string
}

export interface CreateApplicationRequest {
  candidate_id: number
  job_id: number
}

export interface CreateInterviewRequest {
  application_id: number
  type: string
  round: number
  scheduled_at?: string
  duration?: number
  location?: string
  interviewer_ids?: number[]
}

export interface CreateOfferRequest {
  application_id: number
  position_title: string
  department_id?: number
  salary: number
  currency: string
  salary_frequency: string
  bonus?: number
  start_date?: string
  probation_months?: number
  work_location?: string
  benefits?: string
  notes?: string
  expires_at?: string
}

// API
export const jobApi = {
  list: async (params?: {
    title?: string
    department_id?: number
    status?: string
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<Job>>> => {
    const query = new URLSearchParams()
    if (params?.title) query.set('title', params.title)
    if (params?.department_id) query.set('department_id', String(params.department_id))
    if (params?.status) query.set('status', params.status)
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/jobs?${query}`) as Promise<ApiResponse<PaginatedResponse<Job>>>
  },

  get: async (id: number): Promise<ApiResponse<Job>> => {
    return apiClient.get(`/api/jobs/${id}`) as Promise<ApiResponse<Job>>
  },

  create: async (data: CreateJobRequest): Promise<ApiResponse<Job>> => {
    return apiClient.post('/api/jobs', data) as Promise<ApiResponse<Job>>
  },

  update: async (id: number, data: Partial<CreateJobRequest>): Promise<ApiResponse<Job>> => {
    return apiClient.put(`/api/jobs/${id}`, data) as Promise<ApiResponse<Job>>
  },

  updateStatus: async (id: number, status: string): Promise<ApiResponse<{ success: boolean }>> => {
    return apiClient.put(`/api/jobs/${id}/status`, { status }) as Promise<ApiResponse<{ success: boolean }>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/jobs/${id}`) as Promise<ApiResponse<null>>
  },
}

export const candidateApi = {
  list: async (params?: {
    name?: string
    status?: string
    source?: string
    job_id?: number
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<Candidate>>> => {
    const query = new URLSearchParams()
    if (params?.name) query.set('name', params.name)
    if (params?.status) query.set('status', params.status)
    if (params?.source) query.set('source', params.source)
    if (params?.job_id) query.set('job_id', String(params.job_id))
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/candidates?${query}`) as Promise<ApiResponse<PaginatedResponse<Candidate>>>
  },

  get: async (id: number): Promise<ApiResponse<Candidate>> => {
    return apiClient.get(`/api/candidates/${id}`) as Promise<ApiResponse<Candidate>>
  },

  create: async (data: CreateCandidateRequest): Promise<ApiResponse<Candidate>> => {
    return apiClient.post('/api/candidates', data) as Promise<ApiResponse<Candidate>>
  },

  update: async (id: number, data: Partial<CreateCandidateRequest>): Promise<ApiResponse<Candidate>> => {
    return apiClient.put(`/api/candidates/${id}`, data) as Promise<ApiResponse<Candidate>>
  },

  getTrackLogs: async (id: number): Promise<ApiResponse<{ items: CandidateTrackLog[]; total: number }>> => {
    return apiClient.get(`/api/candidates/${id}/track-logs`) as Promise<ApiResponse<{ items: CandidateTrackLog[]; total: number }>>
  },

  changeStage: async (id: number, data: { to_stage: string; note?: string }): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/candidates/${id}/change-stage`, data) as Promise<ApiResponse<null>>
  },

  getAttachments: async (id: number): Promise<ApiResponse<CandidateAttachment[]>> => {
    return apiClient.get(`/api/candidates/${id}/attachments`) as Promise<ApiResponse<CandidateAttachment[]>>
  },

  uploadAttachment: async (id: number, data: FormData): Promise<ApiResponse<CandidateAttachment>> => {
    return apiClient.post(`/api/candidates/${id}/attachments`, data) as Promise<ApiResponse<CandidateAttachment>>
  },

  deleteAttachment: async (candidateId: number, attachmentId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/candidates/${candidateId}/attachments/${attachmentId}`) as Promise<ApiResponse<null>>
  },
}

export const applicationApi = {
  create: async (data: CreateApplicationRequest): Promise<ApiResponse<Application>> => {
    return apiClient.post('/api/applications', data) as Promise<ApiResponse<Application>>
  },

  get: async (id: number): Promise<ApiResponse<Application>> => {
    return apiClient.get(`/api/applications/${id}`) as Promise<ApiResponse<Application>>
  },

  update: async (id: number, data: Partial<CreateApplicationRequest>): Promise<ApiResponse<Application>> => {
    return apiClient.put(`/api/applications/${id}`, data) as Promise<ApiResponse<Application>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/applications/${id}`) as Promise<ApiResponse<null>>
  },
}

export const interviewApi = {
  create: async (data: CreateInterviewRequest): Promise<ApiResponse<Interview>> => {
    return apiClient.post('/api/interviews', data) as Promise<ApiResponse<Interview>>
  },

  get: async (id: number): Promise<ApiResponse<Interview>> => {
    return apiClient.get(`/api/interviews/${id}`) as Promise<ApiResponse<Interview>>
  },

  update: async (id: number, data: Partial<CreateInterviewRequest & { feedback?: string; rating?: number }>): Promise<ApiResponse<Interview>> => {
    return apiClient.put(`/api/interviews/${id}`, data) as Promise<ApiResponse<Interview>>
  },

  complete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/interviews/${id}/complete`) as Promise<ApiResponse<null>>
  },
}

export const offerApi = {
  create: async (data: CreateOfferRequest): Promise<ApiResponse<Offer>> => {
    return apiClient.post('/api/offers', data) as Promise<ApiResponse<Offer>>
  },

  get: async (id: number): Promise<ApiResponse<Offer>> => {
    return apiClient.get(`/api/offers/${id}`) as Promise<ApiResponse<Offer>>
  },

  update: async (id: number, data: Partial<CreateOfferRequest>): Promise<ApiResponse<Offer>> => {
    return apiClient.put(`/api/offers/${id}`, data) as Promise<ApiResponse<Offer>>
  },

  submitApproval: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/offers/${id}/submit-approval`) as Promise<ApiResponse<null>>
  },

  send: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/offers/${id}/send`) as Promise<ApiResponse<null>>
  },

  accept: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/offers/${id}/accept`) as Promise<ApiResponse<null>>
  },

  decline: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/offers/${id}/decline`) as Promise<ApiResponse<null>>
  },
}

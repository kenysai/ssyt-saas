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

export interface BatchImportResult {
  candidate_id: number
  name: string
  phone: string
  score: number
  advantages: string[]
  job_title: string
}

export interface BatchImportTask {
  task_id: string
  status: 'pending' | 'running' | 'done' | 'error'
  total: number
  done: number
  success_count: number
  dup_count: number
  fail_count: number
  current_file: string
  logs: string[]
  results: BatchImportResult[]
  operator: string
  created_at: string
}

export interface ResumeScore {
  // AI-extracted candidate profile fields, used to pre-fill the review form.
  // May be absent if the model couldn't determine them (or in heuristic-fallback
  // mode, where scoring runs without a configured AI provider).
  current_company?: string
  current_title?: string
  expected_salary?: number
  total_score: number
  dimensions: {
    tech_match: number
    background_match: number
    stability_match: number
  }
  core_advantages: string[]
  risk_warnings: string[]
  interview_suggestions: string
}

// Fields extracted from a resume without AI (regex), used to pre-fill the
// review form before human confirmation. Empty means "not detected", not an
// error — the reviewer fills it in (see internal/modules/recruitment/resume_basics.go).
export interface ResumeBasics {
  name: string
  phone: string
  email: string
  years_of_experience: number
}

// The persisted side of an AI resume analysis, echoed back to the server at
// commit time so it is written verbatim instead of re-running the model
// (see internal/modules/recruitment/resume_preview.go).
export interface ResumeAnalysis {
  ai_parsed_info: string
  ai_match_score: number
  work_experience: string
  ai_education: string
  project_experience: string
}

// POST /api/candidates/analyze — the "preview" half of the two-step
// analyze→confirm flow. A duplicate match short-circuits the AI scoring and
// returns only existing_candidate (no basics/score/analysis).
export interface AnalyzeResumeResult {
  duplicate: boolean
  existing_candidate?: Candidate
  basics?: ResumeBasics
  score?: ResumeScore
  analysis?: ResumeAnalysis
}

// Human-edited field values from the review step. Empty string means "use the
// extracted value / leave blank" (see internal/modules/recruitment/upload_create_candidate.go).
export interface CandidateOverrides {
  name: string
  email: string
  phone: string
  current_company: string
  current_title: string
  experience: string
  expected_salary: string
  notes: string
}

export interface WorkExperienceItem {
  company: string
  title: string
  start_date: string
  end_date: string
  description: string
}

export interface EducationInfo {
  highest_degree: string
  school: string
  major: string
  graduation_year: string
}

export interface ProjectItem {
  name: string
  role: string
  description: string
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
  // AI resume analysis (see internal/modules/recruitment/ai_analysis.go)
  ai_parsed_info?: string // raw JSON string of ResumeScore
  ai_match_score?: number
  analysis_status?: 'none' | 'analyzing' | 'done' | 'failed'
  // Structured resume sections extracted by AI (raw JSON strings)
  work_experience?: string // JSON: WorkExperienceItem[]
  project_experience?: string // JSON: ProjectItem[]
  ai_education?: string // JSON: EducationInfo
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

export interface UpdateInterviewRequest {
  scheduled_at?: string
  duration?: number
  location?: string
  notes?: string
  feedback?: string
  rating?: number
  recommendation?: string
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

  getApplications: async (id: number): Promise<ApiResponse<Application[]>> => {
    return apiClient.get(`/api/candidates/${id}/applications`) as Promise<ApiResponse<Application[]>>
  },

  changeStage: async (id: number, data: { to_stage: string; note?: string }): Promise<ApiResponse<null>> => {
    return apiClient.post(`/api/candidates/${id}/change-stage`, data) as Promise<ApiResponse<null>>
  },

  getAttachments: async (id: number): Promise<ApiResponse<CandidateAttachment[]>> => {
    return apiClient.get(`/api/candidates/${id}/attachments`) as Promise<ApiResponse<CandidateAttachment[]>>
  },

  uploadAttachment: async (id: number, data: FormData): Promise<ApiResponse<CandidateAttachment>> => {
    return apiClient.postForm(`/api/candidates/${id}/attachments`, data) as Promise<ApiResponse<CandidateAttachment>>
  },

  deleteAttachment: async (candidateId: number, attachmentId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/candidates/${candidateId}/attachments/${attachmentId}`) as Promise<ApiResponse<null>>
  },

  // Goes through apiClient (not window.open) so the Bearer token and 401
  // refresh apply; the response interceptor unwraps to the Blob itself.
  downloadAttachment: async (candidateId: number, attachmentId: number): Promise<Blob> => {
    return apiClient.get(`/api/candidates/${candidateId}/attachments/${attachmentId}/content`, {
      responseType: 'blob',
      timeout: 90000,
    }) as Promise<Blob>
  },

  analyzeResume: async (id: number): Promise<ApiResponse<ResumeScore>> => {
    return apiClient.post(`/api/candidates/${id}/analyze-resume`, null, { timeout: 90000 }) as Promise<ApiResponse<ResumeScore>>
  },

  batchUpload: async (jobId: number, files: File[]): Promise<ApiResponse<{ task_id: string; total: number }>> => {
    const form = new FormData()
    form.append('job_id', String(jobId))
    files.forEach((file) => form.append('files', file))
    return apiClient.postForm('/api/candidates/batch-upload', form) as Promise<ApiResponse<{ task_id: string; total: number }>>
  },

  getBatchProgress: async (taskId: string): Promise<ApiResponse<BatchImportTask>> => {
    return apiClient.get(`/api/candidates/batch-progress/${taskId}`) as Promise<ApiResponse<BatchImportTask>>
  },

  // Two-step analyze→confirm: preview a resume (parse + AI score, no persist).
  analyzeResumePreview: async (file: File, jobId?: number, source?: string): Promise<ApiResponse<AnalyzeResumeResult>> => {
    const form = new FormData()
    form.append('file', file)
    if (jobId) form.append('job_id', String(jobId))
    if (source) form.append('source', source)
    return apiClient.postForm('/api/candidates/analyze', form, { timeout: 90000 }) as Promise<ApiResponse<AnalyzeResumeResult>>
  },

  // "Confirm" half of the two-step flow. overrides are the human-edited fields
  // from the review step; analysis is the preview result echoed back so the
  // AI is not re-called at commit time.
  uploadCreate: async (
    file: File,
    source: string,
    jobId?: number,
    overrides?: Partial<CandidateOverrides>,
    analysis?: ResumeAnalysis
  ): Promise<ApiResponse<{ candidate: Candidate; score?: ResumeScore }>> => {
    const form = new FormData()
    form.append('file', file)
    form.append('source', source)
    if (jobId) form.append('job_id', String(jobId))
    if (overrides) {
      if (overrides.name) form.append('name', overrides.name)
      if (overrides.email) form.append('email', overrides.email)
      if (overrides.phone) form.append('phone', overrides.phone)
      if (overrides.current_company) form.append('current_company', overrides.current_company)
      if (overrides.current_title) form.append('current_title', overrides.current_title)
      if (overrides.experience) form.append('experience', overrides.experience)
      if (overrides.expected_salary) form.append('expected_salary', overrides.expected_salary)
      if (overrides.notes) form.append('notes', overrides.notes)
    }
    if (analysis) form.append('analysis_json', JSON.stringify(analysis))
    return apiClient.postForm('/api/candidates/upload-create', form, { timeout: 90000 }) as Promise<ApiResponse<{ candidate: Candidate; score?: ResumeScore }>>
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

  listInterviews: async (applicationId: number): Promise<ApiResponse<Interview[]>> => {
    return apiClient.get(`/api/applications/${applicationId}/interviews`) as Promise<ApiResponse<Interview[]>>
  },

  createInterview: async (applicationId: number, data: Omit<CreateInterviewRequest, 'application_id'>): Promise<ApiResponse<Interview>> => {
    return apiClient.post(`/api/applications/${applicationId}/interviews`, data) as Promise<ApiResponse<Interview>>
  },

  listOffers: async (applicationId: number): Promise<ApiResponse<Offer[]>> => {
    return apiClient.get(`/api/applications/${applicationId}/offers`) as Promise<ApiResponse<Offer[]>>
  },

  createOffer: async (applicationId: number, data: Omit<CreateOfferRequest, 'application_id'>): Promise<ApiResponse<Offer>> => {
    return apiClient.post(`/api/applications/${applicationId}/offers`, data) as Promise<ApiResponse<Offer>>
  },
}

export const interviewApi = {
  create: async (data: CreateInterviewRequest): Promise<ApiResponse<Interview>> => {
    return apiClient.post('/api/interviews', data) as Promise<ApiResponse<Interview>>
  },

  get: async (id: number): Promise<ApiResponse<Interview>> => {
    return apiClient.get(`/api/interviews/${id}`) as Promise<ApiResponse<Interview>>
  },

  update: async (id: number, data: UpdateInterviewRequest): Promise<ApiResponse<Interview>> => {
    return apiClient.put(`/api/interviews/${id}`, data) as Promise<ApiResponse<Interview>>
  },

  complete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/interviews/${id}/complete`) as Promise<ApiResponse<null>>
  },

  cancel: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/interviews/${id}/cancel`) as Promise<ApiResponse<null>>
  },

  updateFeedback: async (interviewId: number, interviewerId: number, data: { feedback: string; rating: number }): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/interviews/${interviewId}/interviewers/${interviewerId}/feedback`, data) as Promise<ApiResponse<null>>
  },

  generateFeedbackToken: async (interviewId: number, interviewerId: number): Promise<ApiResponse<{ token: string; link: string; expires_at: string }>> => {
    return apiClient.post(`/api/interviews/${interviewId}/interviewers/${interviewerId}/feedback-token`) as Promise<ApiResponse<{ token: string; link: string; expires_at: string }>>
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

  send: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/offers/${id}/send`) as Promise<ApiResponse<null>>
  },

  accept: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/offers/${id}/accept`) as Promise<ApiResponse<null>>
  },

  reject: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/offers/${id}/reject`) as Promise<ApiResponse<null>>
  },

  withdraw: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/offers/${id}/withdraw`) as Promise<ApiResponse<null>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/offers/${id}`) as Promise<ApiResponse<null>>
  },

  generateLink: async (id: number): Promise<ApiResponse<{ token: string; link: string; expires_at: string }>> => {
    return apiClient.post(`/api/offers/${id}/generate-link`) as Promise<ApiResponse<{ token: string; link: string; expires_at: string }>>
  },
}

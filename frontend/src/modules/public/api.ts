import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'
import type { PublicQuestionSet, ExamRecommendation } from '@/modules/exam/api'

// Types mirror the sanitized public-facing DTOs in
// backend/internal/modules/recruitment/offer_link.go,
// backend/internal/modules/recruitment/interview_feedback.go, and
// backend/internal/modules/exam/model.go's PublicExamView - none of these
// expose internal IDs beyond what the token itself already identifies.

export interface OfferLinkMeta {
  masked_phone: string
}

export interface OfferLinkVerifyResult {
  candidate_name: string
  position: string
  readonly: boolean
  status: string
}

export interface OfferLinkDetail {
  candidate_name: string
  position: string
  salary: number
  currency: string
  salary_frequency: string
  bonus?: number
  start_date?: string
  probation_months?: number
  work_location?: string
  benefits?: string
  status: string
  candidate_decided_at?: string
}

export interface OfferLinkAcceptRequest {
  phone4: string
  signature_data: string
}

export interface OfferLinkDeclineRequest {
  phone4: string
  reason?: string
  note?: string
}

export interface InterviewFeedbackView {
  candidate_name: string
  job_title?: string
  round: number
  scheduled_at?: string
  candidate_current_title?: string
  candidate_experience?: number
  already_submitted: boolean
  submitted_at?: string
}

export interface InterviewFeedbackSubmitRequest {
  technical_rating?: number
  communication_rating?: number
  learning_rating?: number
  overall_recommendation?: string
  technical_feedback: string
}

export interface PublicExamView {
  candidate_name: string
  job_title?: string
  difficulty: string
  questions?: PublicQuestionSet
  time_limit_seconds: number
  already_submitted: boolean
  submitted_at?: string
}

export interface SubmitExamRequest {
  answers: Record<string, unknown>
  time_used_seconds?: number
  auto_submitted?: boolean
  switch_count?: number
  paste_count?: number
  fullscreen_exits?: number
  integrity?: Record<string, unknown>
}

// These map to /api/public/offer-link/:token/... - note this differs from
// the browser-facing route /public/offer/:token used in router.tsx.
export const offerLinkApi = {
  getMeta: async (token: string): Promise<ApiResponse<OfferLinkMeta>> => {
    return apiClient.get(`/api/public/offer-link/${token}/meta`) as Promise<ApiResponse<OfferLinkMeta>>
  },

  verify: async (token: string, phone4: string): Promise<ApiResponse<OfferLinkVerifyResult>> => {
    return apiClient.post(`/api/public/offer-link/${token}/verify`, { phone4 }) as Promise<ApiResponse<OfferLinkVerifyResult>>
  },

  getDetail: async (token: string, phone4: string): Promise<ApiResponse<OfferLinkDetail>> => {
    return apiClient.get(`/api/public/offer-link/${token}/detail?phone4=${encodeURIComponent(phone4)}`) as Promise<ApiResponse<OfferLinkDetail>>
  },

  accept: async (token: string, data: OfferLinkAcceptRequest): Promise<ApiResponse<{ ok: boolean }>> => {
    return apiClient.post(`/api/public/offer-link/${token}/accept`, data) as Promise<ApiResponse<{ ok: boolean }>>
  },

  decline: async (token: string, data: OfferLinkDeclineRequest): Promise<ApiResponse<{ ok: boolean }>> => {
    return apiClient.post(`/api/public/offer-link/${token}/decline`, data) as Promise<ApiResponse<{ ok: boolean }>>
  },
}

// Maps to /api/public/interview-feedback/:token.
export const interviewFeedbackApi = {
  getView: async (token: string): Promise<ApiResponse<InterviewFeedbackView>> => {
    return apiClient.get(`/api/public/interview-feedback/${token}`) as Promise<ApiResponse<InterviewFeedbackView>>
  },

  submit: async (token: string, data: InterviewFeedbackSubmitRequest): Promise<ApiResponse<{ ok: boolean; message: string }>> => {
    return apiClient.post(`/api/public/interview-feedback/${token}`, data) as Promise<ApiResponse<{ ok: boolean; message: string }>>
  },
}

// Maps to /api/public/exam/:token.
export const examPublicApi = {
  get: async (token: string): Promise<ApiResponse<PublicExamView>> => {
    return apiClient.get(`/api/public/exam/${token}`) as Promise<ApiResponse<PublicExamView>>
  },

  submit: async (token: string, data: SubmitExamRequest): Promise<ApiResponse<{ ok: boolean; message: string }>> => {
    return apiClient.post(`/api/public/exam/${token}`, data) as Promise<ApiResponse<{ ok: boolean; message: string }>>
  },
}

// ExamRecommendation is re-exported so pages can import it from this module
// alongside the other public types without also importing from modules/exam.
export type { ExamRecommendation }

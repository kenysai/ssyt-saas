import { apiClient, apiBaseURL, refreshAccessToken } from '@/api/client'
import type { ApiResponse } from '@/api/types'

// Types (mirrors backend/internal/modules/exam/model.go)

export type ExamStatus = 'draft' | 'sent' | 'submitted' | 'graded' | 'expired' | 'void'
export type ExamDifficulty = 'junior' | 'intermediate' | 'senior'
export type QuestionType = 'single_choice' | 'multiple_choice' | 'short_answer' | 'code'
export type ExamRecommendation = '推荐进面' | '谨慎' | '不建议'

export interface WrittenExam {
  id: number
  candidate_id: number
  job_id?: number
  status: ExamStatus
  difficulty: ExamDifficulty
  questions?: string // raw JSON string of QuestionSet
  answers?: string // raw JSON string of Record<string, unknown>
  token_expiry?: string
  time_limit_seconds: number
  started_at?: string
  time_used_seconds?: number
  auto_submitted: boolean
  switch_count: number
  paste_count: number
  fullscreen_exits: number
  integrity?: string
  total_score?: number
  ai_recommendation?: ExamRecommendation
  grade_result?: string // raw JSON string of GradeResult
  sent_at?: string
  submitted_at?: string
  graded_at?: string
  created_by?: number
  created_at: string
  updated_at: string
}

export interface Question {
  id: number
  type: QuestionType
  dimension?: string
  question: string
  options?: string[]
  answer?: string | string[]
  scoring_points?: string
  language?: string
  score: number
}

export interface QuestionSet {
  duration_minutes: number
  total_score: number
  questions: Question[]
}

// PublicQuestion/PublicQuestionSet strip answer/scoring_points for the
// candidate-facing exam-taking page (see modules/public/api.ts).
export interface PublicQuestion {
  id: number
  type: QuestionType
  dimension?: string
  question: string
  options?: string[]
  language?: string
  score: number
}

export interface PublicQuestionSet {
  duration_minutes: number
  total_score: number
  questions: PublicQuestion[]
}

export interface DimensionScore {
  got: number
  full: number
}

export interface PerQuestionScore {
  id: number
  got: number
  full: number
  comment: string
}

export interface GradeResult {
  total_score: number
  dimension_scores: Record<string, DimensionScore>
  per_question: PerQuestionScore[]
  overall_comment: string
  strengths: string[]
  weaknesses: string[]
  recommendation: ExamRecommendation
  interview_followups: string[]
}

// Request types

export interface GenerateExamRequest {
  difficulty: ExamDifficulty
  single_choice?: number
  multiple_choice?: number
  short_answer?: number
  code?: number
  time_limit_minutes?: number
}

// SSE event shapes (mirrors handler.go's c.SSEvent("message", gin.H{"stage": ...}))

export interface ExamGenerateEvent {
  stage: 'open' | 'delta' | 'saved' | 'error'
  candidate_id?: number
  text?: string
  exam_id?: number
  question_count?: number
  total_score?: number
  msg?: string
}

export interface ExamGradeEvent {
  stage: 'open' | 'delta' | 'saved' | 'error'
  exam_id?: number
  text?: string
  total_score?: number
  recommendation?: ExamRecommendation
  msg?: string
}

// GenerateExam/GradeExam are POST endpoints that respond with an SSE stream.
// The browser's EventSource API only supports GET, so we use fetch +
// ReadableStream to POST a body and manually parse the `data: {...}` frames
// gin-contrib/sse writes (see AIInsightCard in RecruitmentFunnelReport.tsx
// for the GET+EventSource equivalent used elsewhere in this codebase).
async function streamSSE<TEvent>(path: string, body: unknown, onEvent: (event: TEvent) => void): Promise<void> {
  const post = (token: string | null) => fetch(`${apiBaseURL}${path}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })

  let res = await post(localStorage.getItem('access_token'))
  // Same single refresh-and-retry as apiClient's 401 interceptor.
  if (res.status === 401) {
    const refreshed = await refreshAccessToken()
    if (refreshed) res = await post(refreshed)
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
      onEvent(JSON.parse(payload) as TEvent)
    }
  }
}

export const examApi = {
  list: async (candidateId: number): Promise<ApiResponse<WrittenExam[]>> => {
    return apiClient.get(`/api/candidates/${candidateId}/exams`) as Promise<ApiResponse<WrittenExam[]>>
  },

  generate: (candidateId: number, data: GenerateExamRequest, onEvent: (event: ExamGenerateEvent) => void): Promise<void> => {
    return streamSSE<ExamGenerateEvent>(`/api/candidates/${candidateId}/exams/generate`, data, onEvent)
  },

  send: async (examId: number): Promise<ApiResponse<{ token: string; link: string; expires_at: string }>> => {
    return apiClient.post(`/api/exams/${examId}/send`) as Promise<ApiResponse<{ token: string; link: string; expires_at: string }>>
  },

  grade: (examId: number, onEvent: (event: ExamGradeEvent) => void): Promise<void> => {
    return streamSSE<ExamGradeEvent>(`/api/exams/${examId}/grade`, undefined, onEvent)
  },

  delete: async (examId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/exams/${examId}`) as Promise<ApiResponse<null>>
  },
}

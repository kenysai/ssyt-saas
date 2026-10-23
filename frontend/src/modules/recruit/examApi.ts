import { apiClient } from '@/api/client'
import { postSSE, type StreamEvent } from '@/api/sse'
import type { ApiResponse } from '@/api/types'

// The written exam: the types and the calls of HR's exam tab, of the public answer link and of the exam settings. They
// live in a file of their own (not in api.ts) so that the milestones built side by side do not all append to the same
// end of one file.

type Res<T> = Promise<ApiResponse<T>>

// ---------------------------------------------------------------- vocabularies (the Chinese words are what the server stores)

export const EXAM_DIFFICULTIES = ['初级', '中级', '高级'] as const
export type ExamDifficulty = (typeof EXAM_DIFFICULTIES)[number]

export const EXAM_QUESTION_TYPES = ['single_choice', 'multiple_choice', 'short_answer', 'code'] as const
export type ExamQuestionType = (typeof EXAM_QUESTION_TYPES)[number]

export const EXAM_DIMENSIONS = ['岗位核心技能', '简历真实性核验', '解决问题能力', '基础知识'] as const

export const EXAM_RECOMMENDATIONS = ['推荐进面', '谨慎', '不建议'] as const
export type ExamRecommendation = (typeof EXAM_RECOMMENDATIONS)[number]

export type ExamStatus = 'draft' | 'sent' | 'submitted' | 'graded'
// "In progress" and "expired" are derived from a sent exam (started / the link ran out before it was started).
export type ExamDisplayState = 'draft' | 'sent' | 'in_progress' | 'expired' | 'submitted' | 'graded'

// ---------------------------------------------------------------- the paper

export interface ExamQuestion {
  id: number
  type: ExamQuestionType
  dimension: string
  question: string
  options?: string[]
  // the reference answer of a choice question: a letter, or the letters of a multiple choice
  answer?: string | string[]
  scoring_points?: string[]
  language?: string
  score: number
}

export interface ExamPaper {
  version: number
  duration_minutes: number
  total_score: number
  questions: ExamQuestion[]
}

// What the candidate answered, by question id: a letter, the letters of a multiple choice, or text.
export type ExamAnswer = string | string[]
export type ExamAnswers = Record<string, ExamAnswer>

// ---------------------------------------------------------------- what HR sees

export interface ExamPaste {
  q: number
  len: number
}

// What the browser reported besides the three counters (the candidate's own word, not evidence).
export interface ExamIntegrity {
  pastes?: ExamPaste[]
  switch_seconds?: number
  client_used?: number
}

// What the server worked out by itself at submission.
export interface ExamSignals {
  late_seconds?: number
  time_used_seconds?: number
  client_used_gap?: number
  paste_ratio?: Record<string, number>
  large_paste_questions?: number[]
}

export interface ExamQuestionGrade {
  id: number
  got: number // in force: HR's override, else the grader's
  ai_got: number | null
  full: number
  comment: string
  review_comment?: string
  overridden?: boolean
  needs_review?: boolean
}

export interface ExamDimensionScore {
  got: number
  full: number
}

export interface ExamPointResult {
  point: string
  level: number
  confidence: number
  probabilities: number[]
}

// What the point-by-point grader said in the shadow: recorded for evaluation, never used. Only an administrator gets it.
export interface ExamShadow {
  grader: string
  model?: string
  at: string
  error?: string
  questions?: { id: number; got: number; full: number; llm_got: number | null; needs_review: boolean; injection: number; points?: ExamPointResult[] }[]
}

export interface ExamGradeResult {
  total_score: number
  dimension_scores: Record<string, ExamDimensionScore>
  per_question: ExamQuestionGrade[]
  overall_comment: string
  strengths: string[]
  weaknesses: string[]
  recommendation: string
  recommendation_by: 'system' | 'hr'
  system_recommendation: string
  interview_followups: string[]
  grader: string
  model?: string
  model_recommendation?: string
  model_total_score?: number
  shadow?: ExamShadow
}

// HR's overrides: the score and comment per question id, and the recommendation HR chose.
export interface ExamReview {
  by?: string
  at?: string
  questions?: Record<string, { got: number; comment?: string }>
  recommendation?: string
}

export interface ExamView {
  id: number
  candidate_id: number
  job_id: number | null
  job_title: string | null
  status: ExamStatus
  display_state: ExamDisplayState
  difficulty: string
  questions: ExamPaper
  answers: ExamAnswers
  time_limit_seconds: number
  started_at: string | null
  deadline_at: string | null
  submitted_at: string | null
  submit_kind: 'candidate' | 'client_timeout' | 'server_timeout' | null
  late_seconds: number
  time_used_seconds: number | null
  auto_submitted: boolean
  switch_count: number
  paste_count: number
  fullscreen_exits: number
  integrity: ExamIntegrity
  signals: ExamSignals
  objective_score: number | null
  objective_full: number | null
  total_score: number | null
  ai_recommendation: string | null
  grade_result: ExamGradeResult | Record<string, never> | null
  review: ExamReview
  grader: 'llm' | 'typesafe' | 'manual' | 'code' | null
  has_link: boolean
  token_expiry: string | null
  sent_at: string | null
  graded_at: string | null
  created_at: string
  created_by_name: string | null
}

export interface GenerateExamRequest {
  difficulty?: string
  single_choice?: number
  multiple_choice?: number
  short_answer?: number
  code?: number
  time_limit_minutes?: number
}

// The defaults of rims' form: 中级, 3 single choices, no multiple choice, 4 short answers, 1 code question, no limit
// set (0 = the AI's suggestion).
export const DEFAULT_EXAM_FORM: Required<GenerateExamRequest> = {
  difficulty: '中级', single_choice: 3, multiple_choice: 0, short_answer: 4, code: 1, time_limit_minutes: 0,
}

export interface ExamLink {
  link: string // the path of the public page, "/public/exam/<token>"; shown this once
  expiry: string
}

export interface ReviewExamRequest {
  // by question id; null takes the override of that question away
  questions: Record<string, { got: number; comment?: string } | null>
  // absent: unchanged; '' back to the system's suggestion; a value HR's own
  recommendation?: string
}

export interface InterviewQuestionItem {
  question: string
  source?: string
}

// A frame of the generation and the grading streams. Every frame has a stage; the other fields depend on it.
export interface ExamStreamEvent extends StreamEvent {
  msg?: string
  code?: string
  model?: string
  text?: string
  total_len?: number
  candidate_id?: number
  exam_id?: number
  question_count?: number
  total_score?: number
  recommendation?: string
  grader?: string
  score?: number
  full?: number
}

// ---------------------------------------------------------------- HR's calls

const examPath = (candidateId: number, examId?: number) => `/api/candidates/${candidateId}/exams${examId === undefined ? '' : `/${examId}`}`

export const examApi = {
  list: (candidateId: number): Res<ExamView[]> => apiClient.get(examPath(candidateId)) as Res<ExamView[]>,
  // The streams answer with server-sent events; the promise settles when the stream ends and rejects when the request
  // was refused before it (see src/api/sse.ts).
  generateStream: (candidateId: number, req: GenerateExamRequest, onEvent: (e: ExamStreamEvent) => void, signal?: AbortSignal): Promise<void> =>
    postSSE<ExamStreamEvent>(`${examPath(candidateId)}/generate`, req, onEvent, signal),
  gradeStream: (candidateId: number, examId: number, onEvent: (e: ExamStreamEvent) => void, signal?: AbortSignal): Promise<void> =>
    postSSE<ExamStreamEvent>(`${examPath(candidateId, examId)}/grade`, undefined, onEvent, signal),
  // Every call makes a new link and ends the one before: the token is shown this once.
  send: (candidateId: number, examId: number, force = false): Res<ExamLink> =>
    apiClient.post(`${examPath(candidateId, examId)}/send`, force ? { force: true } : {}) as Res<ExamLink>,
  review: (candidateId: number, examId: number, data: ReviewExamRequest): Res<ExamView> =>
    apiClient.put(`${examPath(candidateId, examId)}/review`, data) as Res<ExamView>,
  remove: (candidateId: number, examId: number): Res<null> => apiClient.delete(examPath(candidateId, examId)) as Res<null>,
  addInterviewQuestion: (candidateId: number, question: string, source?: string): Res<{ interview_question_bank: InterviewQuestionItem[] }> =>
    apiClient.post(`/api/candidates/${candidateId}/interview-questions`, { question, source }) as Res<{ interview_question_bank: InterviewQuestionItem[] }>,
  // The index counts from 0; the question names what is expected there, so a list that changed meanwhile is not touched.
  removeInterviewQuestion: (candidateId: number, index: number, question: string): Res<{ interview_question_bank: InterviewQuestionItem[] }> =>
    apiClient.delete(`/api/candidates/${candidateId}/interview-questions/${index}`, { data: { question } }) as Res<{ interview_question_bank: InterviewQuestionItem[] }>,
}

// ---------------------------------------------------------------- the public link (no login)

export interface ExamLinkMeta {
  state: 'ready' | 'in_progress' | 'submitted'
  candidate_name?: string
  job_title?: string | null
  difficulty?: string
  question_count?: number
  total_score?: number
  time_limit_seconds: number
  deadline_at?: string | null
  submitted_at?: string | null
  server_time: string
}

// A question as the candidate gets it: no reference answer, no scoring points.
export interface ExamPublicQuestion {
  id: number
  type: ExamQuestionType
  dimension: string
  question: string
  options?: string[]
  language?: string
  score: number
}

export interface ExamStarted {
  questions: ExamPublicQuestion[]
  answers: ExamAnswers
  save_seq: number
  deadline_at: string | null
  server_time: string
}

export interface ExamCounters {
  switch_count: number
  paste_count: number
  fullscreen_exits: number
  integrity: { pastes: ExamPaste[]; switch_seconds: number }
}

export interface ExamSaveRequest extends ExamCounters {
  answers: ExamAnswers
  seq: number
}

export interface ExamSaved {
  accepted: boolean
  saved_at: string | null
  deadline_at: string | null
}

export interface ExamSubmitRequest extends ExamCounters {
  answers?: ExamAnswers
  seq?: number
  auto_submitted: boolean
  time_used_seconds?: number
}

const linkPath = (token: string, step = '') => `/api/exam-link/${encodeURIComponent(token)}${step}`

export const examPublicApi = {
  view: (token: string): Res<ExamLinkMeta> => apiClient.get(linkPath(token)) as Res<ExamLinkMeta>,
  // Starts the clock (once; calling it again changes nothing) and hands out the questions.
  start: (token: string): Res<ExamStarted> => apiClient.post(linkPath(token, '/start'), {}) as Res<ExamStarted>,
  save: (token: string, data: ExamSaveRequest): Res<ExamSaved> => apiClient.put(linkPath(token, '/answers'), data) as Res<ExamSaved>,
  submit: (token: string, data: ExamSubmitRequest): Res<{ ok: boolean; message: string }> =>
    apiClient.post(linkPath(token, '/submit'), data) as Res<{ ok: boolean; message: string }>,
}

// ---------------------------------------------------------------- settings (the exam's keys of /api/recruit/settings)

export type ExamSettingKey =
  | 'ai_exam_model' | 'ai_exam_generate_temperature' | 'ai_exam_generate_max_tokens' | 'ai_exam_grade_temperature' | 'ai_exam_grade_max_tokens'
  | 'prompt_exam_generate' | 'prompt_exam_grade' | 'exam_token_ttl_days' | 'exam_grader_mode' | 'exam_rec_hire_pct' | 'exam_rec_caution_pct'

export interface ExamSettings {
  values: Partial<Record<ExamSettingKey, string>>
  defaults: Partial<Record<ExamSettingKey, string>>
  overridden: string[]
  env_model: string
  ai_configured: boolean
}

export const examSettingsApi = {
  get: (): Res<ExamSettings> => apiClient.get('/api/recruit/settings') as Res<ExamSettings>,
  set: (key: ExamSettingKey, value: string): Res<ExamSettings> => apiClient.put(`/api/recruit/settings/${key}`, { value }) as Res<ExamSettings>,
  reset: (key: ExamSettingKey): Res<ExamSettings> => apiClient.delete(`/api/recruit/settings/${key}`) as Res<ExamSettings>,
}

import { apiClient } from '@/api/client'
import { postSSE, type StreamEvent } from '@/api/sse'
import type { ApiResponse } from '@/api/types'
import type { Employee, CreateEmployeeRequest } from '@/modules/employee/api'

// ---------------------------------------------------------------- statuses and fixed vocabularies
// The backend stores and sends these Chinese words as they are; the *_KEYS maps give the i18n key suffix
// (under recruit.status.* / recruit.label.*) each one is shown with.

export type CandidateStatus = '待审' | '待约面' | '面试中' | '待录用' | '待入职' | '已入职' | '淘汰'

export const CANDIDATE_STATUSES: CandidateStatus[] = ['待审', '待约面', '面试中', '待录用', '待入职', '已入职', '淘汰']

export const CANDIDATE_STATUS_KEYS: Record<CandidateStatus, string> = {
  待审: 'review',
  待约面: 'shortlisted',
  面试中: 'interview',
  待录用: 'pendingOffer',
  待入职: 'pendingOnboard',
  已入职: 'onboarded',
  淘汰: 'rejected',
}

export type JobStatus = '招聘中' | '已结束'

export const JOB_STATUSES: JobStatus[] = ['招聘中', '已结束']

export const JOB_STATUS_KEYS: Record<JobStatus, string> = { 招聘中: 'jobOpen', 已结束: 'jobClosed' }

export const REJECTION_REASONS = ['技能不匹配', '必备条件不满足', '面试未通过', '薪资差距', '稳定性风险', '候选人放弃', '重复简历', '其他'] as const
export const REJECTION_REASON_OTHER = '其他'

export const REASON_KEYS: Record<string, string> = {
  技能不匹配: 'reasonSkillMismatch',
  必备条件不满足: 'reasonMandatoryUnmet',
  面试未通过: 'reasonInterviewFailed',
  薪资差距: 'reasonSalaryGap',
  稳定性风险: 'reasonStabilityRisk',
  候选人放弃: 'reasonCandidateWithdrew',
  重复简历: 'reasonDuplicate',
  其他: 'reasonOther',
  候选人婉拒Offer: 'reasonOfferDeclined',
  暂无合适岗位: 'reasonNoFitJob',
  暂无编制: 'reasonNoHeadcount',
  薪资未谈拢: 'reasonSalaryUnagreed',
  候选人观望: 'reasonCandidateWaiting',
}

export const RESERVE_REASONS = ['暂无合适岗位', '暂无编制', '薪资未谈拢', '候选人观望', '其他'] as const
export const RESERVE_DIRECTIONS = ['前端', '后端', '测试', '产品', '运营', '数据', '算法', '设计', '其他'] as const

export const DIRECTION_KEYS: Record<string, string> = {
  前端: 'directionFrontend',
  后端: 'directionBackend',
  测试: 'directionTest',
  产品: 'directionProduct',
  运营: 'directionOperations',
  数据: 'directionData',
  算法: 'directionAlgorithm',
  设计: 'directionDesign',
  其他: 'directionOther',
}

export const SOURCES = ['BOSS直聘', '内推', '其他'] as const

export const SOURCE_KEYS: Record<string, string> = { BOSS直聘: 'sourceBoss', 内推: 'sourceReferral', 其他: 'sourceOther' }

export const SAMPLE_STABILITY_TEMPLATE = [
  '在职/离职、换工作原因及离职时间',
  '面试通过后多久可到岗',
  '是否有其他公司 offer',
  '目前薪资与期望薪资',
  '现居城市，距我们公司通勤时长',
  '目前单身/已婚/有对象',
  '有无外包项目相关工作经验',
  '意向求职城市',
  '英语等级、项目常用的 AI 工具 (Cursor / GitHub Copilot / Claude 等)',
]

export type EventType =
  | '候选人入库' | '沟通备注' | '状态变更' | '基础信息修改' | '稳定性评估更新' | '目标职位变更' | '移入回收站' | '从回收站还原'
  | '加入储备人才库' | '从储备库激活到岗位' | '重新推荐到其他岗位' | '面试已安排' | '面试结果录入'
  | 'Offer已发出' | 'Offer已接受' | 'Offer已拒绝' | 'Offer已撤回' | 'Offer已作废' | '面试官反馈已提交' | '笔试链接已发送' | '笔试已交卷' | '笔试已判卷' | '员工档案变更'

export const NOTE_EVENT: EventType = '沟通备注'
export const STATUS_EVENT: EventType = '状态变更'

// ---------------------------------------------------------------- types

export type CandidateScope = 'pipeline' | 'pool'
export type CandidateSort = 'created_desc' | 'created_asc' | 'score_high' | 'score_low' | 'exam_high' | 'exam_low'

// The recommendation of a graded written exam; the server stores these words.
export const EXAM_RECOMMENDATIONS = ['推荐进面', '谨慎', '不建议'] as const
export type AnalysisStatus = 'none' | 'analyzing' | 'done' | 'failed'

export interface CandidateListItem {
  id: number
  name: string
  phone: string
  email: string | null
  current_status: CandidateStatus
  base_city: string
  // The candidate's Base地 as the 省-市 dictionary has it; a city typed by hand lives in `base_city`, and only one of
  // the two is ever set. `district_name` is what a screen shows (浙江 / 杭州, or 香港 for a province), `district_name_en`
  // when it is English (empty for a row with no code), so a column draws those over `base_city` (see `cityLabel`).
  district_code: string | null
  district_name?: string | null
  district_name_en?: string | null
  job_id: number | null
  job_title: string | null
  project_team_id: number | null
  project_team_name: string | null
  ai_match_score: number
  age: number | null
  expected_salary: string
  years_of_experience: number | null
  source: string
  analysis_status: AnalysisStatus
  interview_count: number
  created_at: string
  deleted_at: string | null
  rejection_reason: string | null
  rejection_note: string | null
  rejected_at: string | null
  rejected_by_user_id: string | null
  rejected_by_name: string | null
  created_by_user_id: string | null
  created_by_name: string | null
  candidate_scope: CandidateScope
  reserve_reason: string | null
  reserve_direction: string | null
  reserve_tags: string[] | null
  reserve_note: string | null
  reserved_at: string | null
  reserved_by_name: string | null
  has_active_duplicate: boolean
  // The analysis queue (M2): when the analysis started, the code of the last failure, and the stored resume file.
  analysis_started_at: string | null
  analysis_error: string | null
  resume_file_name: string | null
  has_resume_file: boolean
  // The best graded written exam; null while none is graded (a sent or submitted exam does not count).
  exam_score: number | null
  exam_recommendation: string | null
  // What the analysis wrote. JSON of a shape the server does not promise (and the list leaves ai_parsed_info out when
  // asked for the light list): read it with readScore / readMandatory, never index it.
  ai_parsed_info?: unknown
  ai_mandatory_check?: unknown
}

export interface StabilityQA {
  question: string
  answer: string
}

export interface CandidateDetail extends CandidateListItem {
  resume_text: string
  stability_assessment: string
  stability_qa: StabilityQA[] | null
  project_team_stability_template: string[]
  job_salary_min: number | null
  job_salary_max: number | null
  job_description: string | null
  updated_at: string
  // Raw JSON of the structured resume (see readWork / readProjects / readEducation / readSkills in utils.ts).
  work_experience?: unknown
  project_experience?: unknown
  education?: unknown
  skill_assessment?: unknown
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface CandidateListParams {
  status?: string
  status_in?: string
  job_title?: string
  project_team_id?: number
  keyword?: string
  creator_ids?: string
  scope?: 'pipeline' | 'pool' | 'all'
  exam_rec?: string // a recommendation word, or 'none' for no graded exam
  offer_status?: OfferStatus // has an offer in this status
  district_code?: string // a province takes in the cities under it (the server matches on the code's first two digits)
  base_city?: string // the text of 其他（手填）, matched exactly
  sort?: CandidateSort
  page?: number
  page_size?: number
  light?: boolean
}

export interface TrashParams {
  keyword?: string
  dup_only?: boolean
  sort?: string
  order?: 'asc' | 'desc'
  page?: number
  page_size?: number
}

export interface CreatorOption {
  id: string
  name: string
}

export interface CreateCandidateRequest {
  name: string
  phone: string
  resume_text: string
  email?: string
  base_city?: string
  // The 省-市 dictionary's code; `base_city` and it are two answers to one question and only one may be sent.
  district_code?: string | null
  job_id?: number | null
  expected_salary?: string
  years_of_experience?: number | null
  age?: number | null
  source?: string
}

export interface UpdateCandidateRequest {
  name?: string
  phone?: string
  email?: string | null
  base_city?: string
  district_code?: string | null
  job_id?: number | null
  expected_salary?: string
  years_of_experience?: number | null
  age?: number | null
  source?: string
  stability_assessment?: string
  stability_qa?: StabilityQA[]
}

export interface ChangeStatusRequest {
  status: CandidateStatus
  reason?: string
  note?: string
}

export interface ToPoolRequest {
  reason: string
  direction: string
  tags: string[]
  note: string
}

export interface TimelineItem {
  id: number
  candidate_id: number
  event_type: EventType
  content: string | null
  from_value: string | null
  to_value: string | null
  operator_user_id: string | null
  operator_name: string | null
  created_at: string
}

export interface BatchFailure {
  id: number
  name: string | null
  reason: string
}

export interface RestoreResult {
  ok: boolean
  requested_count: number
  restored: number
  failed: number
  failures: BatchFailure[]
}

export interface PurgeResult {
  ok: boolean
  requested_count: number
  deleted_count: number
  failed_count: number
  failures: BatchFailure[]
}

export interface Job {
  id: number
  title: string
  department: string
  project_team_id: number
  project_team_name: string
  base_location: string
  // The vacancy's Base城市 as the dictionary has it; the text column is the 其他（手填）channel, and only one of the
  // two is ever set. A screen shows `district_name || base_location` (in English `district_name_en`, empty for a
  // vacancy with no code) - see `cityLabel`.
  district_code: string | null
  district_name?: string | null
  district_name_en?: string | null
  job_description: string
  status: JobStatus
  headcount: number
  salary_min: number | null
  salary_max: number | null
  candidate_count: number
  onboarded_count: number
  created_at: string
  updated_at: string
}

export interface JobParams {
  status?: string
  project_team_id?: number
  base_location?: string
  district_code?: string
}

export interface JobInput {
  title: string
  department: string
  project_team_id: number
  base_location?: string
  district_code?: string | null
  job_description: string
  status: JobStatus
  headcount: number
  salary_min: number | null
  salary_max: number | null
}

export interface ProjectTeam {
  id: number
  name: string
  description: string
  stability_template: string[]
  project_id: number | null
  project_name: string | null
  job_count: number
  open_job_count: number
  candidate_count: number
  created_at: string
  updated_at: string
}

export interface ProjectTeamUpdate {
  name?: string
  description?: string
  stability_template?: string[]
  project_id?: number | null
}

export type ProjectTeamCreate = Required<Pick<ProjectTeamUpdate, 'name' | 'description'>> &
  Pick<ProjectTeamUpdate, 'stability_template' | 'project_id'>

// ---------------------------------------------------------------- resume intake and the AI steps (M2)

// What the analysis master wrote, as read by utils.readScore / readMandatory / readSkills.
export interface AIScore {
  total_score: number
  dimensions: { tech_match: number | null; background_match: number | null; stability_match: number | null }
  core_advantages: string[]
  risk_warnings: string[]
  interview_suggestions: string
}

export interface MandatoryItem {
  requirement: string
  met: boolean
  evidence: string
}

export interface Mandatory {
  passed: boolean
  items: MandatoryItem[]
  summary: string
}

export interface Skill {
  skill: string
  level: string
}

export interface WorkItem {
  company: string
  period: string
  title: string
  duties: string
}

export interface ProjectItem {
  name: string
  period: string
  description: string
  responsibilities: string
  tech_stack: string[]
}

export interface EducationEntry {
  school: string
  major: string
  degree: string
  period: string
  type: string
}

// A frame of one of the streams (upload-stream, upload-resume-stream, rescore-stream, parse-structure-stream). Every
// frame has a stage; which other fields it has depends on the stage (see the backend's intake_streams.go).
export interface TrashDuplicate {
  id: number
  name: string
  phone: string
  deleted_at: string | null
  current_status: CandidateStatus | string
}

export interface ArchiveRecord {
  id: number
  source_sheet: string | null
  name: string | null
  data: Record<string, unknown> | null
  created_at: string
  // how many columns of the record were left out of `data` (a hit shows the columns its batch makes public only)
  hidden_field_count?: number
}

export interface IntakeEvent extends StreamEvent {
  msg?: string
  code?: string
  model?: string
  text?: string
  total_len?: number
  length?: number
  filename?: string
  candidate_id?: number
  name?: string
  phone?: string
  total_score?: number
  work_count?: number
  project_count?: number
  analysis_status?: AnalysisStatus
  scope?: CandidateScope
  trash_duplicate?: TrashDuplicate | null
  records?: ArchiveRecord[]
  archive_records?: ArchiveRecord[] | null
  existing_candidate_id?: number | null
  existing_name?: string | null
  existing_scope?: CandidateScope | null
  existing_reserve_reason?: string | null
  existing_reserved_at?: string | null
}

export type BatchLogLevel = 'info' | 'success' | 'skip' | 'warn' | 'error'

export interface BatchLog {
  at: string
  level: BatchLogLevel
  key: string
  params?: Record<string, unknown>
}

export interface BatchResult {
  candidate_id: number
  name: string
  phone: string
  score: number
  advantages: string[]
  job_title: string | null
  archive_hit_count: number
}

export interface BatchProgress {
  task_id: string
  status: 'pending' | 'running' | 'done'
  total: number
  done: number
  success_count: number
  dup_count: number
  fail_count: number
  current_file: string
  logs: BatchLog[]
  top_candidates: BatchResult[]
  operator: string
}

export interface BatchStarted {
  task_id: string
  total: number
  job_id: number | null
  job_title: string | null
  to_pool: boolean
}

export type SettingKey =
  | 'ai_clean_model' | 'ai_clean_temperature' | 'ai_clean_max_tokens'
  | 'ai_analyze_model' | 'ai_analyze_master_temperature' | 'ai_analyze_master_max_tokens'
  | 'prompt_clean_master' | 'prompt_analyze_master' | 'ai_vision_model'
  | 'ai_report_model' | 'ai_report_temperature' | 'ai_report_max_tokens' | 'prompt_report_summary'

export interface RecruitSettings {
  values: Record<SettingKey, string>
  defaults: Record<SettingKey, string>
  overridden: SettingKey[]
  env_model: string
  ai_configured: boolean
}

// The models the AI gateway offers (chat ones, sorted); default_model is the environment's AI_MODEL, what an empty model setting uses.
export interface RecruitModelList {
  models: { id: string }[]
  default_model: string
  fetched_at: string
}

// ---------------------------------------------------------------- calls

type Res<T> = Promise<ApiResponse<T>>

// Query parameters that are empty are left out, so a cleared filter is not sent as `key=`.
function clean<T extends object>(params: T): Partial<T> {
  return Object.fromEntries(Object.entries(params).filter(([, v]) => v !== undefined && v !== '' && v !== null)) as Partial<T>
}

export const candidateApi = {
  list: (params: CandidateListParams): Res<Page<CandidateListItem>> =>
    apiClient.get('/api/candidates', { params: clean(params) }) as Res<Page<CandidateListItem>>,
  creatorOptions: (): Res<CreatorOption[]> => apiClient.get('/api/candidates/creator-options') as Res<CreatorOption[]>,
  get: (id: number): Res<CandidateDetail> => apiClient.get(`/api/candidates/${id}`) as Res<CandidateDetail>,
  create: (data: CreateCandidateRequest): Res<CandidateDetail> => apiClient.post('/api/candidates', data) as Res<CandidateDetail>,
  update: (id: number, data: UpdateCandidateRequest): Res<CandidateDetail> =>
    apiClient.put(`/api/candidates/${id}`, data) as Res<CandidateDetail>,
  remove: (id: number): Res<null> => apiClient.delete(`/api/candidates/${id}`) as Res<null>,
  changeStatus: (id: number, data: ChangeStatusRequest): Res<CandidateDetail> =>
    apiClient.post(`/api/candidates/${id}/status`, data) as Res<CandidateDetail>,
  toPool: (id: number, data: ToPoolRequest): Res<CandidateDetail> =>
    apiClient.post(`/api/candidates/${id}/to-pool`, data) as Res<CandidateDetail>,
  recommend: (id: number, data: { job_id: number; note?: string }): Res<CandidateDetail> =>
    apiClient.post(`/api/candidates/${id}/recommend`, data) as Res<CandidateDetail>,
  timeline: (id: number): Res<TimelineItem[]> => apiClient.get(`/api/candidates/${id}/timeline`) as Res<TimelineItem[]>,
  addNote: (id: number, content: string): Res<TimelineItem> =>
    apiClient.post(`/api/candidates/${id}/timeline`, { content }) as Res<TimelineItem>,
  removeNote: (id: number, eventId: number): Res<null> =>
    apiClient.delete(`/api/candidates/${id}/timeline/${eventId}`) as Res<null>,
  trash: (params: TrashParams): Res<Page<CandidateListItem>> =>
    apiClient.get('/api/candidates/trash', { params: clean(params) }) as Res<Page<CandidateListItem>>,
  restore: (id: number): Res<CandidateDetail> => apiClient.post(`/api/candidates/${id}/restore`) as Res<CandidateDetail>,
  restoreBatch: (ids: number[]): Res<RestoreResult> =>
    apiClient.post('/api/candidates/trash/restore', { ids }) as Res<RestoreResult>,
  purge: (id: number): Res<null> => apiClient.delete(`/api/candidates/${id}/purge`) as Res<null>,
  purgeBatch: (ids: number[]): Res<PurgeResult> =>
    apiClient.delete('/api/candidates/trash/purge', { data: { ids } }) as Res<PurgeResult>,
  emptyTrash: (): Res<PurgeResult> => apiClient.delete('/api/candidates/trash') as Res<PurgeResult>,

  // The streams answer with server-sent events (src/api/sse.ts); the promise settles when the stream ends, and
  // rejects when the request was refused before it (a 400 / 403 / 404 / 409 / 413 carrying the error envelope).
  uploadStream: (form: FormData, onEvent: (e: IntakeEvent) => void, signal?: AbortSignal): Promise<void> =>
    postSSE<IntakeEvent>('/api/candidates/upload-stream', form, onEvent, signal),
  reuploadStream: (id: number, file: File, onEvent: (e: IntakeEvent) => void, signal?: AbortSignal): Promise<void> => {
    const form = new FormData()
    form.append('file', file)
    return postSSE<IntakeEvent>(`/api/candidates/${id}/upload-resume-stream`, form, onEvent, signal)
  },
  rescoreStream: (id: number, onEvent: (e: IntakeEvent) => void, signal?: AbortSignal): Promise<void> =>
    postSSE<IntakeEvent>(`/api/candidates/${id}/rescore-stream`, undefined, onEvent, signal),
  parseStructureStream: (id: number, onEvent: (e: IntakeEvent) => void, signal?: AbortSignal): Promise<void> =>
    postSSE<IntakeEvent>(`/api/candidates/${id}/parse-structure-stream`, undefined, onEvent, signal),
  // Puts the candidate back in the analysis queue; one that is being analysed is left as it is.
  reanalyze: (id: number): Res<CandidateDetail> => apiClient.post(`/api/candidates/${id}/reanalyze`) as Res<CandidateDetail>,
  // The stored resume as a file. The download needs the bearer token, so it cannot be a plain link: the bytes are
  // fetched and handed to the browser as a download named like the uploaded file.
  downloadResume: async (id: number, fileName: string | null): Promise<void> => {
    let blob: Blob
    try {
      blob = (await apiClient.get(`/api/candidates/${id}/resume-file`, { responseType: 'blob', timeout: 120_000 })) as unknown as Blob
    } catch (err) {
      // An error answer is JSON, but a blob request hands it over as a Blob: read it so the caller can word its code.
      const res = (err as { response?: { data?: unknown } }).response
      if (res?.data instanceof Blob) {
        try {
          res.data = JSON.parse(await res.data.text())
        } catch {
          res.data = null
        }
      }
      throw err
    }
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = fileName || `resume-${id}`
    document.body.appendChild(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 10_000)
  },
}

// Batch import: the files are uploaded at once (a long request, hence no 10 second timeout) and processed in the
// background; the progress is polled. The content type is named because apiClient defaults to JSON, and axios then
// turns a FormData body into a JSON object (without the files); naming multipart/form-data keeps it a form, and the
// browser adds the boundary.
export const batchApi = {
  upload: (form: FormData): Res<BatchStarted> =>
    apiClient.post('/api/resume/batch-upload', form, { timeout: 600_000, headers: { 'Content-Type': 'multipart/form-data' } }) as Res<BatchStarted>,
  progress: (taskId: string): Res<BatchProgress> => apiClient.get(`/api/resume/batch-progress/${taskId}`) as Res<BatchProgress>,
}

export const recruitSettingsApi = {
  get: (): Res<RecruitSettings> => apiClient.get('/api/recruit/settings') as Res<RecruitSettings>,
  set: (key: SettingKey, value: string): Res<RecruitSettings> => apiClient.put(`/api/recruit/settings/${key}`, { value }) as Res<RecruitSettings>,
  reset: (key: SettingKey): Res<RecruitSettings> => apiClient.delete(`/api/recruit/settings/${key}`) as Res<RecruitSettings>,
  models: (): Res<RecruitModelList> => apiClient.get('/api/recruit/ai-models') as Res<RecruitModelList>,
}

export const jobApi = {
  list: (params?: JobParams): Res<Job[]> => apiClient.get('/api/jobs', { params: clean(params ?? {}) }) as Res<Job[]>,
  create: (data: JobInput): Res<Job> => apiClient.post('/api/jobs', data) as Res<Job>,
  update: (id: number, data: Partial<JobInput>): Res<Job> => apiClient.put(`/api/jobs/${id}`, data) as Res<Job>,
  remove: (id: number): Res<null> => apiClient.delete(`/api/jobs/${id}`) as Res<null>,
}

export const teamApi = {
  list: (): Res<ProjectTeam[]> => apiClient.get('/api/project-teams') as Res<ProjectTeam[]>,
  create: (data: ProjectTeamCreate): Res<ProjectTeam> => apiClient.post('/api/project-teams', data) as Res<ProjectTeam>,
  update: (id: number, data: ProjectTeamUpdate): Res<ProjectTeam> =>
    apiClient.put(`/api/project-teams/${id}`, data) as Res<ProjectTeam>,
  remove: (id: number): Res<null> => apiClient.delete(`/api/project-teams/${id}`) as Res<null>,
}

// ---------------------------------------------------------------- interviews (M3)

export type InterviewResult = '待面试' | '通过' | '未通过' | '爽约' | '待定'

export const INTERVIEW_RESULTS: InterviewResult[] = ['待面试', '通过', '未通过', '爽约', '待定']

// The key suffix (under recruit.status.*) each result is shown with.
export const INTERVIEW_RESULT_KEYS: Record<InterviewResult, string> = {
  待面试: 'resultPending',
  通过: 'resultPass',
  未通过: 'resultFail',
  爽约: 'resultNoShow',
  待定: 'resultHold',
}

// Where a passed interview sends the candidate.
export type AdvanceTo = 'next_round' | 'pending_offer' | 'keep'

export const ADVANCE_OPTIONS: AdvanceTo[] = ['next_round', 'pending_offer', 'keep']

export interface Interview {
  id: number
  candidate_id: number
  round_number: number
  appointment_time: string
  interviewer_name: string
  result: InterviewResult
  technical_feedback: string
  meeting_link: string | null
  meeting_platform: string | null
  // the vacancy the candidate was on when the interview was scheduled
  job_id: number | null
  job_title: string | null
  project_team_name: string | null
  recorded_by_user_id: string
  recorded_by_name: string | null
  created_at: string
  updated_at: string
  has_feedback_token: boolean
  feedback_token_expiry: string | null
  feedback_submitted_at: string | null
}

export interface CalendarItem {
  id: number
  candidate_id: number
  candidate_name: string
  candidate_phone: string
  candidate_current_status: CandidateStatus
  candidate_ai_score: number
  job_title: string | null
  project_team_name: string | null
  round_number: number
  appointment_time: string
  interviewer_name: string
  result: InterviewResult
  technical_feedback: string
  meeting_link: string | null
  meeting_platform: string | null
}

export interface CreateInterviewRequest {
  round_number?: number
  appointment_time: string // RFC 3339 with a zone
  interviewer_name: string
  result?: InterviewResult
  technical_feedback?: string
  meeting_link?: string | null
  meeting_platform?: string | null
  advance_to?: AdvanceTo // only for a result other than 待面试; the server's default is next_round
}

// A partial update: what is not sent stays. `advance_to` has no default here: without it nobody is moved.
export type UpdateInterviewRequest = Partial<CreateInterviewRequest>

export interface FeedbackToken {
  token: string
  link: string // relative to the site: /public/interview-feedback/{token}
  expiry: string
}

export interface ParseLinkResult {
  meeting_link: string
  meeting_platform: string
  appointment_time: string | null // RFC 3339 in Beijing time
  raw_time_hint: string
  scrape_error: string
}

// What the public feedback page gets of a candidate: no phone, e-mail, salary, age or resume. The sections are
// whatever the resume parsing stored, so the page reads them defensively.
export interface FeedbackAIEvaluation {
  total_score?: unknown
  dimensions?: unknown
  core_advantages?: unknown
  interview_suggestions?: unknown
}

export interface FeedbackView {
  candidate_name: string
  job_title: string | null
  project_team_name: string | null
  round_number: number
  appointment_time: string
  base_city: string
  district_name?: string | null
  years_of_experience: number | null
  education: unknown
  work_experience: unknown
  project_experience: unknown
  ai_evaluation: FeedbackAIEvaluation | null
  interview_questions: { question: string; source: string }[] | null
  already_submitted: boolean
  submitted_at: string | null
  expired: boolean
}

// A link that was answered already shows only that, and when.
export interface FeedbackSubmittedView {
  already_submitted: true
  submitted_at: string
}

export type FeedbackRecommendation = '通过' | '未通过' | '待定'

export interface SubmitFeedbackRequest {
  technical_rating?: number | null
  communication_rating?: number | null
  learning_rating?: number | null
  overall_recommendation?: FeedbackRecommendation | ''
  technical_feedback: string
}

export const interviewApi = {
  list: (candidateId: number): Res<Interview[]> => apiClient.get(`/api/candidates/${candidateId}/interviews`) as Res<Interview[]>,
  create: (candidateId: number, data: CreateInterviewRequest): Res<Interview> =>
    apiClient.post(`/api/candidates/${candidateId}/interviews`, data) as Res<Interview>,
  update: (candidateId: number, id: number, data: UpdateInterviewRequest): Res<Interview> =>
    apiClient.put(`/api/candidates/${candidateId}/interviews/${id}`, data) as Res<Interview>,
  remove: (candidateId: number, id: number): Res<null> => apiClient.delete(`/api/candidates/${candidateId}/interviews/${id}`) as Res<null>,
  // The link of the interview: the one it has while that is still valid, a new one (the old stops working) when `rotate`.
  feedbackToken: (candidateId: number, id: number, rotate = false): Res<FeedbackToken> =>
    apiClient.post(`/api/candidates/${candidateId}/interviews/${id}/feedback-token`, rotate ? { rotate: true } : {}) as Res<FeedbackToken>,
  // start and end are RFC 3339 with a zone, both inclusive, at most 45 days apart.
  range: (start: string, end: string, creatorIds?: string): Res<CalendarItem[]> =>
    apiClient.get('/api/interviews/range', { params: clean({ start, end, creator_ids: creatorIds }) }) as Res<CalendarItem[]>,
  parseLink: (text: string): Res<ParseLinkResult> => apiClient.post('/api/interviews/parse-link', { text }) as Res<ParseLinkResult>,
}

// The interviewer's page: no login, the token in the path is the authorisation.
export const feedbackPublicApi = {
  get: (token: string): Res<FeedbackView | FeedbackSubmittedView> =>
    apiClient.get(`/api/interview-feedback/${encodeURIComponent(token)}`) as Res<FeedbackView | FeedbackSubmittedView>,
  submit: (token: string, data: SubmitFeedbackRequest): Res<{ ok: boolean; message: string }> =>
    apiClient.post(`/api/interview-feedback/${encodeURIComponent(token)}`, data) as Res<{ ok: boolean; message: string }>,
}

// ---------------------------------------------------------------- offers & onboarding

// The status of an offer: the words the server stores, with the key under recruit.status.* each is shown with.
export type OfferStatus = '草稿' | '已发出' | '已接受' | '已拒绝' | '已过期' | '已撤回' | '已作废'

export const OFFER_STATUSES: OfferStatus[] = ['草稿', '已发出', '已接受', '已拒绝', '已过期', '已撤回', '已作废']

export const OFFER_STATUS_KEYS: Record<OfferStatus, string> = {
  草稿: 'offerDraft',
  已发出: 'offerSent',
  已接受: 'offerAccepted',
  已拒绝: 'offerRejected',
  已过期: 'offerExpired',
  已撤回: 'offerWithdrawn',
  已作废: 'offerVoided',
}

// The reasons HR can record for a refused offer, and the ones the candidate picks from when declining through the
// link; stored as these words and shown with the key under recruit.label.* of OFFER_REASON_KEYS.
export const OFFER_REJECT_REASONS = ['薪资差距', '竞争对手', '个人原因', '地点', '岗位不匹配', '其他'] as const
export const OFFER_DECLINE_REASONS = ['薪资差距', '竞争对手', '个人原因', '地点因素', '岗位不匹配', '其他原因'] as const

export const OFFER_REASON_KEYS: Record<string, string> = {
  薪资差距: 'offerReasonSalary',
  竞争对手: 'offerReasonCompetitor',
  个人原因: 'offerReasonPersonal',
  地点: 'offerReasonLocation',
  地点因素: 'offerReasonLocationFactor',
  岗位不匹配: 'offerReasonMismatch',
  其他: 'offerReasonOther',
  其他原因: 'offerReasonOtherCause',
}

// What the issuing company looked like when the offer was sent: the letter is printed from it.
export interface OfferCompanySnapshot {
  company_id: number
  legal_name: string
  display_name: string
  hr_phone: string
  payroll_bank: string
  internship_clause: string
  valid_days: number | null
  documents: string
}

export interface Offer {
  id: number
  candidate_id: number
  status: OfferStatus
  company_id: number
  company_name: string
  company_snapshot: OfferCompanySnapshot | null // null while a draft
  workplace_id: number | null
  workplace_name: string | null
  position: string
  base: string
  contract_years: number
  onboard_time: string
  work_hours: string
  salary_text: string
  salary_value: number | null // yuan per month
  salary_structure: string
  probation_months: number
  probation_salary_rate: number
  social_insurance_note: string
  benefits: string
  onboard_date: string | null // YYYY-MM-DD
  work_location: string
  notes: string | null // internal
  rejection_reason: string | null
  rejection_note: string | null
  candidate_note: string | null
  candidate_decided_at: string | null // set when the candidate decided through the link
  has_signature: boolean
  signature_data: string | null
  link_expires_at: string | null
  link_locked: boolean // too many wrong phone digits: HR must make a new link
  created_by_user_id: string
  created_by_name: string | null
  created_at: string
  updated_at: string
}

// Create: company_id is required, a field left out takes its default. Update: a field left out stays as it is; null
// clears a text, date or amount, and puts a number that has a default back to it.
export interface OfferInput {
  company_id?: number
  workplace_id?: number | null
  position?: string | null
  base?: string | null
  contract_years?: number | null
  onboard_time?: string | null
  work_hours?: string | null
  salary_text?: string | null
  salary_value?: number | null
  salary_structure?: string | null
  probation_months?: number | null
  probation_salary_rate?: number | null
  social_insurance_note?: string | null
  benefits?: string | null
  onboard_date?: string | null
  work_location?: string | null
  notes?: string | null
}

export interface RejectOfferRequest {
  reason: string
  note: string
  move_to_rejected: boolean
}

export interface OfferLink {
  link: string // the path of the public page, "/public/offer/<token>"
  expires_at: string
}

// What the public link tells before the phone digits are asked for.
export interface OfferLinkMeta {
  masked_phone: string // 138****5678; '' when the candidate has no usable number
  company_name: string
  company_hr_phone: string
}

export interface OfferLinkVerified {
  ok: boolean
  candidate_name: string
  position: string
  readonly: boolean // already accepted or declined: shown for reading only
  status: OfferStatus
}

// The content of the letter, as HR's preview and the public page both draw it. The company_* lines are the
// company's own sentences: an empty one is left out of the letter.
export interface OfferLetterData {
  company_name: string
  company_hr_phone: string
  company_payroll_bank: string
  company_internship_clause: string
  company_valid_days: number | null
  company_documents: string
  candidate_name: string
  position: string
  contract_years: number
  probation_months: number
  probation_salary_rate: number
  salary_value: number | null
  salary_text: string
  salary_structure: string
  social_insurance_note: string
  benefits: string
  onboard_date: string | null
  onboard_time: string
  work_location: string
  work_hours: string
  offer_date: string // "2026年10月21日"
  status: OfferStatus
  candidate_decided_at: string | null
  signature_data: string | null // of an accepted offer only
}

export type OnboardingRisk = 'overdue' | 'within7' | 'no-date' | 'later'
export type OnboardingSort = 'date_asc' | 'date_desc' | 'offer_signed_asc' | 'offer_signed_desc' | 'updated_asc' | 'updated_desc'

export interface OnboardingItem {
  candidate_id: number
  name: string
  job_title: string | null
  project_team_name: string | null
  offer_status: OfferStatus | null // of the latest accepted offer
  onboard_date: string | null
  days_until_onboard: number | null
  risk: OnboardingRisk
  offer_signed_date: string | null // the day the candidate signed through the link; null when HR marked the offer accepted
  owner_name: string | null
  updated_at: string
}

export interface OnboardingOverview {
  items: OnboardingItem[]
  total: number // after the filters
  page: number
  page_size: number
  total_count: number // the four figures below ignore the filters
  overdue_count: number
  within7_count: number
  pending_date_count: number
  job_options: { id: number; name: string }[]
  project_team_options: { id: number; name: string }[]
}

export interface OnboardingParams {
  keyword?: string
  date_from?: string
  date_to?: string
  risk?: OnboardingRisk | 'all'
  sort?: OnboardingSort
  page?: number
  page_size?: number
}

const offerPath = (candidateId: number, offerId?: number) => `/api/candidates/${candidateId}/offers${offerId == null ? '' : `/${offerId}`}`

export const offerApi = {
  list: (candidateId: number): Res<Offer[]> => apiClient.get(offerPath(candidateId)) as Res<Offer[]>,
  create: (candidateId: number, data: OfferInput): Res<Offer> => apiClient.post(offerPath(candidateId), data) as Res<Offer>,
  update: (candidateId: number, offerId: number, data: OfferInput): Res<Offer> =>
    apiClient.put(offerPath(candidateId, offerId), data) as Res<Offer>,
  remove: (candidateId: number, offerId: number): Res<null> => apiClient.delete(offerPath(candidateId, offerId)) as Res<null>,
  send: (candidateId: number, offerId: number): Res<Offer> => apiClient.post(`${offerPath(candidateId, offerId)}/send`) as Res<Offer>,
  accept: (candidateId: number, offerId: number): Res<Offer> => apiClient.post(`${offerPath(candidateId, offerId)}/accept`) as Res<Offer>,
  reject: (candidateId: number, offerId: number, data: RejectOfferRequest): Res<Offer> =>
    apiClient.post(`${offerPath(candidateId, offerId)}/reject`, data) as Res<Offer>,
  withdraw: (candidateId: number, offerId: number): Res<Offer> => apiClient.post(`${offerPath(candidateId, offerId)}/withdraw`) as Res<Offer>,
  // Every call makes a new link and ends the one before: the token is shown this once.
  generateLink: (candidateId: number, offerId: number): Res<OfferLink> =>
    apiClient.post(`${offerPath(candidateId, offerId)}/generate-link`) as Res<OfferLink>,
}

// The public link: no login; the phone digits go in every body, never in a URL.
const linkPath = (token: string, step: string) => `/api/offer-link/${encodeURIComponent(token)}/${step}`

export const offerLinkApi = {
  meta: (token: string): Res<OfferLinkMeta> => apiClient.get(linkPath(token, 'meta')) as Res<OfferLinkMeta>,
  verify: (token: string, phone4: string): Res<OfferLinkVerified> =>
    apiClient.post(linkPath(token, 'verify'), { phone4 }) as Res<OfferLinkVerified>,
  detail: (token: string, phone4: string): Res<OfferLetterData> =>
    apiClient.post(linkPath(token, 'detail'), { phone4 }) as Res<OfferLetterData>,
  accept: (token: string, phone4: string, signatureData: string): Res<{ ok: boolean }> =>
    apiClient.post(linkPath(token, 'accept'), { phone4, signature_data: signatureData }) as Res<{ ok: boolean }>,
  decline: (token: string, phone4: string, reason: string, note: string): Res<{ ok: boolean }> =>
    apiClient.post(linkPath(token, 'decline'), { phone4, reason, note }) as Res<{ ok: boolean }>,
}

export const onboardingApi = {
  list: (params: OnboardingParams): Res<OnboardingOverview> =>
    apiClient.get('/api/onboarding-overview', { params: clean(params) }) as Res<OnboardingOverview>,
}

// ---------------------------------------------------------------- M5 talent pool and historical resume library

export type PoolSort = 'reserved_desc' | 'reserved_asc'

// The list of the talent pool is the candidate list with scope=pool: its filters, and the two sorts of the pool page.
export interface PoolListParams {
  keyword?: string // name, phone number and the resume text
  creator_ids?: string
  direction?: string
  tag?: string // one whole tag
  reserve_reason?: string
  degree?: string
  years_min?: number
  years_max?: number
  sort?: PoolSort
  page?: number
  page_size?: number
  light?: boolean
}

// A row of the pool: the list row, whose `education` (the highest degree of the resume, when it was parsed) is what the
// rule matching of "find from the pool" reads.
export type PoolCandidate = CandidateListItem & { education?: unknown }

export interface PoolStats {
  total: number
  monthly_new: number // put in the pool this (Beijing time) month
  monthly_activated: number // taken out of it to a vacancy this month
}

// The reserve fields to change: a field left out stays as it is, null clears it.
export interface PoolEditRequest {
  reason?: string | null
  direction?: string | null
  tags?: string[] | null
  note?: string | null
}

export const poolApi = {
  list: (params: PoolListParams): Res<Page<PoolCandidate>> =>
    apiClient.get('/api/candidates', { params: clean({ ...params, scope: 'pool' }) }) as Res<Page<PoolCandidate>>,
  stats: (): Res<PoolStats> => apiClient.get('/api/candidates/pool-stats') as Res<PoolStats>,
  edit: (id: number, data: PoolEditRequest): Res<CandidateDetail> => apiClient.put(`/api/candidates/${id}/pool`, data) as Res<CandidateDetail>,
}

// A batch of the library: one imported file.
export interface ArchiveBatch {
  batch_id: string
  filename: string
  source_kind: 'xlsx' | 'csv'
  row_count: number
  skipped_no_phone: number
  headers: string[]
  public_fields: string[] // the columns a recruiter sees on a duplicate hit; the others need recruit:archive-view
  imported_by_user_id: string | null
  imported_by_name: string | null
  imported_at: string
  expires_at: string | null // null: kept for good
  expired: boolean
}

export interface ArchiveSheetResult {
  sheet: string
  imported: number
  skipped_no_phone: number
  note?: 'no_header' // the sheet had no header row among its first rows
}

export interface ArchiveImportResult {
  batch_id: string
  filename: string
  imported: number
  skipped_no_phone: number
  truncated_cells: number
  headers: string[]
  sheets: ArchiveSheetResult[]
  expires_at: string | null
  purged_batches: number // expired batches this import cleared first
}

export interface ArchiveStats {
  total: number // the records that can be read now (the batches that have not expired)
  by_sheet: { source_sheet: string; count: number }[]
  batches: ArchiveBatch[] // the expired ones too, so that they can be cleared
}

// A row of the browse list: the whole record, the data with every column.
export interface ArchiveItem {
  id: number
  name: string | null
  phone_raw: string | null
  source_sheet: string | null
  data: Record<string, unknown> | null
  batch_id: string
  created_at: string
}

export interface ArchiveListParams {
  q?: string // a mobile number, or (part of) a name
  batch_id?: string
  source_sheet?: string
  page?: number
  page_size?: number
}

// What to change of a batch: a field left out stays; retention_days null keeps the batch for good, a number of days
// counts from now.
export interface ArchiveBatchEdit {
  public_fields?: string[] | null
  retention_days?: number | null
}

export const ARCHIVE_MAX_BYTES = 20 << 20

export const archiveApi = {
  // retentionDays: 0 keeps the batch for good, 1..3650 that many days, left out the server's default (three years).
  // The content type is named for the reason given at batchApi.upload.
  import: (file: File, retentionDays?: number): Res<ArchiveImportResult> => {
    const form = new FormData()
    form.append('file', file)
    if (retentionDays !== undefined) form.append('retention_days', String(retentionDays))
    return apiClient.post('/api/resume-archive/import', form, { timeout: 600_000, headers: { 'Content-Type': 'multipart/form-data' } }) as Res<ArchiveImportResult>
  },
  list: (params: ArchiveListParams): Res<Page<ArchiveItem>> =>
    apiClient.get('/api/resume-archive', { params: clean(params) }) as Res<Page<ArchiveItem>>,
  stats: (): Res<ArchiveStats> => apiClient.get('/api/resume-archive/stats') as Res<ArchiveStats>,
  updateBatch: (id: string, data: ArchiveBatchEdit): Res<ArchiveBatch> =>
    apiClient.put(`/api/resume-archive/batches/${encodeURIComponent(id)}`, data) as Res<ArchiveBatch>,
  deleteBatch: (id: string): Res<{ deleted: number; batch_id: string }> =>
    apiClient.delete(`/api/resume-archive/batches/${encodeURIComponent(id)}`) as Res<{ deleted: number; batch_id: string }>,
  purgeExpired: (): Res<{ deleted_batches: number; deleted_rows: number }> =>
    apiClient.post('/api/resume-archive/purge-expired') as Res<{ deleted_batches: number; deleted_rows: number }>,
}

// ---------------------------------------------------------------- candidate to employee

export interface LinkedEmployee {
  id: number
  employee_no: string
  name: string
  status: string
}

export interface EmployeeLinkInfo {
  linked: boolean
  employee: LinkedEmployee | null // null when the employee is outside the requester's employee data scope
  stale: boolean // the linked employee was deleted since: a record may be created again
  eligible: boolean
  reason: string | null // the RECRUIT_EMPLOYEE_* code when not eligible
}

export type DuplicateReason = 'phone' | 'email' | 'name_company' | 'name_pinyin_company'

export interface DuplicateMatch {
  visible: boolean // false: the employee is outside the requester's data scope, so nothing names them
  employee_id?: number
  employee_no?: string
  name?: string
  status?: string
  reasons: DuplicateReason[]
  block: boolean // true: link to that employee instead of creating another
}

export interface EmployeeDraft {
  draft: Pick<CreateEmployeeRequest, 'name' | 'phone' | 'email' | 'position' | 'company_id' | 'workplace_id' | 'base_city' | 'hire_date' | 'project_id'>
  salary: { value: number; frequency: string; effective_date: string | null } | null // only for employee:view-salary
  dropped: { field: string; reason: string }[]
  matches: DuplicateMatch[]
  offer_id: number
  candidate_status: CandidateStatus
  default_mark_onboarded: boolean
}

export interface CreateEmployeeFromCandidate extends CreateEmployeeRequest {
  confirm_duplicates?: boolean
  mark_onboarded?: boolean
  write_salary?: boolean
}

export interface CreateEmployeeResult {
  employee: Employee
  candidate_status: CandidateStatus
  linked: boolean
}

export interface LinkEmployeeResult {
  employee: LinkedEmployee
  candidate_status: CandidateStatus
  linked: boolean
}

const employeeLinkPath = (candidateId: number, step: string) => `/api/candidates/${candidateId}/${step}`

export const candidateEmployeeApi = {
  link: (candidateId: number): Res<EmployeeLinkInfo> => apiClient.get(employeeLinkPath(candidateId, 'employee-link')) as Res<EmployeeLinkInfo>,
  draft: (candidateId: number): Res<EmployeeDraft> => apiClient.get(employeeLinkPath(candidateId, 'employee-draft')) as Res<EmployeeDraft>,
  create: (candidateId: number, data: CreateEmployeeFromCandidate): Res<CreateEmployeeResult> =>
    apiClient.post(employeeLinkPath(candidateId, 'create-employee'), data) as Res<CreateEmployeeResult>,
  join: (candidateId: number, data: { employee_id: number; mark_onboarded?: boolean }): Res<LinkEmployeeResult> =>
    apiClient.post(employeeLinkPath(candidateId, 'link-employee'), data) as Res<LinkEmployeeResult>,
  unlink: (candidateId: number): Res<{ linked: boolean }> => apiClient.delete(employeeLinkPath(candidateId, 'employee-link')) as Res<{ linked: boolean }>,
}

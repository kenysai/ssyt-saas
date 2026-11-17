import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'
import { postSSE, type StreamEvent } from '@/api/sse'

// The recruitment reports (/api/reports/recruitment/*): the dashboard, the efficiency table, the daily, weekly and
// monthly reports, the analysis tab and the AI insight. Every figure is already limited to the candidates the user
// may see. A rate whose denominator is 0 is null (shown as a dash). Times are RFC 3339, days YYYY-MM-DD (Beijing).

type Res<T> = Promise<ApiResponse<T>>

// ---------------------------------------------------------------- the funnel

// The four levels of the funnel (stable codes; recruitReport.stage.* words them).
export type FunnelStageCode = 'intake' | 'interview' | 'offer' | 'onboarded'
export const FUNNEL_STAGES: FunnelStageCode[] = ['intake', 'interview', 'offer', 'onboarded']

export interface FunnelStage {
  stage: FunnelStageCode
  count: number
  rate_pct: number
  lost: number // the previous level's people who did not get here
  lost_pct: number
}

export interface StatusCount {
  status: string // a candidate status, in Chinese as stored
  count: number
}

// ---------------------------------------------------------------- the overview

export interface OverviewKpi {
  open_jobs: number
  recent_resumes_30d: number
  pending_interview_slots: number
  interviewing_candidates: number
  total_onboarded: number
  offers_awaiting_decision: number
  onboarding: { overdue: number; within7: number; no_date: number; total: number }
}

export interface TeamPerf {
  project_team_id: number
  project_team: string
  total: number
  onboarded: number
  rate_pct: number
  avg_cycle_days: number
}

export interface Overview {
  kpi: OverviewKpi
  funnel: FunnelStage[]
  status_distribution: StatusCount[]
  team_performance: TeamPerf[]
}

// ---------------------------------------------------------------- the efficiency table

export interface HRPerfRow {
  user_id: string
  user_name: string
  new_resumes: number
  new_resumes_pipeline: number
  new_resumes_pool: number
  interviews_scheduled: number
  interviews_passed: number
  interviews_failed: number
  interview_pass_rate_pct: number | null
  offers_sent: number
  onboarded: number
  resume_to_onboard_rate_pct: number | null
  active_candidates: number
  pending_review: number
  stale_candidates: number
}

export interface HRPerformance {
  days: number
  stale_days: number
  rows: HRPerfRow[]
  team_new_resumes: number
  team_onboarded: number
  team_resume_to_onboard_rate_pct: number | null
  team_stale_candidates: number
  active_user_count: number
}

// ---------------------------------------------------------------- daily, weekly, monthly

export interface DayCandidate {
  candidate_id: number
  name: string
  phone: string
  job_title: string | null
  ai_score?: number | null // new resumes
  source?: string | null // new resumes
  interviewer?: string | null // interviews
  round?: number | null
  appointment_time?: string | null
}

export interface DailyReport {
  date: string
  new_resumes: number
  new_pipeline: number
  new_pool: number
  interviews_held: number // passed + failed + no-show
  pending_count: number
  passed_count: number
  failed_count: number
  no_show_count: number
  new_resume_candidates: DayCandidate[]
  new_resume_candidates_truncated: boolean
  pending_candidates: DayCandidate[]
  pending_candidates_truncated: boolean
  no_show_candidates: DayCandidate[]
  no_show_candidates_truncated: boolean
}

// A finding of the code (not of a model): the code and the numbers behind it. For a rate, cur and base are
// percentages and cur_n / base_n the people counted; for INTAKE_DROP cur is this period's intake, base the mean of
// the periods before it.
export type SignalCode = 'INTERVIEW_PASS_LOW' | 'NO_SHOW_HIGH' | 'OFFER_ACCEPT_LOW' | 'INTAKE_DROP'
export const SIGNAL_CODES: SignalCode[] = ['INTERVIEW_PASS_LOW', 'NO_SHOW_HIGH', 'OFFER_ACCEPT_LOW', 'INTAKE_DROP']

export interface Signal {
  code: SignalCode
  cur: number
  base: number
  cur_n: number
  base_n: number
}

export interface TrendDay {
  date: string
  count: number
  pipeline: number
  pool: number
}

export interface WeeklyReport {
  week_start: string
  week_end: string
  total_new_resumes: number
  total_new_pipeline: number
  total_new_pool: number
  funnel: FunnelStage[]
  team_performance: TeamPerf[]
  daily_resumes_trend: TrendDay[]
  interview_breakdown: { round_1: number; round_2: number; round_3: number; round_4_plus: number }
  signals: Signal[]
}

export interface JobCycle {
  job_id: number
  job_title: string
  project_team: string
  onboarded_count: number
  avg_days: number
}

export interface BucketCount {
  bucket: string // a stable code (recruitReport.bucket.*)
  count: number
}

export interface MonthlyReport {
  month: string
  total_new_resumes: number
  total_new_pipeline: number
  total_new_pool: number
  total_onboarded: number
  avg_cycle_days_by_job: JobCycle[]
  salary_distribution: BucketCount[]
  experience_distribution: BucketCount[]
  team_performance: TeamPerf[]
  signals: Signal[]
}

// ---------------------------------------------------------------- the list behind a funnel bar

export interface FunnelCandidate {
  candidate_id: number
  name: string
  phone: string
  current_status: string
  job_title: string | null
  base_city: string
  // The report reads the candidate's Base地 the same way the other screens do: the dictionary's name when the server
  // sends one, else the city that was typed; `district_name_en` is that name in English (empty for a typed city).
  district_name?: string | null
  district_name_en?: string | null
}

export interface FunnelCandidatePage {
  items: FunnelCandidate[]
  total: number
  page: number
  page_size: number
}

// ---------------------------------------------------------------- the analysis tab

export interface DayStats {
  n: number
  avg_days: number
  median_days: number
  p90_days: number
}

// The stretches of the hiring cycle (stable codes; recruitReport.label.segment_* words them).
export type CycleSegmentCode = 'intake_to_interview' | 'interview_to_offer' | 'offer_to_accept' | 'accept_to_onboard'
export const CYCLE_SEGMENTS: CycleSegmentCode[] = ['intake_to_interview', 'interview_to_offer', 'offer_to_accept', 'accept_to_onboard']

export interface CycleSegment extends DayStats {
  key: CycleSegmentCode
}

export interface CycleGroup {
  key: string
  label: string
  total: DayStats
  segments: CycleSegment[]
}

export interface TimeToHire {
  group_by: string
  total: DayStats
  segments: CycleSegment[]
  groups: CycleGroup[]
}

export interface InterviewCounts {
  pass: number
  fail: number
  no_show: number
  hold: number
  pending: number
  pass_rate_pct: number | null
  no_show_rate_pct: number | null
}

export interface InterviewGroup extends InterviewCounts {
  key: string
  label: string // for a round: "1".."4" (4 = 4 or more)
}

export interface InterviewAnalysis {
  group_by: string
  totals: InterviewCounts
  groups: InterviewGroup[]
}

export interface OfferCounts {
  sent: number
  accepted: number
  declined: number
  withdrawn: number
  awaiting: number
  acceptance_rate_pct: number | null
}

export interface OfferGroup extends OfferCounts {
  key: string
  label: string
}

export interface ReasonCount {
  reason: string // '' = not filled
  count: number
}

export interface OfferAnalysis {
  group_by: string
  totals: OfferCounts
  decision_days: { n: number; median: number }
  decline_reasons: ReasonCount[]
  reject_reasons: ReasonCount[]
  groups: OfferGroup[]
}

export interface SourceRow {
  source: string
  kind: 'named' | 'unfilled' | 'other'
  intake: number
  interview: number
  offer: number
  onboarded: number
  rate_pct: number | null
}

export interface SourceAnalysis {
  rows: SourceRow[]
  pool_intake: number
}

// The reasons the rules give for a job needing attention (recruitReport.attention.* words them).
export type AttentionFlag = 'NO_ACTIVE_CANDIDATES' | 'STALLED' | 'REVIEW_BACKLOG' | 'OFFER_WAITING_LONG' | 'ONBOARD_OVERDUE' | 'FULL_BUT_OPEN'
export const ATTENTION_FLAGS: AttentionFlag[] = ['NO_ACTIVE_CANDIDATES', 'STALLED', 'REVIEW_BACKLOG', 'OFFER_WAITING_LONG', 'ONBOARD_OVERDUE', 'FULL_BUT_OPEN']

export interface JobRow {
  job_id: number
  title: string
  project_team_id: number
  project_team: string
  status: string
  headcount: number
  onboarded: number
  fill_pct: number
  open_days: number
  last_activity_at: string | null
  status_counts: StatusCount[]
  funnel: FunnelStage[]
  stale_count: number
  flags: AttentionFlag[]
  attention_score: number
}

export interface JobAnalysis {
  stale_days: number
  rows: JobRow[]
}

// ---------------------------------------------------------------- the AI insight

export type InsightPeriod = 'weekly' | 'monthly'
export type InsightSource = 'ai' | 'local_fallback'
// The language an insight is written in: the language of the screen. Each language has its own versions on the server.
export type InsightLang = 'zh' | 'en'

export interface InsightVersion {
  version: number
  summary: string
  used_ai: boolean
  is_current: boolean
  source: InsightSource
  model_name: string | null
  generated_by: string | null // the user's name; null for the system
  generated_at: string
  numbers_unverified: string[] // numbers the text states that are not in the data it was made from
}

export interface InsightHistory {
  period: InsightPeriod
  lang: InsightLang
  start: string
  end: string
  items: InsightVersion[]
}

export interface InsightRequest {
  period: InsightPeriod
  start: string
  end: string
  force: boolean
  lang: InsightLang
}

// The frames of the insight stream: open, init, calling, delta*, then done or error. An error with fatal false is a
// degradation: the text shown so far is replaced by the local summary that follows it.
export type InsightEvent =
  | { stage: 'open'; period: InsightPeriod; start: string; end: string }
  | { stage: 'init' }
  | { stage: 'calling'; model: string }
  | { stage: 'delta'; text: string }
  | {
      stage: 'done'
      used_ai: boolean
      cache_hit: boolean
      source: 'cache' | 'generated' | 'local_fallback'
      version: number | null
      generated_at: string | null
      numbers_unverified: string[]
    }
  | { stage: 'error'; code: string; fatal: boolean }

// ---------------------------------------------------------------- calls

const BASE = '/api/reports/recruitment'

// Query parameters that are empty are left out. fresh=1 is the refresh button: compute again, do not read the cache.
function query<T extends object>(params: T, fresh?: boolean): Record<string, unknown> {
  const out = Object.fromEntries(Object.entries(params).filter(([, v]) => v !== undefined && v !== '' && v !== null))
  return fresh ? { ...out, fresh: 1 } : out
}

export interface RangeParams {
  date_from?: string
  date_to?: string
}

export interface FunnelCandidatesParams extends RangeParams {
  stage: FunnelStageCode
  loss: boolean
  page: number
  page_size: number
}

export interface JobsParams extends RangeParams {
  status?: string
  project_team_id?: number
  stale_days?: number
}

// What a tab can be exported as (the `type` of /export).
export type ExportType =
  | 'overview' | 'team_performance' | 'hr_performance' | 'daily' | 'weekly' | 'monthly'
  | 'funnel_candidates' | 'time_to_hire' | 'interviews' | 'offers' | 'sources' | 'jobs'
export type ExportFormat = 'xlsx' | 'csv'

// A report of the analysis tab is asked for by its window and the way it is grouped.
export type GroupBy = 'none' | 'job' | 'team' | 'round' | 'interviewer'

export const recruitReportApi = {
  overview: (params: RangeParams, fresh?: boolean): Res<Overview> => apiClient.get(`${BASE}/overview`, { params: query(params, fresh) }) as Res<Overview>,
  hrPerformance: (params: { days: number; stale_days: number }, fresh?: boolean): Res<HRPerformance> =>
    apiClient.get(`${BASE}/hr-performance`, { params: query(params, fresh) }) as Res<HRPerformance>,
  daily: (day: string, fresh?: boolean): Res<DailyReport> => apiClient.get(`${BASE}/daily`, { params: query({ day }, fresh) }) as Res<DailyReport>,
  weekly: (weekStart: string, fresh?: boolean): Res<WeeklyReport> =>
    apiClient.get(`${BASE}/weekly`, { params: query({ week_start: weekStart }, fresh) }) as Res<WeeklyReport>,
  monthly: (month: string, fresh?: boolean): Res<MonthlyReport> => apiClient.get(`${BASE}/monthly`, { params: query({ month }, fresh) }) as Res<MonthlyReport>,
  funnelCandidates: (params: FunnelCandidatesParams, fresh?: boolean): Res<FunnelCandidatePage> =>
    apiClient.get(`${BASE}/funnel-candidates`, { params: query(params, fresh) }) as Res<FunnelCandidatePage>,
  timeToHire: (params: RangeParams & { group_by: GroupBy }, fresh?: boolean): Res<TimeToHire> =>
    apiClient.get(`${BASE}/time-to-hire`, { params: query(params, fresh) }) as Res<TimeToHire>,
  interviews: (params: RangeParams & { group_by: GroupBy }, fresh?: boolean): Res<InterviewAnalysis> =>
    apiClient.get(`${BASE}/interviews`, { params: query(params, fresh) }) as Res<InterviewAnalysis>,
  offers: (params: RangeParams & { group_by: GroupBy }, fresh?: boolean): Res<OfferAnalysis> =>
    apiClient.get(`${BASE}/offers`, { params: query(params, fresh) }) as Res<OfferAnalysis>,
  sources: (params: RangeParams, fresh?: boolean): Res<SourceAnalysis> => apiClient.get(`${BASE}/sources`, { params: query(params, fresh) }) as Res<SourceAnalysis>,
  jobs: (params: JobsParams, fresh?: boolean): Res<JobAnalysis> => apiClient.get(`${BASE}/jobs`, { params: query(params, fresh) }) as Res<JobAnalysis>,
  insightHistory: (params: { period: InsightPeriod; start: string; end: string; lang: InsightLang }): Res<InsightHistory> =>
    apiClient.get(`${BASE}/ai-summary/history`, { params }) as Res<InsightHistory>,
  // The file as the server sends it. A refusal arrives as a Blob (the response type is blob): it is read back into the
  // usual error body, so the one helper that words errors can read its code.
  export: async (type: ExportType, format: ExportFormat, params: object): Promise<Blob> => {
    try {
      return (await apiClient.get(`${BASE}/export`, { params: query({ ...params, type, format }), responseType: 'blob', timeout: EXPORT_TIMEOUT_MS })) as unknown as Blob
    } catch (err) {
      throw await readBlobError(err)
    }
  },
}

// A big workbook can take longer than apiClient's default 10 seconds.
const EXPORT_TIMEOUT_MS = 60000

// An error whose body is a Blob, with the body read as JSON again (anything else is returned as it was).
export async function readBlobError(err: unknown): Promise<unknown> {
  const res = (err as { response?: { data?: unknown } })?.response
  if (!res || !(res.data instanceof Blob)) return err
  try {
    res.data = JSON.parse(await res.data.text())
  } catch {
    res.data = undefined
  }
  return err
}

// Asks for the AI insight of a period and reads it as it is written. The server refuses before the stream opens with a
// plain error (the scope, a cool-down, a bad period): that rejects like any API call; from the first frame on, every
// end is a frame.
export function streamInsight(req: InsightRequest, onEvent: (e: InsightEvent) => void, signal: AbortSignal): Promise<void> {
  return postSSE<StreamEvent & { stage: string }>('/api/reports/recruitment-funnel/ai-summary-stream', req, (e) => onEvent(e as unknown as InsightEvent), signal)
}

import type {
  DailyReport, FunnelStage, HRPerformance, InsightVersion, MonthlyReport, Overview, Signal, TeamPerf, WeeklyReport,
} from './api'

// What the tests need of a spied call (the spy itself is typed by the call it replaces, which a variable shared by the
// tests of a file cannot be).
export interface Spy {
  mock: { calls: unknown[][]; lastCall: unknown[] | undefined }
  mockResolvedValue: (v: never) => unknown
  mockRejectedValueOnce: (v: unknown) => unknown
}

// Answers of the report endpoints for the tests of the screens (the shapes the server sends).
export const ok = <T,>(data: T) => ({ success: true, data }) as never
export const apiError = (status: number, code: string, details?: unknown) =>
  Object.assign(new Error('Request failed with status code ' + status), { response: { status, data: { success: false, error: { code, message: 'server wording', details } } } })

export const funnelOf = (counts: [number, number, number, number]): FunnelStage[] => {
  const stages = ['intake', 'interview', 'offer', 'onboarded'] as const
  return stages.map((stage, i) => {
    const lost = i === 0 ? 0 : Math.max(counts[i - 1] - counts[i], 0)
    return {
      stage,
      count: counts[i],
      rate_pct: counts[0] ? Math.round((counts[i] * 1000) / counts[0]) / 10 : 0,
      lost,
      lost_pct: i === 0 || !counts[i - 1] ? 0 : Math.round((lost * 1000) / counts[i - 1]) / 10,
    }
  })
}

export const team = (id: number, name: string, total: number, onboarded: number, avg = 12.5): TeamPerf => ({
  project_team_id: id, project_team: name, total, onboarded, rate_pct: total ? Math.round((onboarded * 1000) / total) / 10 : 0, avg_cycle_days: avg,
})

export const overview = (over: Partial<Overview> = {}): Overview => ({
  kpi: {
    open_jobs: 4, recent_resumes_30d: 18, pending_interview_slots: 5, interviewing_candidates: 7, total_onboarded: 12, offers_awaiting_decision: 3,
    onboarding: { overdue: 1, within7: 2, no_date: 0, total: 3 },
  },
  funnel: funnelOf([120, 70, 25, 15]),
  status_distribution: [
    { status: '待审', count: 10 }, { status: '面试中', count: 7 }, { status: '待录用', count: 2 }, { status: '待入职', count: 3 },
    { status: '已入职', count: 12 }, { status: '淘汰', count: 4 }, { status: '备选', count: 0 },
  ],
  team_performance: [team(1, '蚂蚁组', 40, 6), team(2, '平台组', 30, 3)],
  ...over,
})

export const signal = (code: Signal['code'], cur: number, base: number, cur_n = 20, base_n = 120): Signal => ({ code, cur, base, cur_n, base_n })

export const daily = (over: Partial<DailyReport> = {}): DailyReport => ({
  date: '2026-06-01', new_resumes: 6, new_pipeline: 4, new_pool: 2, interviews_held: 3, pending_count: 2, passed_count: 1, failed_count: 1, no_show_count: 1,
  new_resume_candidates: [{ candidate_id: 11, name: '张三', phone: '13800000001', job_title: 'Java 工程师', ai_score: 82, source: 'Boss' }],
  new_resume_candidates_truncated: false,
  pending_candidates: [{ candidate_id: 12, name: '李四', phone: '13800000002', job_title: 'Java 工程师', interviewer: '王面', round: 2, appointment_time: '2026-06-01T06:30:00Z' }],
  pending_candidates_truncated: false,
  no_show_candidates: [{ candidate_id: 13, name: '王五', phone: '13800000003', job_title: null, interviewer: '赵面', round: 1, appointment_time: '2026-06-01T02:00:00Z' }],
  no_show_candidates_truncated: false,
  ...over,
})

export const weekly = (over: Partial<WeeklyReport> = {}): WeeklyReport => ({
  week_start: '2026-06-01', week_end: '2026-06-07', total_new_resumes: 30, total_new_pipeline: 25, total_new_pool: 5,
  funnel: funnelOf([25, 15, 6, 3]), team_performance: [team(1, '蚂蚁组', 25, 3)],
  daily_resumes_trend: Array.from({ length: 7 }, (_, i) => ({ date: `2026-06-0${i + 1}`, count: i, pipeline: i, pool: 0 })),
  interview_breakdown: { round_1: 9, round_2: 4, round_3: 2, round_4_plus: 1 }, signals: [signal('INTERVIEW_PASS_LOW', 55, 70)],
  ...over,
})

export const monthly = (over: Partial<MonthlyReport> = {}): MonthlyReport => ({
  month: '2026-06', total_new_resumes: 80, total_new_pipeline: 70, total_new_pool: 10, total_onboarded: 9,
  avg_cycle_days_by_job: [{ job_id: 5, job_title: 'Java 工程师', project_team: '蚂蚁组', onboarded_count: 4, avg_days: 21.5 }],
  salary_distribution: [{ bucket: 'lt15', count: 3 }, { bucket: '15_25', count: 8 }, { bucket: '25_35', count: 2 }, { bucket: 'gte35', count: 0 }],
  experience_distribution: [{ bucket: '0_1', count: 4 }, { bucket: '8_plus', count: 1 }],
  team_performance: [team(1, '蚂蚁组', 70, 9)], signals: [],
  ...over,
})

export const hrPerformance = (over: Partial<HRPerformance> = {}): HRPerformance => ({
  days: 30, stale_days: 14,
  rows: [
    {
      user_id: 'u1', user_name: '小林', new_resumes: 12, new_resumes_pipeline: 10, new_resumes_pool: 2, interviews_scheduled: 8, interviews_passed: 3, interviews_failed: 1,
      interview_pass_rate_pct: 75, offers_sent: 2, onboarded: 1, resume_to_onboard_rate_pct: 8.3, active_candidates: 9, pending_review: 4, stale_candidates: 2,
    },
    {
      user_id: 'u2', user_name: '小周', new_resumes: 0, new_resumes_pipeline: 0, new_resumes_pool: 0, interviews_scheduled: 0, interviews_passed: 0, interviews_failed: 0,
      interview_pass_rate_pct: null, offers_sent: 0, onboarded: 0, resume_to_onboard_rate_pct: null, active_candidates: 0, pending_review: 0, stale_candidates: 0,
    },
  ],
  team_new_resumes: 12, team_onboarded: 1, team_resume_to_onboard_rate_pct: 8.3, team_stale_candidates: 2, active_user_count: 1,
  ...over,
})

export const version = (n: number, over: Partial<InsightVersion> = {}): InsightVersion => ({
  version: n, summary: `第 ${n} 版洞察`, used_ai: true, is_current: false, source: 'ai', model_name: 'm-1', generated_by: '管理员', generated_at: '2026-06-01T08:00:00Z', numbers_unverified: [], ...over,
})

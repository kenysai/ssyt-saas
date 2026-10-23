import type { ExamGradeResult, ExamPaper, ExamView } from './examApi'

// Fixtures of the exam tests: a paper of one question of each kind, and the exam in each of its states. Only the tests import it.

export const paper: ExamPaper = {
  version: 1,
  duration_minutes: 60,
  total_score: 100,
  questions: [
    { id: 1, type: 'single_choice', dimension: '基础知识', question: '单选：以下哪项正确？', options: ['A. 甲', 'B. 乙', 'C. 丙'], answer: 'A', score: 20 },
    { id: 2, type: 'multiple_choice', dimension: '岗位核心技能', question: '多选：以下哪些正确？', options: ['A. 甲', 'B. 乙', 'C. 丙'], answer: ['A', 'C'], score: 20 },
    { id: 3, type: 'short_answer', dimension: '简历真实性核验', question: '简答：请说明你在项目中的做法。', scoring_points: ['说明整体思路', '给出关键步骤'], score: 30 },
    { id: 4, type: 'code', dimension: '解决问题能力', question: '代码：找出 bug。\n```python\ndef f(x):\n    return x+1\n```', language: 'python', scoring_points: ['指出问题所在'], score: 30 },
  ],
}

export const grade: ExamGradeResult = {
  total_score: 72,
  dimension_scores: { 基础知识: { got: 20, full: 20 }, 岗位核心技能: { got: 0, full: 20 }, 简历真实性核验: { got: 22, full: 30 }, 解决问题能力: { got: 30, full: 30 } },
  per_question: [
    { id: 1, got: 20, ai_got: 20, full: 20, comment: '' },
    { id: 2, got: 0, ai_got: 0, full: 20, comment: '' },
    { id: 3, got: 22, ai_got: 22, full: 30, comment: '思路清晰，缺风险', needs_review: true },
    { id: 4, got: 30, ai_got: 30, full: 30, comment: '找到了 bug' },
  ],
  overall_comment: '基础扎实，项目细节略少。',
  strengths: ['思路清晰'],
  weaknesses: ['缺少风险意识'],
  recommendation: '推荐进面',
  recommendation_by: 'system',
  system_recommendation: '推荐进面',
  interview_followups: ['追问一：请讲讲你说的缓存策略。', '追问二：线上事故怎么复盘？'],
  grader: 'llm',
  model: 'fake-model',
}

const NOW = '2026-10-23T08:00:00Z'

export function exam(over: Partial<ExamView> = {}): ExamView {
  return {
    id: 11, candidate_id: 7, job_id: 3, job_title: '后端工程师', status: 'draft', display_state: 'draft', difficulty: '中级', questions: paper, answers: {},
    time_limit_seconds: 3600, started_at: null, deadline_at: null, submitted_at: null, submit_kind: null, late_seconds: 0, time_used_seconds: null, auto_submitted: false,
    switch_count: 0, paste_count: 0, fullscreen_exits: 0, integrity: {}, signals: {}, objective_score: null, objective_full: null, total_score: null,
    ai_recommendation: null, grade_result: {}, review: {}, grader: null, has_link: false, token_expiry: null, sent_at: null, graded_at: null, created_at: NOW,
    created_by_name: 'HR 小李', ...over,
  }
}

export const sent = (over: Partial<ExamView> = {}) => exam({ status: 'sent', display_state: 'sent', has_link: true, sent_at: NOW, token_expiry: '2099-01-01T00:00:00Z', ...over })
export const inProgress = (over: Partial<ExamView> = {}) =>
  sent({ display_state: 'in_progress', started_at: NOW, deadline_at: new Date(Date.now() + 25 * 60_000).toISOString(), ...over })
export const submitted = (over: Partial<ExamView> = {}) =>
  exam({
    status: 'submitted', display_state: 'submitted', has_link: true, sent_at: NOW, started_at: NOW, submitted_at: '2026-10-23T08:40:00Z', submit_kind: 'candidate',
    time_used_seconds: 2400, objective_score: 20, objective_full: 40, answers: { 1: 'A', 2: ['A'], 3: '我的做法是……', 4: 'return x + 1 没问题' }, ...over,
  })
export const graded = (over: Partial<ExamView> = {}) =>
  submitted({ status: 'graded', display_state: 'graded', total_score: 72, ai_recommendation: '推荐进面', grade_result: grade, grader: 'llm', graded_at: '2026-10-23T09:00:00Z', ...over })

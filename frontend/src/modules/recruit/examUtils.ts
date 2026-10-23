import type { TFunction } from 'i18next'
import type {
  ExamAnswer, ExamAnswers, ExamCounters, ExamDisplayState, ExamGradeResult, ExamPaper, ExamQuestion, ExamQuestionGrade, ExamRecommendation,
  ExamStarted, ExamView, InterviewQuestionItem,
} from './examApi'
import { EXAM_DIMENSIONS, EXAM_RECOMMENDATIONS } from './examApi'

// Helpers of the written exam that are plain functions: the clock of the candidate's page, the text of a question, what
// an answer is, the readers of the server's JSON columns and the words of the stored Chinese vocabularies.

// ---------------------------------------------------------------- the clock

// How often the page saves what the candidate wrote (when something changed), and how many characters a paste must have
// to count as one (rims' threshold).
export const AUTOSAVE_MS = 15_000
export const PASTE_MIN_CHARS = 20
// A countdown at or under this many seconds is shown in red.
export const URGENT_SECONDS = 60

// The server's clock minus the browser's, in ms: the browser's clock may be minutes off, the deadline is the server's.
export function clockOffset(serverTime: string | null | undefined, localNow: number): number {
  const server = serverTime ? new Date(serverTime).getTime() : NaN
  return Number.isNaN(server) ? 0 : server - localNow
}

// The seconds left until the deadline by the server's clock (never below 0), or null when there is no deadline.
export function remainingSeconds(deadline: string | null | undefined, offsetMs: number, localNow: number): number | null {
  const end = deadline ? new Date(deadline).getTime() : NaN
  if (Number.isNaN(end)) return null
  return Math.max(0, Math.ceil((end - (localNow + offsetMs)) / 1000))
}

// 3725 -> "1:02:05", 125 -> "02:05"
export function formatClock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const pad = (n: number) => String(n).padStart(2, '0')
  return h > 0 ? `${h}:${pad(m)}:${pad(s % 60)}` : `${pad(m)}:${pad(s % 60)}`
}

// ---------------------------------------------------------------- the text of a question

export type TextPart = { kind: 'text' | 'code'; text: string; lang?: string }

const FENCE = /^ {0,3}(`{3,})\s*([^\s`]*)[^`]*$/

// The question text cut into prose and fenced code blocks. A fence is a line of three or more backticks (with a language
// after it); it ends at a line of at least as many backticks and nothing else. A fence that is never closed runs to the
// end of the text. The text inside a fence is kept as written.
export function splitFences(text: string): TextPart[] {
  const parts: TextPart[] = []
  let prose: string[] = []
  let code: string[] | null = null
  let ticks = 0
  let lang = ''
  const flushProse = () => {
    if (prose.length > 0) parts.push({ kind: 'text', text: prose.join('\n') })
    prose = []
  }
  for (const line of text.replace(/\r\n?/g, '\n').split('\n')) {
    if (code === null) {
      const m = FENCE.exec(line)
      if (m) {
        flushProse()
        code = []
        ticks = m[1].length
        lang = m[2]
      } else {
        prose.push(line)
      }
    } else if (new RegExp(`^ {0,3}\`{${ticks},}\\s*$`).test(line)) {
      parts.push({ kind: 'code', text: code.join('\n'), lang: lang || undefined })
      code = null
    } else {
      code.push(line)
    }
  }
  if (code !== null) parts.push({ kind: 'code', text: code.join('\n'), lang: lang || undefined })
  else flushProse()
  return parts.filter((p) => p.kind === 'code' || p.text.trim() !== '')
}

export type InlinePart = { code: boolean; text: string }

// A line cut into plain text and `inline code`. A run of backticks opens a code span and the next run of the same length
// closes it; a run that never closes is plain text.
export function splitInline(line: string): InlinePart[] {
  const out: InlinePart[] = []
  let plain = ''
  let i = 0
  while (i < line.length) {
    if (line[i] !== '`') {
      plain += line[i++]
      continue
    }
    let n = 0
    while (line[i + n] === '`') n++
    const open = '`'.repeat(n)
    let close = -1
    for (let j = i + n; j < line.length; ) {
      if (line[j] !== '`') {
        j++
        continue
      }
      let k = 0
      while (line[j + k] === '`') k++
      if (k === n) {
        close = j
        break
      }
      j += k
    }
    if (close < 0) {
      plain += open
      i += n
      continue
    }
    if (plain) out.push({ code: false, text: plain })
    plain = ''
    out.push({ code: true, text: line.slice(i + n, close).replace(/^ (.*\S.*) $/, '$1') })
    i = close + n
  }
  if (plain) out.push({ code: false, text: plain })
  return out
}

// ---------------------------------------------------------------- answers

// The letter of the option at an index: A, B, C ...
export const optionLetter = (index: number): string => String.fromCharCode(65 + index)

export function isAnswered(a: ExamAnswer | undefined): boolean {
  return Array.isArray(a) ? a.length > 0 : typeof a === 'string' && a.trim() !== ''
}

// A multiple choice with a letter ticked or unticked: sorted, no duplicates.
export function toggleLetter(current: ExamAnswer | undefined, letter: string): string[] {
  const set = new Set(Array.isArray(current) ? current : [])
  if (set.has(letter)) set.delete(letter)
  else set.add(letter)
  return [...set].sort()
}

// What is sent: the questions that have an answer. A cleared answer is simply not there.
export function answersToSend(answers: ExamAnswers): ExamAnswers {
  return Object.fromEntries(Object.entries(answers).filter(([, a]) => isAnswered(a)))
}

export function answeredCount(questions: { id: number }[], answers: ExamAnswers): number {
  return questions.filter((q) => isAnswered(answers[String(q.id)])).length
}

export function sameAnswers(a: ExamAnswers, b: ExamAnswers): boolean {
  return JSON.stringify(sortedEntries(answersToSend(a))) === JSON.stringify(sortedEntries(answersToSend(b)))
}
const sortedEntries = (a: ExamAnswers) => Object.entries(a).sort(([x], [y]) => (x < y ? -1 : x > y ? 1 : 0))

export const isChoiceQuestion = (q: Pick<ExamQuestion, 'type'>): boolean => q.type === 'single_choice' || q.type === 'multiple_choice'

// Whether a choice answer is the reference one (the letters in any order); undefined for a question that is not a choice.
export function isChoiceCorrect(q: ExamQuestion, answer: unknown): boolean | undefined {
  if (!isChoiceQuestion(q)) return undefined
  const norm = (v: unknown) => (Array.isArray(v) ? [...v].map(String).sort().join(',') : typeof v === 'string' ? v : '')
  return norm(answer) !== '' && norm(answer) === norm(q.answer)
}

// A reference answer or a candidate's answer as one line of text: "A", "A,C", or the text itself.
export function answerText(a: ExamAnswer | undefined | null): string {
  if (Array.isArray(a)) return a.join(',')
  return typeof a === 'string' ? a : ''
}

// ---------------------------------------------------------------- what the page keeps when it is reloaded or offline

// The page keeps its unsaved state (answers, counters, the last save number it used) in sessionStorage, which survives a
// reload of the tab and is gone when the tab is closed, so that a candidate who loses the connection and reloads does not
// lose what they wrote since the last save that got through.
export interface ExamBackup {
  answers: ExamAnswers
  seq: number // the highest save number this page used
  counters: ExamCounters
}

const backupKey = (token: string) => `exam-backup:${token}`

export function readBackup(token: string): ExamBackup | null {
  try {
    const raw = sessionStorage.getItem(backupKey(token))
    const b = raw ? (JSON.parse(raw) as Partial<ExamBackup>) : null
    if (!b || typeof b.seq !== 'number' || !b.answers || typeof b.answers !== 'object' || !b.counters) return null
    return b as ExamBackup
  } catch {
    return null
  }
}

export function writeBackup(token: string, backup: ExamBackup): void {
  try {
    sessionStorage.setItem(backupKey(token), JSON.stringify(backup))
  } catch {
    // storage full or blocked: the page then simply has no backup
  }
}

export function clearBackup(token: string): void {
  try {
    sessionStorage.removeItem(backupKey(token))
  } catch {
    // nothing to clear
  }
}

// The state a started exam goes on with: the backup when it is at least as new as what the server has (its last save
// number is not below the server's), else what the server has (another device saved since).
export function resumeState(started: Pick<ExamStarted, 'answers' | 'save_seq'>, backup: ExamBackup | null): { answers: ExamAnswers; seq: number; counters: ExamCounters | null; fromBackup: boolean } {
  const serverAnswers = started.answers && typeof started.answers === 'object' ? started.answers : {}
  if (backup && backup.seq >= started.save_seq) {
    return { answers: backup.answers, seq: backup.seq, counters: backup.counters, fromBackup: !sameAnswers(backup.answers, serverAnswers) }
  }
  return { answers: serverAnswers, seq: started.save_seq, counters: null, fromBackup: false }
}

// ---------------------------------------------------------------- the readers of the server's JSON

const isRecord = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)

// The paper of an exam; an exam whose questions column holds something else (a row written by hand) has none.
export function readPaper(raw: unknown): ExamPaper {
  const m = isRecord(raw) ? raw : {}
  const questions = Array.isArray(m.questions) ? (m.questions.filter(isRecord) as unknown as ExamQuestion[]) : []
  return {
    version: typeof m.version === 'number' ? m.version : 1,
    duration_minutes: typeof m.duration_minutes === 'number' ? m.duration_minutes : 0,
    total_score: typeof m.total_score === 'number' ? m.total_score : questions.reduce((s, q) => s + (q.score || 0), 0),
    questions,
  }
}

// The grading of an exam, or null when it was not graded.
export function readGrade(exam: Pick<ExamView, 'grade_result'>): ExamGradeResult | null {
  const g = exam.grade_result
  return isRecord(g) && Array.isArray(g.per_question) ? (g as unknown as ExamGradeResult) : null
}

// The score of each question as HR's review has it, for the review dialog: HR's own score first, else the grader's.
export function gradeOf(grade: ExamGradeResult | null, id: number): ExamQuestionGrade | undefined {
  return grade?.per_question.find((q) => q.id === id)
}

// The questions of the candidate's interview list as texts (an entry is {question, source}; an older one a string).
export function interviewQuestionTexts(list: unknown): string[] {
  return (Array.isArray(list) ? list : []).flatMap((it) => {
    const q = typeof it === 'string' ? it : isRecord(it) && typeof it.question === 'string' ? it.question : ''
    return q.trim() ? [q.trim()] : []
  })
}

export function readInterviewList(list: unknown): InterviewQuestionItem[] {
  return interviewQuestionTexts(list).map((question) => ({ question }))
}

// Where a question stands in the candidate's list as the server counts it (every entry counts, a blank one too), or -1.
export function interviewQuestionIndex(list: unknown, question: string): number {
  return (Array.isArray(list) ? list : []).findIndex((it) => (typeof it === 'string' ? it : isRecord(it) && typeof it.question === 'string' ? it.question : '').trim() === question.trim())
}

// ---------------------------------------------------------------- states, tones, signals

// What an exam is shown as: the server's derived state, and an expired link the moment its time passes (a list that was
// loaded before is not stale about that).
export function examDisplayState(exam: Pick<ExamView, 'display_state' | 'token_expiry' | 'started_at'>, now: number = Date.now()): ExamDisplayState {
  if (exam.display_state === 'sent' && !exam.started_at && exam.token_expiry && new Date(exam.token_expiry).getTime() < now) return 'expired'
  return exam.display_state
}

export type Tone = 'success' | 'warning' | 'error' | 'default'

export function recommendationTone(rec: string | null | undefined): Tone {
  switch (rec) {
    case '推荐进面': return 'success'
    case '谨慎': return 'warning'
    case '不建议': return 'error'
    default: return 'default'
  }
}

export interface SignalSummary {
  switchCount: number
  pasteCount: number
  fullscreenExits: number
  autoSubmitted: boolean
  serverTimeout: boolean
  usedMinutes: number | null
  lateSeconds: number
  largePasteQuestions: number[]
  hasSignal: boolean // anything the HR should look at; the words say "signal", never "verdict"
}

export function signalsSummary(exam: Pick<ExamView, 'switch_count' | 'paste_count' | 'fullscreen_exits' | 'auto_submitted' | 'submit_kind' | 'time_used_seconds' | 'late_seconds' | 'signals'>): SignalSummary {
  const large = Array.isArray(exam.signals?.large_paste_questions) ? exam.signals.large_paste_questions : []
  const s: SignalSummary = {
    switchCount: exam.switch_count, pasteCount: exam.paste_count, fullscreenExits: exam.fullscreen_exits, autoSubmitted: exam.auto_submitted,
    serverTimeout: exam.submit_kind === 'server_timeout', usedMinutes: exam.time_used_seconds == null ? null : Math.round(exam.time_used_seconds / 60),
    lateSeconds: exam.late_seconds, largePasteQuestions: large, hasSignal: false,
  }
  s.hasSignal = s.switchCount > 0 || s.pasteCount > 0 || s.fullscreenExits > 0 || s.autoSubmitted || s.lateSeconds > 0 || large.length > 0
  return s
}

// ---------------------------------------------------------------- words

// The stored Chinese words are shown in the user's language: the difficulty, the dimension, the recommendation. A word the
// build does not know is shown as stored.
export const difficultyLabel = (t: TFunction, v: string) => (['初级', '中级', '高级'].includes(v) ? t(`recruit.exam.difficulty.${v}`) : v)
export const dimensionLabel = (t: TFunction, v: string) => ((EXAM_DIMENSIONS as readonly string[]).includes(v) ? t(`recruit.exam.dimension.${DIMENSION_KEYS[v]}`) : v)
export const recommendationLabel = (t: TFunction, v: string) =>
  (EXAM_RECOMMENDATIONS as readonly string[]).includes(v) ? t(`recruit.exam.recommendation.${REC_KEYS[v as ExamRecommendation]}`) : v
export const questionTypeLabel = (t: TFunction, v: string) => t(`recruit.exam.type.${v}`, { defaultValue: v })
export const examStateLabel = (t: TFunction, v: string) => t(`recruit.exam.state.${v}`, { defaultValue: v })
export const graderLabel = (t: TFunction, v: string | null | undefined) => (v ? t(`recruit.exam.grader.${v}`, { defaultValue: v }) : '')

const DIMENSION_KEYS: Record<string, string> = { 岗位核心技能: 'core', 简历真实性核验: 'resume', 解决问题能力: 'solve', 基础知识: 'basics' }
const REC_KEYS: Record<ExamRecommendation, string> = { 推荐进面: 'hire', 谨慎: 'caution', 不建议: 'reject' }

// ---------------------------------------------------------------- what the public link answered

export type LinkFailure = 'invalid' | 'expired' | 'submitted' | 'timeUp' | 'rateLimited' | 'seq' | 'other'

// How a refused call of the public link is told apart: the codes of the exam link, the shared 429, and the one 400 a
// submission can get (its save number is older than a save that is stored: another page of the same link saved later).
export function linkFailure(err: unknown): LinkFailure {
  const res = (err as { response?: { status?: number; data?: { error?: { code?: string; details?: { field?: string } | null } } } })?.response
  const code = res?.data?.error?.code
  switch (code) {
    case 'RECRUIT_EXAM_LINK_INVALID': return 'invalid'
    case 'RECRUIT_EXAM_LINK_EXPIRED': return 'expired'
    case 'RECRUIT_EXAM_ALREADY_SUBMITTED': return 'submitted'
    case 'RECRUIT_EXAM_TIME_UP': return 'timeUp'
    case 'TOO_MANY_REQUESTS': return 'rateLimited'
    case 'RECRUIT_FIELD_INVALID': return res?.data?.error?.details?.field === 'seq' ? 'seq' : 'other'
    default: return res?.status === 429 ? 'rateLimited' : 'other'
  }
}

// ---------------------------------------------------------------- the stream of a generation or a grading

export type ExamStreamKind = 'generate' | 'grade'

// The words for the stage a stream is at: the wording of that stream, else the common one, else "working".
export function examStageLabel(t: TFunction, kind: ExamStreamKind, stage: string, model: string): string {
  if (!stage) return t('recruit.exam.stage.waiting')
  return t([`recruit.exam.stage.${kind}.${stage}`, `recruit.exam.stage.common.${stage}`, 'recruit.exam.stage.working'], { model })
}

// How many characters the model is expected to write, for the bar (it is never full before the stream says it is done).
export const EXPECTED_CHARS: Record<ExamStreamKind, number> = { generate: 6000, grade: 3000 }

// ---------------------------------------------------------------- the form that asks for a paper

export const EXAM_COUNT_MAX = { single_choice: 20, multiple_choice: 20, short_answer: 20, code: 10 } as const
export const EXAM_TOTAL_MAX = 30
export const EXAM_TIME_MAX = 480

export type ExamFormField = keyof typeof EXAM_COUNT_MAX | 'time_limit_minutes'
export interface ExamFormText { single_choice: string; multiple_choice: string; short_answer: string; code: string; time_limit_minutes: string }

// What is wrong with the form, by field ('total' for the sum of the four counts), or nothing. A blank box is not a number.
export function examFormErrors(f: ExamFormText): Partial<Record<ExamFormField | 'total', true>> {
  const errors: Partial<Record<ExamFormField | 'total', true>> = {}
  const whole = (s: string) => (/^\d{1,3}$/.test(s.trim()) ? Number(s) : NaN)
  let total = 0
  for (const k of Object.keys(EXAM_COUNT_MAX) as (keyof typeof EXAM_COUNT_MAX)[]) {
    const n = whole(f[k])
    if (!(n >= 0 && n <= EXAM_COUNT_MAX[k])) errors[k] = true
    else total += n
  }
  const minutes = whole(f.time_limit_minutes)
  if (!(minutes >= 0 && minutes <= EXAM_TIME_MAX)) errors.time_limit_minutes = true
  if (total > EXAM_TOTAL_MAX) errors.total = true
  return errors
}

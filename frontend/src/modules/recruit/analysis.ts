import type { TFunction } from 'i18next'
import type { AIScore, EducationEntry, IntakeEvent, Mandatory, ProjectItem, Skill, WorkItem } from './api'
import { messageKey } from './utils'

// The analysis results are JSON columns the server stores as the analysis master wrote them, after cleaning. They are
// still read defensively: a column can be NULL, `{}` (an analysis that has not run yet), or the shape of an older
// build, and a screen must never throw on it.

const asRecord = (v: unknown): Record<string, unknown> | undefined => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : undefined)
const asList = (v: unknown): unknown[] => (Array.isArray(v) ? v : [])
const text = (v: unknown): string => (typeof v === 'string' ? v : typeof v === 'number' ? String(v) : '')
const textList = (v: unknown): string[] => asList(v).map(text).filter(Boolean)
const score = (v: unknown): number | null => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, Math.min(100, Math.round(v))) : null)

// The score block of a candidate (ai_parsed_info), or undefined when no analysis wrote one.
export function readScore(raw: unknown): AIScore | undefined {
  const m = asRecord(raw)
  if (!m || Object.keys(m).length === 0) return undefined
  const d = asRecord(m.dimensions) ?? {}
  const total = score(m.total_score)
  if (total === null && !m.core_advantages && !m.risk_warnings && !m.interview_suggestions) return undefined
  return {
    total_score: total ?? 0,
    dimensions: { tech_match: score(d.tech_match), background_match: score(d.background_match), stability_match: score(d.stability_match) },
    core_advantages: textList(m.core_advantages),
    risk_warnings: textList(m.risk_warnings),
    interview_suggestions: text(m.interview_suggestions),
  }
}

// The verdict on the must-haves (ai_mandatory_check). Without items there is nothing to show: the JD named no must-have,
// or the analysis predates the verdict.
export function readMandatory(raw: unknown): Mandatory {
  const m = asRecord(raw)
  const items = asList(m?.items).flatMap((it) => {
    const r = asRecord(it)
    return r && text(r.requirement) ? [{ requirement: text(r.requirement), met: r.met === true, evidence: text(r.evidence) }] : []
  })
  // the verdict is what the items say, whatever "passed" the column carries
  return { passed: items.every((i) => i.met), items, summary: text(m?.summary) }
}

export function readSkills(raw: unknown): Skill[] {
  return asList(raw).flatMap((s) => {
    const r = asRecord(s)
    return r && text(r.skill) ? [{ skill: text(r.skill), level: text(r.level) }] : []
  })
}

export function readWork(raw: unknown): WorkItem[] {
  return asList(raw).flatMap((w) => {
    const r = asRecord(w)
    return r ? [{ company: text(r.company), period: text(r.period), title: text(r.title), duties: text(r.duties) }] : []
  })
}

export function readProjects(raw: unknown): ProjectItem[] {
  return asList(raw).flatMap((p) => {
    const r = asRecord(p)
    return r ? [{ name: text(r.name), period: text(r.period), description: text(r.description), responsibilities: text(r.responsibilities), tech_stack: textList(r.tech_stack) }] : []
  })
}

export function readEducation(raw: unknown): EducationEntry[] {
  return asList(asRecord(raw)?.history).flatMap((e) => {
    const r = asRecord(e)
    return r ? [{ school: text(r.school), major: text(r.major), degree: text(r.degree), period: text(r.period), type: text(r.type) }] : []
  })
}

// ---------------------------------------------------------------- a stuck analysis

// After this many minutes in the queue an analysis is shown as stuck (the server restarts the work by itself when its
// lease runs out; the chip only tells the user that it is taking long).
export const STUCK_AFTER_MINUTES = 3

// How many whole minutes an analysis has been running, counted from when it was started (not from when the
// candidate was entered: a re-analysis of an old candidate would show "stuck for thousands of minutes"). 0 when
// it is not stuck yet or the start is unknown.
export function stuckMinutes(startedAt: string | null | undefined, now: number = Date.now()): number {
  if (!startedAt) return 0
  const t = new Date(startedAt).getTime()
  if (Number.isNaN(t)) return 0
  const minutes = Math.floor((now - t) / 60_000)
  return minutes >= STUCK_AFTER_MINUTES ? minutes : 0
}

// ---------------------------------------------------------------- the state of a stream shown to the user

export type StreamKind = 'upload' | 'reupload' | 'rescore' | 'parse'

export interface StreamState {
  busy: boolean
  stage: string // the last stage seen; '' before the first frame
  model: string
  textLength: number
  delta: string // what the model has written so far (the end of it, when it is long)
  totalLen: number
  skippedAI: boolean // the cleaning master was not available (no AI configured): the resume is stored as it is
  warnCode: string // a failure the stream went on after (the cleaning master failed, the original text is used)
  failed: boolean // the stream ended with an error
  errorCode: string
  errorMsg: string // the server's own wording, the fallback of a code the screen has no wording for
  existingName: string // RECRUIT_PHONE_TAKEN of a re-upload: whom the new phone number belongs to, when the requester may know
  existingId: number | null
  finished: boolean // a terminal frame arrived (saved / done / error / dedup_error / archive_hit)
}

export const initialStream: StreamState = {
  busy: false, stage: '', model: '', textLength: 0, delta: '', totalLen: 0, skippedAI: false, warnCode: '', failed: false,
  errorCode: '', errorMsg: '', existingName: '', existingId: null, finished: false,
}

const DELTA_KEEP = 20_000
const TERMINAL = new Set(['done', 'saved', 'error', 'dedup_error', 'archive_hit'])
// A cleaning that failed does not end the upload: the original text is used and the stream goes on.
const NON_FATAL = new Set(['RECRUIT_AI_CLEAN_FAILED'])

export function startStream(): StreamState {
  return { ...initialStream, busy: true, stage: 'open' }
}

export function applyStreamEvent(s: StreamState, ev: IntakeEvent): StreamState {
  switch (ev.stage) {
    case 'delta': {
      const delta = s.delta + (ev.text ?? '')
      return { ...s, stage: 'delta', delta: delta.length > DELTA_KEEP ? delta.slice(-DELTA_KEEP) : delta, totalLen: typeof ev.total_len === 'number' ? ev.total_len : s.totalLen }
    }
    case 'text_extracted':
      return { ...s, stage: ev.stage, textLength: typeof ev.length === 'number' ? ev.length : s.textLength }
    case 'clean_calling':
    case 'calling':
      return { ...s, stage: ev.stage, model: ev.model ?? s.model, skippedAI: s.skippedAI || ev.code === 'RECRUIT_AI_NOT_CONFIGURED' }
    case 'error': {
      const code = ev.code ?? ''
      if (NON_FATAL.has(code)) return { ...s, warnCode: code }
      return {
        ...s, stage: 'error', failed: true, errorCode: code, errorMsg: ev.msg ?? '', finished: true,
        existingName: ev.existing_name ?? '', existingId: ev.existing_candidate_id ?? null,
      }
    }
    default:
      return { ...s, stage: ev.stage, finished: s.finished || TERMINAL.has(ev.stage) }
  }
}

// The words for a stage. A stage this build has no wording for shows as "working".
export function stageLabel(t: TFunction, kind: StreamKind, s: Pick<StreamState, 'stage' | 'model' | 'textLength' | 'skippedAI'>): string {
  if (!s.stage) return t('recruit.intake.stage.waiting')
  if (s.stage === 'clean_calling' && s.skippedAI) return t('recruit.intake.stage.cleanSkipped')
  return t([`recruit.intake.stage.${kind}.${s.stage}`, `recruit.intake.stage.common.${s.stage}`, 'recruit.intake.stage.waiting'], {
    model: s.model, count: s.textLength,
  })
}

// The wording of an error code a stream or a batch log carries: recruit.message.<code>, else the server's text, else the
// caller's fallback.
export function codeMessage(t: TFunction, code: string | undefined, fallback: string): string {
  if (!code) return fallback
  return t(`recruit.message.${messageKey(code)}`, { defaultValue: fallback })
}

// What to tell the user about a stream that ended in failure: the wording of the error frame's code, else the server's
// text it carried, else what the caller worded (a refused request, a broken connection).
export function streamErrorText(t: TFunction, s: Pick<StreamState, 'errorCode' | 'errorMsg' | 'existingName' | 'existingId'>): string {
  if (s.errorCode === 'RECRUIT_PHONE_TAKEN') {
    // Out of the requester's data scope the frame names nobody: the generic wording.
    return s.existingName ? t('recruit.intake.message.phoneTakenBy', { name: s.existingName, id: s.existingId ?? '' }) : t('recruit.message.phoneTakenGeneric')
  }
  return codeMessage(t, s.errorCode, s.errorMsg || t('recruit.intake.message.streamFailed'))
}

// The progress bar of a stream: how much of the text the model is expected to write has arrived (never full before the
// stream says it is done). A stream that ended on a duplicate or an archive hit did not complete: its bar stays where it was.
export function streamPercent(s: Pick<StreamState, 'totalLen' | 'stage'>, expectedChars: number): number {
  if (s.stage === 'saved' || s.stage === 'done') return 100
  return Math.min(95, Math.round((s.totalLen / expectedChars) * 100))
}

// ---------------------------------------------------------------- the log of a batch

// One line of a batch's log in words: recruit.intake.batchLog.<key>, the dots of the server's key written as
// underscores ("file.success" -> file_success). A failure's code is worded like every code (recruit.message.*); a key
// this build does not know shows as the key itself, never as a blank line.
export function batchLogText(t: TFunction, log: { key: string; params?: Record<string, unknown> }): string {
  const params: Record<string, unknown> = { ...log.params }
  if (typeof params.code === 'string') params.reason = codeMessage(t, params.code, params.code)
  // two keys read differently by a parameter: a success into the talent pool has no score, a duplicate may name its owner
  let name = log.key.replace(/\./g, '_')
  if (log.key === 'file.success' && params.pool === true) name += '_pool'
  if (log.key === 'file.duplicate' && params.name) name += '_named'
  return t(`recruit.intake.batchLog.${name}`, { ...params, defaultValue: log.key })
}

import type { InsightEvent } from './api'

// What the insight banner shows of one run of the stream. A run is never left open-ended: it ends as done (the
// "done" frame came) or as failed (a fatal "error" frame, a refused request, a connection that broke or closed with no
// end frame).
export type InsightPhase = 'idle' | 'running' | 'done' | 'error' | 'restricted'

export interface InsightState {
  phase: InsightPhase
  stage: 'open' | 'init' | 'calling' | 'delta' | ''
  text: string // what has been written so far
  source: 'cache' | 'generated' | 'local_fallback' | ''
  usedAI: boolean
  version: number | null
  generatedAt: string | null
  unverified: string[] // numbers of the text that are not in the data
  degradedCode: string // the code of the failure the local summary stands in for ('' when there was none)
  errorCode: string // the code of the failure that ended the run ('' for a refused request: its wording is errorMessage)
  errorMessage: string // the wording of a failure that came as a refused request
  finished: boolean
  forced: boolean // the run asked for a new version (so a retry of it asks for one again)
}

export const idleInsight: InsightState = {
  phase: 'idle', stage: '', text: '', source: '', usedAI: false, version: null, generatedAt: null, unverified: [],
  degradedCode: '', errorCode: '', errorMessage: '', finished: false, forced: false,
}

export const restrictedInsight: InsightState = { ...idleInsight, phase: 'restricted' }

export const startInsight = (force = false): InsightState => ({ ...idleInsight, phase: 'running', forced: force })

// A frame in, the new state out. A frame this build does not know is ignored.
export function applyInsightEvent(s: InsightState, ev: InsightEvent): InsightState {
  switch (ev.stage) {
    case 'open':
    case 'init':
    case 'calling':
      return { ...s, stage: ev.stage }
    case 'delta':
      return { ...s, stage: 'delta', text: s.text + (typeof ev.text === 'string' ? ev.text : '') }
    case 'done':
      return {
        ...s, phase: 'done', finished: true, source: ev.source, usedAI: !!ev.used_ai, version: ev.version ?? null, generatedAt: ev.generated_at ?? null,
        unverified: Array.isArray(ev.numbers_unverified) ? ev.numbers_unverified : [],
      }
    case 'error':
      // A degradation (not fatal): what was written so far is dropped, the local summary is the next frame.
      if (!ev.fatal) return { ...s, text: '', degradedCode: ev.code }
      return { ...s, phase: 'error', finished: true, errorCode: ev.code }
    default:
      return s
  }
}

// A request the server refused before the stream (the scope, a cool-down, a bad period) or a connection that failed.
export const refused = (s: InsightState, message: string): InsightState => ({ ...s, phase: 'error', finished: true, errorCode: '', errorMessage: message })

// The stream closed (a proxy, a restart) without saying how it ended: never shown as a success.
export const interrupted = (s: InsightState, message: string): InsightState => (s.finished ? s : refused(s, message))

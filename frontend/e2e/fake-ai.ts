import { FAKE_AI_URL } from './env'

// Control of the fake AI provider the test backend is configured with (backend/internal/testutil/fakeai, run as
// backend/cmd/fakeai by scripts/test-backend.sh). By default it answers like a cooperative model: valid JSON for the
// cleaning master, the analysis master and the structure parser, built from the resume text it is sent. A spec that
// needs the AI to misbehave sets a mode for one step; call reset() first (and after) so specs stay independent.

export type FakeAIKind = 'clean' | 'analyze' | 'parse' | 'vision' | 'report' | 'exam_generate' | 'exam_grade' | 'other'
/** ok = the default; empty = a valid reply with an empty skeleton; truncated = JSON cut off (finish_reason length);
 *  error = HTTP 500; hang = never answers; slow = the normal reply after `delayMs` (setMode's fourth argument). */
export type FakeAIMode = 'ok' | 'empty' | 'truncated' | 'error' | 'hang' | 'slow'

export interface FakeAICall {
  kind: FakeAIKind
  model: string
  stream: boolean
  json_mode: boolean
  images: number
  /** the first 120 characters of the user message */
  user_head: string
}

async function control(path: string, init?: RequestInit) {
  const res = await fetch(`${FAKE_AI_URL}${path}`, init).catch((e: Error) => {
    throw new Error(`fake AI is not reachable at ${FAKE_AI_URL} (${e.message}); start the test environment: make test-env-up`)
  })
  if (!res.ok) throw new Error(`fake AI ${path}: ${res.status}`)
  return res
}

export const fakeAI = {
  /** Forget the calls and every mode. */
  async reset() {
    await control('/__fake/reset', { method: 'POST' })
  },
  /** Answer the next `times` requests of a step in `mode` (times 0 = until reset). */
  async setMode(kind: FakeAIKind, mode: FakeAIMode, times = 0, delayMs = 0) {
    await control('/__fake/mode', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ kind, mode, times, delay_ms: delayMs }),
    })
  },
  async calls(): Promise<{ counts: Partial<Record<FakeAIKind, number>>; calls: FakeAICall[] }> {
    return (await control('/__fake/calls')).json() as Promise<{ counts: Partial<Record<FakeAIKind, number>>; calls: FakeAICall[] }>
  },
  /** How many requests of a step the AI has had since the last reset. */
  async count(kind: FakeAIKind): Promise<number> {
    return (await this.calls()).counts[kind] ?? 0
  },
}

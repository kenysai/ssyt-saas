import { FAKE_TS_URL } from './env'

// Control of the fake TypeSafe System One service the test backend is configured with
// (backend/internal/testutil/faketypesafe, run as backend/cmd/faketypesafe by scripts/test-backend.sh). By default it
// answers like a cooperative model with a fixed opinion (Noul 0.9, the first Choice option, the top Score level). A
// spec that needs it to misbehave sets a mode, or fixes the answer of one question id; call reset() first (and after)
// so specs stay independent. Nothing in the app calls TypeSafe yet: these helpers are for the features that will.

/** ok = the default; low_confidence = every answer spread evenly; error = HTTP 500; rate_limit = 429 (Retry-After 0);
 *  overloaded = 529; hang = never answers; slow = the normal answer after `delayMs`; missing_answer = the last
 *  question has no answer; wrong_type = the first answer has another type; not_json = a 200 that is not JSON;
 *  too_large = 400 max_tokens_exceeded; unauthorized = 401. */
export type FakeTSMode =
  | 'ok'
  | 'low_confidence'
  | 'error'
  | 'rate_limit'
  | 'overloaded'
  | 'hang'
  | 'slow'
  | 'missing_answer'
  | 'wrong_type'
  | 'not_json'
  | 'too_large'
  | 'unauthorized'

/** One answer in the wire shape of the real API (noul has no confidence; score probabilities are keyed by level). */
export interface FakeTSAnswer {
  type: 'noul' | 'choice' | 'score'
  noul?: number
  choice?: string
  score?: number
  confidence?: number
  probabilities?: Record<string, number>
}

export interface FakeTSCall {
  model: string
  /** the state exactly as sent (JSON text) */
  state: string
  /** the questions in the order sent; a choice's `Options` keep their order */
  questions: { ID: string; Type: string; Instructions: string; Options: string[] | null; Levels: number }[]
}

async function control(path: string, init?: RequestInit) {
  const res = await fetch(`${FAKE_TS_URL}${path}`, init).catch((e: Error) => {
    throw new Error(`fake TypeSafe is not reachable at ${FAKE_TS_URL} (${e.message}); start the test environment: make test-env-up`)
  })
  if (!res.ok) throw new Error(`fake TypeSafe ${path}: ${res.status}`)
  return res
}

export const fakeTypeSafe = {
  /** Forget the calls, the mode and the fixed answers. */
  async reset() {
    await control('/__fake/reset', { method: 'POST' })
  },
  /** Answer the next `times` requests in `mode` (times 0 = until reset). */
  async setMode(mode: FakeTSMode, times = 0, delayMs = 0) {
    await control('/__fake/mode', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ mode, times, delay_ms: delayMs }),
    })
  },
  /** Fix the answer to the question with this id, for every later request until reset. */
  async setAnswer(id: string, answer: FakeTSAnswer) {
    await control('/__fake/answer', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id, answer }),
    })
  },
  async calls(): Promise<{ count: number; calls: FakeTSCall[] }> {
    return (await control('/__fake/calls')).json() as Promise<{ count: number; calls: FakeTSCall[] }>
  },
  /** How many requests the service has had since the last reset. */
  async count(): Promise<number> {
    return (await this.calls()).count
  },
}

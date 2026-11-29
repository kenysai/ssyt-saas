import { execFileSync } from 'node:child_process'
import path from 'node:path'

// The E2E stack of this test slot (TEST_ENV_SLOT, default 0), as scripts/test-slot.sh derives it — the one place the
// ports and folders are computed, so the backend that scripts/test-backend.sh started and the one the specs call
// can never disagree. A slot that would hit the dev stack (:38010, :35173) is refused there, and so here.
// cwd is frontend/ (npm run test:e2e)
const slot: Record<string, string> = Object.fromEntries(
  execFileSync('bash', [path.resolve(process.cwd(), '../scripts/test-slot.sh')], {
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'inherit'],
  })
    .trim()
    .split('\n')
    .map((line) => [line.slice(0, line.indexOf('=')), line.slice(line.indexOf('=') + 1)]),
)

/** The test database of this slot (dgt_saas_test, dgt_saas_test_N): the only database a spec may write to directly. */
export const TEST_DB_NAME = slot.TEST_DB_NAME
/** Vite, started by Playwright: 35273 (slot N: 35273+N). */
export const WEB_PORT = Number(slot.TEST_WEB_PORT)
export const WEB_ORIGIN = `http://localhost:${WEB_PORT}`
/** The test backend: 38110 (slot N: 38110+N), unless E2E_BACKEND_URL says otherwise. */
export const BACKEND_URL = process.env.E2E_BACKEND_URL || `http://localhost:${slot.TEST_BACKEND_PORT}`
/** The fake AI provider the test backend talks to (scripts/test-backend.sh, backend/cmd/fakeai): 38190 (slot N: 38190+N). */
export const FAKE_AI_URL = `http://127.0.0.1:${slot.TEST_FAKE_AI_PORT}`
/** The fake TypeSafe System One service the test backend talks to (backend/cmd/faketypesafe): 38170 (slot N: 38170+N). */
export const FAKE_TS_URL = `http://127.0.0.1:${slot.TEST_FAKE_TS_PORT}`
/** The fake WeCom address book the test backend talks to (backend/cmd/fakewecom): 38160 (slot N: 38160+N). */
export const FAKE_WECOM_URL = `http://127.0.0.1:${slot.TEST_FAKE_WECOM_PORT}`
/** "" for slot 0, "-slot-N" otherwise: appended to every output folder so two slots in one checkout never share one. */
export const OUTPUT_SUFFIX = slot.TEST_OUTPUT_SUFFIX
/** The logged-in admin state written by global-setup. */
export const AUTH_FILE = `e2e/.auth/admin${OUTPUT_SUFFIX}.json`

import { FAKE_WECOM_URL } from './env'

// Control of the fake WeCom address book the test backend is configured with (backend/internal/testutil/fakewecom,
// run as backend/cmd/fakewecom by scripts/test-backend.sh). It starts with one department (id 1) and one member
// (wx-e2e); the write endpoints apply what the backend sends and record it, so a spec can assert both what WeCom
// received and what the next preview then thinks. Call reset() before and after a spec so they stay independent.

export interface FakeWeComMember {
  userid: string
  name: string
  department: number[]
  main_department: number
  mobile?: string
  email?: string
  position?: string
  status: number
}

export interface FakeWeComWrite {
  path: string // /user/create or /user/update
  body: Record<string, unknown>
}

export interface FakeWeComState {
  departments: { id: number; name: string; parentid: number }[]
  members: FakeWeComMember[]
  writes: FakeWeComWrite[]
}

async function control(path: string, init?: RequestInit) {
  const res = await fetch(`${FAKE_WECOM_URL}${path}`, init).catch((e: Error) => {
    throw new Error(`fake WeCom is not reachable at ${FAKE_WECOM_URL} (${e.message}); start the test environment: make test-env-up`)
  })
  if (!res.ok) throw new Error(`fake WeCom ${path}: ${res.status}`)
  return res
}

export const fakeWeCom = {
  /** Back to the starting directory, with no writes recorded. */
  async reset() {
    await control('/__fake/reset', { method: 'POST' })
  },
  /** The directory as it is now, plus every member write the backend sent since the last reset. */
  async state(): Promise<FakeWeComState> {
    return (await control('/__fake/state')).json() as Promise<FakeWeComState>
  },
}

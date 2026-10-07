import fs from 'node:fs'
import path from 'node:path'
import type { FullConfig } from '@playwright/test'

// 1) The test backend must already be running (we do not start it from here).
// 2) Write a logged-in storageState: the same localStorage keys the dev "Mock Login" button sets
//    (access_token = mock-dev-token is accepted as admin by a backend running with APP_ENV=development).
export default async function globalSetup(config: FullConfig) {
  const backend = process.env.E2E_BACKEND_URL || 'http://localhost:38110'
  try {
    const res = await fetch(`${backend}/health`)
    if (!res.ok) throw new Error(`status ${res.status}`)
  } catch (e) {
    throw new Error(
      `E2E test backend is not reachable at ${backend}/health (${(e as Error).message}).\n` +
        `Start the test environment first:  make test-env-up   (scripts/test-db.sh reset && scripts/test-backend.sh up)`,
    )
  }

  const origin = config.projects[0].use.baseURL ?? 'http://localhost:35273'
  const state = {
    cookies: [],
    origins: [
      {
        origin,
        localStorage: [
          { name: 'access_token', value: 'mock-dev-token' },
          { name: 'refresh_token', value: 'mock-refresh-token' },
          { name: 'user', value: JSON.stringify({ user_id: 'dev_user', name: 'Developer', roles: ['admin'] }) },
          { name: 'language', value: 'zh' },
        ],
      },
    ],
  }
  const file = path.resolve(process.cwd(), 'e2e/.auth/admin.json')
  fs.mkdirSync(path.dirname(file), { recursive: true })
  fs.writeFileSync(file, JSON.stringify(state, null, 2))
}

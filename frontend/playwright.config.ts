import { defineConfig, devices } from '@playwright/test'
import { AUTH_FILE, BACKEND_URL, OUTPUT_SUFFIX, WEB_ORIGIN, WEB_PORT } from './e2e/env'

// E2E stack (never the dev ports 35173/38010), for slot 0; TEST_ENV_SLOT=N adds N to both ports (e2e/env.ts):
//   backend  http://localhost:38110  -> `make test-env-up` (scripts/test-backend.sh up, test DB dgt_saas_test)
//   frontend http://localhost:35273  -> started below by Vite, proxying /api to the test backend

export default defineConfig({
  testDir: './e2e',
  testIgnore: process.env.E2E_PREVIEW ? ['**/dev-server-security.spec.ts'] : undefined,
  globalSetup: './e2e/global-setup.ts',
  outputDir: `./test-results${OUTPUT_SUFFIX}`,
  reporter: [['list'], ['html', { open: 'never', outputFolder: `playwright-report${OUTPUT_SUFFIX}` }]],
  // One shared test DB: run serially so specs cannot race on counters (employee numbers, etc.).
  workers: 1,
  fullyParallel: false,
  retries: 0,
  maxFailures: process.env.CI ? 3 : undefined,
  // A whole journey (settings -> phone -> HR screens) now takes ~26s on a busy machine: the animation-aware waits in
  // helpers.ts cost more than MUI's did. Assertions keep their own 7s budget, so a stuck step still fails fast.
  timeout: 60_000,
  expect: { timeout: 7_000 },
  use: {
    baseURL: WEB_ORIGIN,
    storageState: AUTH_FILE,
    locale: 'zh-CN',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } }],
  webServer: {
    command: process.env.E2E_PREVIEW ? 'npx vite preview' : 'npx vite',
    url: WEB_ORIGIN,
    // never reuse: a server already on the test Vite port may proxy to another backend than this slot's
    reuseExistingServer: false,
    timeout: 60_000,
    env: {
      VITE_DEV_PORT: String(WEB_PORT),
      VITE_PROXY_TARGET: BACKEND_URL,
      // two Vite servers in one checkout must not optimize deps into the same folder
      ...(OUTPUT_SUFFIX ? { VITE_CACHE_DIR: `node_modules/.vite${OUTPUT_SUFFIX}` } : {}),
    },
  },
})

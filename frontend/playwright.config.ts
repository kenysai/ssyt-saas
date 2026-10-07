import { defineConfig, devices } from '@playwright/test'

// E2E stack (never the dev ports 35173/38010):
//   backend  http://localhost:38110  -> `make test-env-up` (scripts/test-backend.sh up, test DB dgt_saas_test)
//   frontend http://localhost:35273  -> started below by Vite, proxying /api to the test backend
export const WEB_PORT = 35273
export const BACKEND_URL = process.env.E2E_BACKEND_URL || 'http://localhost:38110'

export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/global-setup.ts',
  outputDir: './test-results',
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'playwright-report' }]],
  // One shared test DB: run serially so specs cannot race on counters (employee numbers, etc.).
  workers: 1,
  fullyParallel: false,
  retries: 0,
  timeout: 30_000,
  expect: { timeout: 7_000 },
  use: {
    baseURL: `http://localhost:${WEB_PORT}`,
    storageState: 'e2e/.auth/admin.json',
    locale: 'zh-CN',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } }],
  webServer: {
    command: 'npx vite',
    url: `http://localhost:${WEB_PORT}`,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
    env: {
      VITE_DEV_PORT: String(WEB_PORT),
      VITE_PROXY_TARGET: BACKEND_URL,
    },
  },
})

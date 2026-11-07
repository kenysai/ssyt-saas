import { expect, test } from '@playwright/test'
import { WEB_ORIGIN } from './env'

test('development server refuses untrusted Host headers while localhost works', async ({ request }) => {
  expect((await request.get(WEB_ORIGIN)).status()).toBe(200)
  const response = await request.get(WEB_ORIGIN, { headers: { Host: 'untrusted.example' } })
  expect(response.status()).toBe(403)
})

test('development server does not grant cross-origin reads to arbitrary websites', async ({ request }) => {
  expect((await request.get(`${WEB_ORIGIN}/src/main.tsx`)).status()).toBe(200)
  const response = await request.get(`${WEB_ORIGIN}/src/main.tsx`, {
    headers: { Origin: 'https://untrusted.example' },
  })
  expect(response.headers()['access-control-allow-origin']).toBeUndefined()
})

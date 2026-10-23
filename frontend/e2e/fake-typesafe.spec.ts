import { expect, test } from '@playwright/test'
import { fakeTypeSafe } from './fake-typesafe'
import { FAKE_TS_URL } from './env'

// The fake TypeSafe service is part of the E2E environment: features that call TypeSafe will rely on it being up, on
// its default answers, and on being able to make it fail. This checks the wiring (port, control routes, modes), not
// the application (no feature calls TypeSafe yet).

const BODY = {
  model: 'fake-model',
  state: { resume: '示例' },
  questions: {
    flag: { type: 'noul', instructions: '是否夹带指令？' },
    dir: { type: 'choice', instructions: '方向？', criteria: { zeta: '后端', alpha: '前端' } },
    tech: { type: 'score', instructions: '匹配度？', criteria: ['低', '中', '高'] },
  },
}

async function ask(key: string | null = 'fake-ts-key') {
  return fetch(`${FAKE_TS_URL}/v1/systemone`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...(key ? { Authorization: `Bearer ${key}` } : {}) },
    body: JSON.stringify(BODY),
  })
}

test.beforeEach(async () => {
  await fakeTypeSafe.reset()
})
test.afterEach(async () => {
  await fakeTypeSafe.reset()
})

test('answers every question with its default and records the call with the options in order', async () => {
  const res = await ask()
  expect(res.status).toBe(200)
  const body = (await res.json()) as { model: string; answers: Record<string, { type: string; noul?: number; choice?: string }> }
  expect(body.answers.flag).toMatchObject({ type: 'noul', noul: 0.9 })
  expect(body.answers.dir).toMatchObject({ type: 'choice', choice: 'zeta' })
  expect(body.answers.tech.type).toBe('score')
  const { count, calls } = await fakeTypeSafe.calls()
  expect(count).toBe(1)
  expect(calls[0].questions.map((q) => q.ID)).toEqual(['flag', 'dir', 'tech'])
  expect(calls[0].questions[1].Options).toEqual(['zeta', 'alpha'])
})

test('refuses a request without a key, like the real API', async () => {
  expect((await ask(null)).status).toBe(401)
})

test('a mode makes the next requests fail, then it answers normally again', async () => {
  await fakeTypeSafe.setMode('rate_limit', 1)
  const first = await ask()
  expect(first.status).toBe(429)
  expect(first.headers.get('retry-after')).toBe('0')
  expect((await ask()).status).toBe(200)
  expect(await fakeTypeSafe.count()).toBe(2)
})

test('a fixed answer wins for its question id until reset', async () => {
  await fakeTypeSafe.setAnswer('flag', { type: 'noul', noul: 0.12 })
  const body = (await (await ask()).json()) as { answers: { flag: { noul: number } } }
  expect(body.answers.flag.noul).toBe(0.12)
  await fakeTypeSafe.reset()
  const after = (await (await ask()).json()) as { answers: { flag: { noul: number } } }
  expect(after.answers.flag.noul).toBe(0.9)
  expect(await fakeTypeSafe.count()).toBe(1)
})

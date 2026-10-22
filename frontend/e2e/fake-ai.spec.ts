import { expect, test } from '@playwright/test'
import { fakeAI } from './fake-ai'
import { FAKE_AI_URL } from './env'

// The fake AI provider is part of the E2E environment: the specs of the resume intake rely on it being up, on its
// default answers, and on being able to make it fail. This checks the wiring (port, control routes, modes), not
// the application.

const CLEAN_SYSTEM = '你是简历清洗大师。输入是 PDF 自动提取的简历原文（含噪声）'

async function ask(system: string, user: string) {
  const res = await fetch(`${FAKE_AI_URL}/chat/completions`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ model: 'fake-model', messages: [{ role: 'system', content: system }, { role: 'user', content: user }] }),
  })
  return res
}

test.beforeEach(async () => {
  await fakeAI.reset()
})
test.afterEach(async () => {
  await fakeAI.reset()
})

test('answers the cleaning master with JSON built from the resume text, and counts the call', async () => {
  const res = await ask(CLEAN_SYSTEM, '# 候选人简历原文（x）\n姓名：测试丁\n手机：138-0000-0004\n\n请按系统要求输出 JSON')
  expect(res.status).toBe(200)
  const body = (await res.json()) as { choices: { message: { content: string } }[] }
  const clean = JSON.parse(body.choices[0].message.content) as { basics: { name: string; phone: string } }
  expect(clean.basics).toMatchObject({ name: '测试丁', phone: '13800000004' })
  expect(await fakeAI.count('clean')).toBe(1)
  expect(await fakeAI.count('analyze')).toBe(0)
})

test('a mode makes the next requests of one step fail, then it answers normally again', async () => {
  await fakeAI.setMode('clean', 'error', 1)
  expect((await ask(CLEAN_SYSTEM, 'x')).status).toBe(500)
  expect((await ask(CLEAN_SYSTEM, 'x')).status).toBe(200)
  expect((await fakeAI.calls()).calls.map((c) => c.kind)).toEqual(['clean', 'clean'])
})

test('reset forgets the calls and the modes', async () => {
  await fakeAI.setMode('clean', 'error')
  await ask(CLEAN_SYSTEM, 'x')
  await fakeAI.reset()
  expect(await fakeAI.count('clean')).toBe(0)
  expect((await ask(CLEAN_SYSTEM, 'x')).status).toBe(200)
})

import { expect, request, test, type Page } from '@playwright/test'
import { fakeAI } from './fake-ai'
import { Api, BACKEND_URL, muiSelect, t, uniq } from './helpers'

interface Exam {
  id: number; status: string; total_score: number | null; ai_recommendation: string | null
  questions: { questions: { id: number; type: string; score: number }[] }
}

const RESUME = '五年后端开发经验，负责过订单系统和支付对账平台的设计与开发，熟悉 Go、PostgreSQL、Redis 与消息队列，做过多次线上故障复盘。'
const REC_HIRE = '推荐进面'
const REC_CAUTION = '谨慎'
const REC_REJECT = '不建议'

// The written exam in the candidate list: the column, the "exam result" filter and the sort by exam score.
// The papers are made the real way (fake AI writes, the candidate hands in through the link with no login, the fake AI
// grades); HR's review then makes the scores and the recommendations differ, the fake AI gives full marks to everyone.
test.describe('written exam in the candidate list', () => {
  let api: Api
  const ids: number[] = []
  const tag = uniq('ExL')
  const name = { high: `${tag}-high`, mid: `${tag}-mid`, low: `${tag}-low`, sent: `${tag}-sent`, none: `${tag}-none` }
  const score: Record<'high' | 'mid' | 'low', number> = { high: 0, mid: 0, low: 0 }

  const examsOf = (id: number) => api.get<Exam[]>(`/api/candidates/${id}/exams`)

  /** A candidate with a sent paper; handedIn = the candidate started it and handed in through the link, no login. */
  async function candidateWithPaper(n: string, handedIn: boolean) {
    const c = await api.createCandidate(n, { resume_text: RESUME })
    ids.push(c.id)
    const gen = await api.raw().post(`/api/candidates/${c.id}/exams/generate`, { data: { single_choice: 2, multiple_choice: 0, short_answer: 1, code: 1 } })
    expect(await gen.text()).toContain('"stage":"saved"')
    const exam = (await examsOf(c.id))[0]
    const { link } = await api.post<{ link: string }>(`/api/candidates/${c.id}/exams/${exam.id}/send`, {})
    if (handedIn) {
      const token = new URL(link, 'http://x').pathname.split('/').pop()!
      const anon = await request.newContext({ baseURL: BACKEND_URL })
      try {
        expect((await anon.post(`/api/exam-link/${token}/start`, { data: {} })).ok()).toBe(true)
        const done = await anon.post(`/api/exam-link/${token}/submit`, { data: { answers: { 1: 'A', 2: 'B', 3: '先拆解订单状态，再设计对账流程。', 4: 'def f(x):\n  return x + 1' }, auto_submitted: false } })
        expect(done.ok()).toBe(true)
      } finally {
        await anon.dispose()
      }
    }
    return { id: c.id, exam }
  }

  async function grade(cand: { id: number; exam: Exam }) {
    const res = await api.raw().post(`/api/candidates/${cand.id}/exams/${cand.exam.id}/grade`, { data: {} })
    expect(await res.text()).toContain('"stage":"saved"')
  }

  /** HR's review: the given question types get 0 and the recommendation is HR's own. */
  async function review(cand: { id: number; exam: Exam }, zeroTypes: string[], recommendation: string) {
    const questions: Record<string, { got: number }> = {}
    for (const q of cand.exam.questions.questions) if (zeroTypes.includes(q.type)) questions[String(q.id)] = { got: 0 }
    await api.put(`/api/candidates/${cand.id}/exams/${cand.exam.id}/review`, { questions, recommendation })
  }

  test.beforeAll(async () => {
    test.setTimeout(120_000)
    api = await Api.create()
    await fakeAI.reset()
    const high = await candidateWithPaper(name.high, true)
    const mid = await candidateWithPaper(name.mid, true)
    const low = await candidateWithPaper(name.low, true)
    await candidateWithPaper(name.sent, false) // sent, never handed in
    ids.push((await api.createCandidate(name.none, { resume_text: RESUME })).id) // no paper at all
    for (const c of [high, mid, low]) await grade(c)
    await review(high, [], REC_HIRE)
    await review(mid, ['short_answer'], REC_CAUTION)
    await review(low, ['short_answer', 'code'], REC_REJECT)
    for (const [k, c] of [['high', high], ['mid', mid], ['low', low]] as const) {
      const [e] = await examsOf(c.id)
      expect(e).toMatchObject({ status: 'graded' })
      score[k] = e.total_score!
    }
    expect(score.high).toBeGreaterThan(score.mid)
    expect(score.mid).toBeGreaterThan(score.low)
  })
  test.afterAll(async () => {
    await fakeAI.reset()
    for (const id of ids) await api.purgeCandidate(id)
    await api.dispose()
  })

  async function search(page: Page) {
    await page.goto('/hr/candidates')
    const box = page.getByPlaceholder(t('recruit.filter.searchKeyword'))
    await box.fill(tag)
    await box.press('Enter')
    await expect(page.getByRole('button', { name: name.none, exact: true })).toBeVisible()
  }
  const rowOf = (page: Page, n: string) => page.getByRole('row').filter({ has: page.getByRole('button', { name: n, exact: true }) })
  const examCell = (page: Page, n: string) => rowOf(page, n).locator('[data-field="exam_score"]')
  /** The candidates of this spec in the order the list shows them. */
  const order = async (page: Page) => (await page.getByRole('button', { name: new RegExp(`^${tag}-`) }).allTextContents())

  async function pickExamFilter(page: Page, option: string) {
    await page.getByRole('button', { name: t('recruit.action.filter') }).click()
    await muiSelect(page, t('recruit.exam.filter')).click()
    await page.getByRole('option', { name: option, exact: true }).click()
    await page.keyboard.press('Escape') // close the popover
  }

  test('the exam column shows the best graded exam with its recommendation, and a dash for no paper or one not graded', async ({ page }) => {
    await search(page)
    await expect(examCell(page, name.high)).toHaveText(`${score.high}${t('recruit.exam.recommendation.推荐进面')}`)
    await expect(examCell(page, name.mid)).toHaveText(`${score.mid}${t('recruit.exam.recommendation.谨慎')}`)
    await expect(examCell(page, name.low)).toHaveText(`${score.low}${t('recruit.exam.recommendation.不建议')}`)
    await expect(examCell(page, name.sent)).toHaveText('-')
    await expect(examCell(page, name.none)).toHaveText('-')
  })

  test('the exam result filter keeps only the matching candidates, "not written" keeps the ones with no graded paper', async ({ page }) => {
    await search(page)
    await expect(page.getByRole('button', { name: new RegExp(`^${tag}-`) })).toHaveCount(5)

    await pickExamFilter(page, t('recruit.exam.recommendation.谨慎'))
    await expect.poll(() => order(page)).toEqual([name.mid])

    await pickExamFilter(page, t('recruit.exam.recommendation.推荐进面'))
    await expect.poll(() => order(page)).toEqual([name.high])

    await pickExamFilter(page, t('recruit.exam.recommendation.不建议'))
    await expect.poll(() => order(page)).toEqual([name.low])

    await pickExamFilter(page, t('recruit.exam.filterNone'))
    await expect.poll(async () => (await order(page)).sort()).toEqual([name.none, name.sent].sort())

    await pickExamFilter(page, t('recruit.exam.filterAll'))
    await expect(page.getByRole('button', { name: new RegExp(`^${tag}-`) })).toHaveCount(5)
  })

  test('sorting by the exam column puts the lowest score first, then the highest, the ones with no graded paper always last', async ({ page }) => {
    await search(page)
    const header = page.getByRole('columnheader', { name: t('recruit.exam.column') })
    await header.click() // ascending: exam_low
    await expect.poll(async () => (await order(page)).slice(0, 3)).toEqual([name.low, name.mid, name.high])
    expect((await order(page)).slice(3).sort()).toEqual([name.none, name.sent].sort())

    await header.click() // descending: exam_high
    await expect.poll(async () => (await order(page)).slice(0, 3)).toEqual([name.high, name.mid, name.low])
    expect((await order(page)).slice(3).sort()).toEqual([name.none, name.sent].sort())
  })
})

import { expect, request, test, type Browser, type Page } from '@playwright/test'
import { expireExamLink, overrunExam } from './db'
import { WEB_ORIGIN } from './env'
import { fakeAI } from './fake-ai'
import { Api, BACKEND_URL, t, toast, uniq } from './helpers'

interface Candidate { id: number; name: string; phone: string }
interface Exam {
  id: number; status: string; display_state: string; total_score: number | null; objective_score: number | null; ai_recommendation: string | null
  answers: Record<string, unknown>; submit_kind: string | null; grader: string | null; has_link: boolean
  grade_result: { total_score: number; recommendation_by: string; per_question: { id: number; got: number; full: number }[]; interview_followups: string[] } | Record<string, never>
  review: { questions?: Record<string, { got: number; comment?: string }> }
  questions: { questions: { id: number; type: string; score: number }[] }
}

const RESUME = '五年后端开发经验，负责过订单系统和支付对账平台的设计与开发，熟悉 Go、PostgreSQL、Redis 与消息队列，做过多次线上故障复盘。'

test.describe('written exam: from the paper to the grading', () => {
  let api: Api
  const candidateIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.beforeEach(async () => { await fakeAI.reset() })
  test.afterEach(async () => { await fakeAI.reset() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id) // the exams go with them
    await api.dispose()
  })

  async function makeCandidate(prefix: string) {
    const c = await api.createCandidate(uniq(prefix), { resume_text: RESUME })
    candidateIds.push(c.id)
    return c as Candidate
  }
  const examsOf = (candidateId: number) => api.get<Exam[]>(`/api/candidates/${candidateId}/exams`)

  async function openDrawer(page: Page, c: Candidate) {
    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(c.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await page.getByRole('button', { name: c.name, exact: true }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: c.name }) })
    await drawer.getByRole('tab', { name: t('recruit.drawer.exam') }).click()
    return drawer
  }
  /** A browser with no login at all: what the candidate has, on a phone-sized screen. */
  async function candidateBrowser(browser: Browser) {
    const context = await browser.newContext({ baseURL: WEB_ORIGIN, locale: 'zh-CN', viewport: { width: 420, height: 900 }, storageState: { cookies: [], origins: [] } })
    return { context, page: await context.newPage() }
  }

  /** A paper made through the API (the fake AI writes it), and its link: the way a spec that is not about making them gets there. */
  async function sentExam(candidateId: number, counts: Record<string, number> = { single_choice: 2, multiple_choice: 0, short_answer: 1, code: 1 }) {
    const res = await api.raw().post(`/api/candidates/${candidateId}/exams/generate`, { data: counts })
    expect(res.ok()).toBe(true)
    expect(await res.text()).toContain('"stage":"saved"')
    const exam = (await examsOf(candidateId))[0]
    const link = await api.post<{ link: string }>(`/api/candidates/${candidateId}/exams/${exam.id}/send`, {})
    return { exam, link: link.link }
  }

  /** An exam handed in through its link (started, answered, submitted): the way a journey that is about the grading gets there. */
  async function handedInExam(candidateId: number) {
    const { exam, link } = await sentExam(candidateId) // a path: /public/exam/<token>
    const token = link.split('/').pop()!
    const anon = await request.newContext({ baseURL: BACKEND_URL })
    try {
      expect((await anon.post(`/api/exam-link/${token}/start`)).ok()).toBe(true)
      const sub = await anon.post(`/api/exam-link/${token}/submit`, { data: { answers: { 1: 'A', 2: 'B', 3: '我会先拆解订单状态，再设计对账流程。', 4: 'def f(x):\n  return x + 1' }, auto_submitted: false } })
      expect(sub.ok()).toBe(true)
    } finally {
      await anon.dispose()
    }
    return exam
  }

  test('HR writes a paper, and the candidate answers it by the link without logging in', async ({ page, browser, context }) => {
    const cand = await makeCandidate('Cand')
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])

    // 1. HR writes a paper: single 2, short 1, code 1 (the fake AI follows the counts)
    const drawer = await openDrawer(page, cand)
    await expect(drawer.getByText(/还没有笔试/)).toBeVisible()
    const form = drawer.getByRole('region', { name: t('recruit.exam.form.title') })
    await form.getByLabel(t('recruit.exam.type.single_choice')).fill('2')
    await form.getByLabel(t('recruit.exam.type.short_answer')).fill('1')
    await form.getByLabel(t('recruit.exam.type.code')).fill('1')
    await form.getByRole('button', { name: t('recruit.exam.form.generate') }).click()
    await expect(toast(page, t('recruit.exam.toast.generated'))).toBeVisible()
    const card = drawer.getByTestId('exam-card')
    await expect(card.getByTestId('exam-state')).toHaveText(t('recruit.exam.state.draft'))
    await expect(card).toContainText(t('recruit.exam.card.summary', { difficulty: '中级', count: 4, score: 100 }))
    expect(await fakeAI.count('exam_generate')).toBe(1)
    const [draft] = await examsOf(cand.id)
    expect(draft).toMatchObject({ status: 'draft', has_link: false })
    expect(draft.questions.questions.map((q) => q.type)).toEqual(['single_choice', 'single_choice', 'short_answer', 'code'])
    expect(draft.questions.questions.reduce((s, q) => s + q.score, 0)).toBe(100)

    // 2. the link: made and shown once; it is the only place the token is ever seen
    await card.getByRole('button', { name: t('recruit.exam.action.makeLink') }).click()
    const linkBox = card.getByTestId('exam-link-box')
    await expect(linkBox).toContainText(t('recruit.exam.card.linkCopied'))
    const url = await linkBox.getByLabel(t('recruit.exam.card.linkLabel')).inputValue()
    expect(url).toContain('/public/exam/')
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(url)
    await expect(card.getByTestId('exam-state')).toHaveText(t('recruit.exam.state.sent'))

    // 3. the candidate: no login, no menu; nothing of the paper is shown before "start"
    const cb = await candidateBrowser(browser)
    try {
      await cb.page.goto(new URL(url).pathname)
      await expect(cb.page.getByText(t('recruit.exam.public.greeting', { name: cand.name }))).toBeVisible()
      expect(new URL(cb.page.url()).pathname).toBe(new URL(url).pathname) // no redirect to the login
      await expect(cb.page.getByRole('navigation')).toHaveCount(0)
      await expect(cb.page.locator('meta[name="referrer"]')).toHaveAttribute('content', 'no-referrer')
      await expect(cb.page.getByText(t('recruit.exam.public.privacyNotice'))).toBeVisible()
      await expect(cb.page.getByTestId('exam-question')).toHaveCount(0)
      expect((await examsOf(cand.id))[0].display_state).toBe('sent') // opening the link started no clock

      // start: the clock starts, the questions come
      await cb.page.getByRole('button', { name: t('recruit.exam.public.start') }).click()
      const questions = cb.page.getByTestId('exam-question')
      await expect(questions).toHaveCount(4)
      await expect(cb.page.getByTestId('exam-countdown')).toBeVisible()
      expect((await examsOf(cand.id))[0].display_state).toBe('in_progress')

      // answer: the first single choice right (A), the second wrong, the short answer, the code (the Tab key writes spaces)
      await questions.nth(0).getByRole('radio', { name: 'A. 选项一' }).check()
      await questions.nth(1).getByRole('radio', { name: 'B. 选项二' }).check()
      await questions.nth(2).getByRole('textbox').fill('我会先拆解订单状态，再设计对账流程，最后讲风险与取舍。')
      const code = questions.nth(3).getByRole('textbox')
      await code.fill('def f(x):')
      await code.press('Enter')
      await code.press('Tab')
      await code.pressSequentially('return x + 1')
      await expect(code).toHaveValue('def f(x):\n  return x + 1')

      // saved by itself: a reload brings every answer back, from the server (the autosave) or from the tab's backup
      await expect.poll(async () => Object.keys((await examsOf(cand.id))[0].answers).length, { timeout: 25_000 }).toBeGreaterThan(0)
      await cb.page.reload()
      await expect(cb.page.getByText(t('recruit.exam.public.resumeNote'))).toBeVisible()
      await cb.page.getByRole('button', { name: t('recruit.exam.public.resume') }).click()
      await expect(questions).toHaveCount(4)
      await expect(questions.nth(0).getByRole('radio', { name: 'A. 选项一' })).toBeChecked()
      await expect(questions.nth(1).getByRole('radio', { name: 'B. 选项二' })).toBeChecked()
      await expect(questions.nth(2).getByRole('textbox')).toHaveValue('我会先拆解订单状态，再设计对账流程，最后讲风险与取舍。')
      await expect(questions.nth(3).getByRole('textbox')).toHaveValue('def f(x):\n  return x + 1')

      // hand in: asked first; the answers go with the hand-in whatever the autosave did
      await cb.page.getByRole('button', { name: t('recruit.exam.public.submit'), exact: true }).click()
      const confirm = cb.page.getByRole('dialog')
      await expect(confirm).toContainText(t('recruit.exam.public.confirmTitle'))
      await confirm.getByRole('button', { name: t('recruit.exam.public.confirmSubmit') }).click()
      await expect(cb.page.getByText(t('recruit.exam.public.submittedText'))).toBeVisible()

      // 4. the link can be used once: the page says "handed in", and the server refuses a second hand-in
      await cb.page.reload()
      await expect(cb.page.getByRole('heading', { name: t('recruit.exam.public.submittedTitle') })).toBeVisible()
      await expect(cb.page.getByTestId('exam-question')).toHaveCount(0)
      const anon = await request.newContext({ baseURL: BACKEND_URL })
      const token = new URL(url).pathname.split('/').pop()!
      const again = await anon.post(`/api/exam-link/${token}/submit`, { data: { answers: { 1: 'B' }, auto_submitted: false } })
      expect(again.status()).toBe(409)
      expect((await again.json()).error.code).toBe('RECRUIT_EXAM_ALREADY_SUBMITTED')
      await anon.dispose()
    } finally {
      await cb.context.close()
    }

    // the server holds what the candidate wrote, the objective score is worked out by code: 1 of 2 choices right
    const [handed] = await examsOf(cand.id)
    expect(handed).toMatchObject({ status: 'submitted', display_state: 'submitted', submit_kind: 'candidate' })
    expect(handed.answers).toMatchObject({ 1: 'A', 2: 'B' })
    expect(handed.objective_score).toBeGreaterThan(0)
  })

  test('HR grades the handed-in paper, adds a follow-up to the interview questions, and reviews a score', async ({ page, browser }) => {
    // a paper handed in through its link, so that this journey starts where the grading does
    const cand = await makeCandidate('Cand')
    await handedInExam(cand.id)
    const drawer = await openDrawer(page, cand)
    const card = drawer.getByTestId('exam-card')

    // 5. HR sees it waiting to be graded, with the objective score
    const [handed] = await examsOf(cand.id)
    await expect(card.getByTestId('exam-state')).toHaveText(t('recruit.exam.state.submitted'))
    await expect(card).toContainText(t('recruit.exam.card.objectiveOnly', { got: handed.objective_score!, full: handed.questions.questions.filter((q) => q.type === 'single_choice').reduce((s, q) => s + q.score, 0) }))

    // 6. grading: the fake AI gives full marks for any answer; the total is added up by code
    await card.getByRole('button', { name: t('recruit.exam.action.grade') }).click()
    await expect(toast(page, t('recruit.exam.toast.graded'))).toBeVisible()
    await expect(card.getByTestId('exam-state')).toHaveText(t('recruit.exam.state.graded'))
    expect(await fakeAI.count('exam_grade')).toBe(1)
    const [graded] = await examsOf(cand.id)
    expect(graded).toMatchObject({ status: 'graded', grader: 'llm' })
    expect(graded.grade_result.total_score).toBe(graded.total_score)
    await expect(card.getByTestId('exam-total')).toHaveText(t('recruit.exam.card.total', { score: graded.total_score! }))
    await expect(card.getByTestId('exam-recommendation')).toBeVisible()
    await expect(card).toContainText(t('recruit.exam.card.bySystem'))

    // 7. the result: signals, follow-ups; a follow-up goes onto the interview questions
    await card.getByRole('button', { name: t('recruit.exam.action.detail') }).click()
    await expect(card.getByTestId('exam-signals')).toContainText(t('recruit.exam.signal.note'))
    await expect(card.getByTestId('exam-detail-question')).toHaveCount(4)
    const followUp = graded.grade_result.interview_followups[0]
    await card.getByRole('button', { name: t('recruit.exam.result.addFollowupAria', { question: followUp }) }).click()
    await expect(toast(page, t('recruit.exam.toast.questionAdded'))).toBeVisible()
    await expect(card.getByRole('button', { name: t('recruit.exam.result.removeFollowupAria', { question: followUp }) })).toBeVisible()

    // ... and the interviewer sees it on the feedback page of an interview
    const interview = await api.post<{ id: number }>(`/api/candidates/${cand.id}/interviews`, { appointment_time: new Date(Date.now() + 86_400_000).toISOString(), interviewer_name: uniq('Iv') })
    const feedback = await api.post<{ link: string }>(`/api/candidates/${cand.id}/interviews/${interview.id}/feedback-token`, {})
    const iv = await candidateBrowser(browser)
    try {
      await iv.page.goto(feedback.link)
      await expect(iv.page.getByText(followUp)).toBeVisible()
      await expect(iv.page.getByText(t('recruit.label.aiQuestionsHint'))).toBeVisible()
    } finally {
      await iv.context.close()
    }

    // 8. HR reviews a score: the written question gets 0, the total falls by what the AI gave, the system suggestion is worked out again
    const written = graded.questions.questions.find((q) => q.type === 'short_answer')!
    const before = graded.total_score!
    const aiGot = graded.grade_result.per_question.find((q) => q.id === written.id)!.got
    await card.getByRole('button', { name: t('recruit.exam.action.review') }).click()
    const dialog = page.getByRole('dialog', { name: t('recruit.exam.review.title') })
    const index = graded.questions.questions.findIndex((q) => q.id === written.id) + 1
    await dialog.getByLabel(t('recruit.exam.review.scoreAria', { n: index })).fill('0')
    await dialog.getByLabel(t('recruit.exam.review.commentAria', { n: index })).fill('答案太笼统')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(dialog.getByTestId('review-saved')).toBeVisible()
    await dialog.getByRole('button', { name: t('common.action.close') }).click()
    await expect(card.getByTestId('exam-total')).toHaveText(t('recruit.exam.card.total', { score: before - aiGot }))
    const [reviewed] = await examsOf(cand.id)
    expect(reviewed.total_score).toBe(before - aiGot)
    expect(reviewed.review.questions?.[String(written.id)]).toMatchObject({ got: 0, comment: '答案太笼统' })
    expect(reviewed.grade_result.per_question.find((q) => q.id === written.id)).toMatchObject({ got: 0 })
  })

  test('a link that does not exist, a link that ran out, and an exam whose time ran out while the candidate was away', async ({ browser }) => {
    const cb = await candidateBrowser(browser)
    try {
      // a link made of nothing
      await cb.page.goto(`/public/exam/${'x'.repeat(43)}`)
      await expect(cb.page.getByRole('heading', { name: t('recruit.exam.public.invalidTitle') })).toBeVisible()
      await expect(cb.page.getByText(t('recruit.exam.public.invalidText'))).toBeVisible()
      await expect(cb.page.getByRole('button', { name: t('recruit.exam.public.start') })).toHaveCount(0)

      // a link that was not started and ran out
      const cand = await makeCandidate('Exp')
      const { exam, link } = await sentExam(cand.id)
      expireExamLink(exam.id)
      await cb.page.goto(link)
      await expect(cb.page.getByRole('heading', { name: t('recruit.exam.public.expiredTitle') })).toBeVisible()
      await expect(cb.page.getByText(t('recruit.exam.public.expiredText'))).toBeVisible()
      await expect(cb.page.getByTestId('exam-question')).toHaveCount(0)
      expect((await examsOf(cand.id))[0].display_state).toBe('expired')

      // a candidate who started, saved and went away past the deadline: the server hands in what was saved
      const cand2 = await makeCandidate('Late')
      const late = await sentExam(cand2.id)
      await cb.page.goto(late.link)
      await cb.page.getByRole('button', { name: t('recruit.exam.public.start') }).click()
      const questions = cb.page.getByTestId('exam-question')
      await expect(questions).toHaveCount(4)
      await questions.nth(0).getByRole('radio', { name: 'A. 选项一' }).check()
      await expect.poll(async () => (await examsOf(cand2.id))[0].answers['1'], { timeout: 25_000 }).toBe('A')
      overrunExam(late.exam.id)
      await cb.page.reload()
      await expect(cb.page.getByRole('heading', { name: t('recruit.exam.public.submittedTitle') })).toBeVisible()
      const [done] = await examsOf(cand2.id)
      expect(done).toMatchObject({ status: 'submitted', submit_kind: 'server_timeout' })
      expect(done.answers).toMatchObject({ 1: 'A' })
    } finally {
      await cb.context.close()
    }
  })

  test('a sent link is shown as such to HR, a new link ends the old one, and withdrawing the exam ends the link', async ({ page, browser, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    const cand = await makeCandidate('Link')
    const first = await sentExam(cand.id)
    const drawer = await openDrawer(page, cand)
    const card = drawer.getByTestId('exam-card')
    await expect(card.getByTestId('exam-state')).toHaveText(t('recruit.exam.state.sent'))
    await expect(card).toContainText(t('recruit.exam.card.newLinkNote'))

    // copying makes a new link: the old one stops working at once
    await card.getByRole('button', { name: t('recruit.exam.action.copyLink') }).click()
    const url = await card.getByTestId('exam-link-box').getByLabel(t('recruit.exam.card.linkLabel')).inputValue()
    expect(new URL(url).pathname).not.toBe(first.link)
    const cb = await candidateBrowser(browser)
    try {
      await cb.page.goto(first.link)
      await expect(cb.page.getByRole('heading', { name: t('recruit.exam.public.invalidTitle') })).toBeVisible()
      await cb.page.goto(new URL(url).pathname)
      await expect(cb.page.getByRole('button', { name: t('recruit.exam.public.start') })).toBeVisible()

      // withdrawing: asked first, then the link is gone
      await card.getByRole('button', { name: t('recruit.exam.action.void') }).click()
      // antd does not hide the rest of the page from the accessibility tree, so name the dialog
      const dialog = page.getByRole('dialog', { name: t('recruit.exam.dialog.voidTitle') })
      await expect(dialog).toContainText(t('recruit.exam.dialog.voidMessage'))
      await dialog.getByRole('button', { name: t('recruit.exam.action.void') }).click()
      await expect(toast(page, t('recruit.exam.toast.voided'))).toBeVisible()
      await expect(drawer.getByTestId('exam-card')).toHaveCount(0)
      expect(await examsOf(cand.id)).toHaveLength(0)
      await cb.page.reload()
      await expect(cb.page.getByRole('heading', { name: t('recruit.exam.public.invalidTitle') })).toBeVisible()
    } finally {
      await cb.context.close()
    }
  })

  test('the fake AI failing leaves no paper and says why', async ({ page }) => {
    const cand = await makeCandidate('Fail')
    await fakeAI.setMode('exam_generate', 'error', 0)
    const drawer = await openDrawer(page, cand)
    await drawer.getByRole('button', { name: t('recruit.exam.form.generate') }).click()
    await expect(drawer.getByTestId('exam-stream').getByRole('alert')).toBeVisible()
    await expect(toast(page, t('recruit.exam.toast.generated'))).toHaveCount(0)
    expect(await examsOf(cand.id)).toHaveLength(0)
    await expect(drawer.getByRole('button', { name: t('recruit.exam.form.generate') })).toBeEnabled()
  })

  test('the written exam settings: the card is on the settings page, and TypeSafe is off until an administrator switches it on after being asked', async ({ page }) => {
    await page.goto('/hr/settings')
    const card = page.getByTestId('exam-settings-card')
    await expect(card.getByRole('heading', { name: t('recruit.exam.settings.title') })).toBeVisible()
    await expect(card.getByLabel(t('recruit.exam.settings.label.exam_token_ttl_days'))).toHaveValue('7')
    await expect(card.getByLabel(t('recruit.exam.settings.label.exam_rec_hire_pct'))).toHaveValue('70')
    const mode = card.getByRole('combobox', { name: t('recruit.exam.settings.label.exam_grader_mode') })
    await expect(mode).toContainText(t('recruit.exam.settings.graderMode.off'))
    await expect.poll(async () => (await api.get<{ values: Record<string, string> }>('/api/recruit/settings')).values.exam_grader_mode).toBe('0')

    await mode.click()
    await page.getByRole('option', { name: t('recruit.exam.settings.graderMode.shadow') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText(t('recruit.exam.settings.shadowTitle'))
    await dialog.getByRole('button', { name: t('common.action.cancel') }).click()
    expect((await api.get<{ values: Record<string, string> }>('/api/recruit/settings')).values.exam_grader_mode).toBe('0') // nothing is on before the yes
  })
})

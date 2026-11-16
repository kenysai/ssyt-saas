import { expect, request, test, type Browser, type Locator, type Page } from '@playwright/test'
import { expireFeedbackLink } from './db'
import { WEB_ORIGIN } from './env'
import { Api, BACKEND_URL, gridRow, pickOption, t, toast, uniq } from './helpers'

interface ApiInterview {
  id: number
  result: string
  round_number: number
  appointment_time: string
  technical_feedback: string
  has_feedback_token: boolean
  feedback_submitted_at: string | null
}
interface ApiCandidate {
  id: number
  name: string
  current_status: string
}
interface ApiToken {
  token: string
  link: string
}

const pad = (n: number) => String(n).padStart(2, '0')
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
const inDays = (n: number, h = 10, m = 0) => {
  const d = new Date()
  d.setDate(d.getDate() + n)
  d.setHours(h, m, 0, 0)
  return d
}

test.describe('recruitment interviews', () => {
  let api: Api
  const candidateIds: number[] = []
  const jobIds: number[] = []
  const teamIds: number[] = []
  const employeeIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id)
    for (const id of jobIds) await api.del(`/api/jobs/${id}`)
    for (const id of teamIds) await api.del(`/api/project-teams/${id}`)
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    await api.dispose()
  })

  /** A candidate on a vacancy of its own, at the given stage. */
  async function candidateAt(status: string, prefix = 'Cand') {
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id)
    jobIds.push(job.id)
    const cand = await api.createCandidate(uniq(prefix), { job_id: job.id })
    candidateIds.push(cand.id)
    if (status !== '待审') await api.post(`/api/candidates/${cand.id}/status`, { status })
    return { cand, job, team }
  }
  const schedule = (candidateId: number, at: Date, interviewer: string) =>
    api.post<ApiInterview>(`/api/candidates/${candidateId}/interviews`, { appointment_time: at.toISOString(), interviewer_name: interviewer })
  const statusOf = async (id: number) => (await api.get<ApiCandidate>(`/api/candidates/${id}`)).current_status
  const interviewsOf = (id: number) => api.get<ApiInterview[]>(`/api/candidates/${id}/interviews`)

  async function openDrawer(page: Page, name: string): Promise<Locator> {
    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await page.getByRole('button', { name, exact: true }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name }) })
    await expect(drawer).toBeVisible()
    return drawer
  }

  test('schedule an interview in the record: the invitation is parsed, the stage moves to interviewing and the timeline says so', async ({ page }) => {
    const { cand } = await candidateAt('待审')
    const emp = await api.createEmployee(uniq('Iv'))
    employeeIds.push(emp.id)
    const interviewer = emp.name
    const day = inDays(9)
    const drawer = await openDrawer(page, cand.name)

    await expect(drawer.getByRole('tab', { name: t('recruit.drawer.interviews') })).toHaveAttribute('aria-selected', 'true')
    await expect(drawer.getByText(t('recruit.message.noInterviews'))).toBeVisible()
    await drawer.getByRole('button', { name: t('recruit.action.scheduleInterview') }).click()
    const form = page.getByRole('dialog', { name: t('recruit.dialog.interviewSchedule', { n: 1 }) })

    // nothing is sent without an interviewer, and the box says so underneath
    await form.getByRole('button', { name: t('common.action.save') }).click()
    await expect(form.getByText(t('recruit.message.interviewerRequired'))).toBeVisible()

    // the pasted invitation fills the link, the platform and the time
    await form.getByRole('textbox', { name: t('recruit.label.meetingInvite') }).fill(`会议主题：技术面试\n时间：${ymd(day)} 14:30\n会议链接：https://meeting.tencent.com/dm/e2e${Date.now().toString(36)}`)
    await form.getByRole('button', { name: t('recruit.action.parseInvite') }).click()
    await expect(form.getByRole('status')).toContainText('已识别：')
    await expect(form.getByText('腾讯会议')).toBeVisible()
    await form.getByLabel(t('recruit.field.interviewer_name')).fill(interviewer)
    await pickOption(page, `${emp.name} (${emp.employee_no})`)
    await form.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.toast.interviewSaved'))).toBeVisible()

    // the card, then the stage and the timeline
    const card = drawer.getByTestId('interview-card')
    await expect(card).toContainText(interviewer)
    await expect(card).toContainText(t('recruit.status.resultPending'))
    await expect(card).toContainText('腾讯会议')
    await expect(drawer.getByText(t('recruit.label.interviewWaiting', { count: 1 }))).toBeVisible()
    await expect.poll(() => statusOf(cand.id)).toBe('面试中')
    const events = drawer.getByTestId('timeline-event')
    await expect(events.filter({ hasText: `第 1 轮面试已安排 · ${ymd(day)} 14:30 · 面试官 ${interviewer}` })).toBeVisible()
    await expect(events.filter({ hasText: t('recruit.audit.statusChange') })).toBeVisible()

    // the time was read as Beijing time
    const [stored] = await interviewsOf(cand.id)
    expect(new Date(stored.appointment_time).getTime()).toBe(new Date(`${ymd(day)}T14:30:00+08:00`).getTime())
  })

  test('record a pass and go straight to an offer: the stage becomes pending offer, and a recorded pass cannot be deleted', async ({ page }) => {
    const { cand } = await candidateAt('待约面')
    const interview = await schedule(cand.id, inDays(1), uniq('Iv'))
    const drawer = await openDrawer(page, cand.name)

    await drawer.getByRole('button', { name: t('recruit.action.recordResult') }).click()
    const form = page.getByRole('dialog', { name: t('recruit.dialog.interviewResult') })
    await expect(form.getByRole('button', { name: t('recruit.status.resultPass'), exact: true })).toHaveAttribute('aria-pressed', 'true')
    await form.getByRole('button', { name: new RegExp(t('recruit.label.advancePendingOffer')) }).click()
    await form.getByLabel(t('recruit.label.feedbackField')).fill('1. 编码题：通过\n2. 系统设计：扎实')
    await form.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.toast.interviewSaved'))).toBeVisible()

    const card = drawer.getByTestId('interview-card')
    await expect(card).toContainText(t('recruit.status.resultPass'))
    await expect(card).toContainText('1. 编码题：通过')
    await expect(card.getByRole('button', { name: t('recruit.action.cancelInterview') })).toHaveCount(0)
    await expect(card.getByRole('button', { name: t('recruit.action.deleteRecord') })).toHaveCount(0)
    await expect.poll(() => statusOf(cand.id)).toBe('待录用')
    await expect(drawer.getByTestId('timeline-event').filter({ hasText: t('recruit.audit.interviewResult') })).toBeVisible()
    const [stored] = await interviewsOf(cand.id)
    expect(stored).toMatchObject({ id: interview.id, result: '通过' })
  })

  test('a waiting interview can be cancelled after a question, and the stage stays interviewing', async ({ page }) => {
    const { cand } = await candidateAt('待约面')
    await schedule(cand.id, inDays(2), uniq('Iv'))
    const drawer = await openDrawer(page, cand.name)
    await drawer.getByRole('button', { name: t('recruit.action.cancelInterview') }).click()
    const confirm = page.getByRole('dialog', { name: t('recruit.dialog.interviewDelete') })
    await expect(confirm.getByText(t('recruit.dialog.interviewDeleteConfirm'))).toBeVisible()
    await confirm.getByRole('button', { name: t('common.action.delete') }).click()
    await expect(toast(page, t('recruit.toast.interviewDeleted'))).toBeVisible()
    await expect(drawer.getByText(t('recruit.message.noInterviews'))).toBeVisible()
    expect(await interviewsOf(cand.id)).toHaveLength(0)
    expect(await statusOf(cand.id)).toBe('面试中') // cancelling moves nobody back
  })

  test('the calendar shows the interview on its day, and the quick entry records the result from there', async ({ page }) => {
    const { cand } = await candidateAt('待审')
    const interview = await schedule(cand.id, inDays(0, 10), uniq('Iv'))

    await page.goto('/hr/calendar')
    await expect(page.getByRole('heading', { name: new RegExp(`^${new Date().getFullYear()} 年`) })).toBeVisible()
    const event = page.getByTestId('calendar-event').filter({ hasText: cand.name })
    await expect(event).toBeVisible()
    await expect(event).toContainText('10:00')
    await expect(event).toContainText(t('recruit.status.resultPending'))

    // the month view has it too
    await page.getByRole('button', { name: t('recruit.label.viewMonth'), exact: true }).click()
    await expect(page.getByTestId('calendar-event').filter({ hasText: cand.name })).toBeVisible()
    await page.getByRole('button', { name: t('recruit.label.viewWeek'), exact: true }).click()

    await event.click()
    const quick = page.getByRole('dialog', { name: t('recruit.dialog.quickEdit', { name: cand.name }) })
    await expect(quick.getByRole('button', { name: t('recruit.status.resultPass'), exact: true })).toHaveAttribute('aria-pressed', 'true') // the usual outcome
    await quick.getByRole('textbox', { name: t('recruit.label.technicalFeedback') }).fill('quick entry from the calendar')
    await quick.getByRole('button', { name: t('recruit.action.recordResult') }).click()
    await expect(toast(page, t('recruit.toast.interviewSaved'))).toBeVisible()
    await expect(quick).toHaveCount(0)

    await expect(page.getByTestId('calendar-event').filter({ hasText: cand.name })).toContainText(t('recruit.status.resultPass'))
    const [stored] = await interviewsOf(cand.id)
    expect(stored).toMatchObject({ id: interview.id, result: '通过', technical_feedback: 'quick entry from the calendar' })
    expect(await statusOf(cand.id)).toBe('面试中') // a pass with the default next step: still interviewing
  })

  test('the quick entry asks for the next step only when the result changes: a waiting interview, or a recorded one switched to another result and back', async ({ page }) => {
    const { cand } = await candidateAt('待审')
    const interview = await schedule(cand.id, inDays(0, 10), uniq('Iv'))
    const nextStep = (quick: Locator) => quick.getByRole('group', { name: t('recruit.field.advance_to') })
    const open = async () => {
      await page.goto('/hr/calendar')
      await page.getByTestId('calendar-event').filter({ hasText: cand.name }).click()
      const quick = page.getByRole('dialog', { name: t('recruit.dialog.quickEdit', { name: cand.name }) })
      await expect(quick).toBeVisible()
      return quick
    }

    // waiting: the pass is pre-selected and the result will change, so the choice is there
    let quick = await open()
    await expect(nextStep(quick)).toBeVisible()
    await expect(quick.getByRole('button', { name: t('recruit.label.quickAdvanceNextRound') })).toBeVisible()
    await quick.getByRole('button', { name: t('recruit.status.resultFail'), exact: true }).click()
    await expect(nextStep(quick)).toHaveCount(0)
    await quick.getByRole('button', { name: t('recruit.status.resultPass'), exact: true }).click()
    await expect(nextStep(quick)).toBeVisible()
    await quick.getByRole('button', { name: t('common.action.cancel') }).click()

    // recorded as a pass: nothing to choose, and the server would not move the candidate again
    await api.put(`/api/candidates/${cand.id}/interviews/${interview.id}`, { result: '通过', technical_feedback: 'recorded before the quick entry opens' })
    quick = await open()
    await expect(quick.getByRole('button', { name: t('recruit.status.resultPass'), exact: true })).toHaveAttribute('aria-pressed', 'true')
    await expect(nextStep(quick)).toHaveCount(0)
    await quick.getByRole('button', { name: t('recruit.status.resultFail'), exact: true }).click()
    await quick.getByRole('button', { name: t('recruit.status.resultPass'), exact: true }).click()
    await expect(nextStep(quick)).toHaveCount(0) // back at the recorded result: still nothing to choose
  })

  test('the full record opens from the quick entry', async ({ page }) => {
    const { cand } = await candidateAt('待约面')
    await schedule(cand.id, inDays(0, 11), uniq('Iv'))
    await page.goto('/hr/calendar')
    await page.getByTestId('calendar-event').filter({ hasText: cand.name }).click()
    await page.getByRole('button', { name: t('recruit.action.fullDetail') }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) })
    await expect(drawer).toBeVisible()
    await expect(drawer.getByTestId('interview-card')).toBeVisible()
  })

  test('the offer tab of somebody in the talent pool turns off sending and says why', async ({ page }) => {
    const { cand } = await candidateAt('待审')
    const [company] = await api.get<{ id: number }[]>('/api/companies')
    await api.post(`/api/candidates/${cand.id}/offers`, { company_id: company.id, position: '后端工程师', salary_value: 18000 }) // a draft: it does not stop the move
    await schedule(cand.id, inDays(0, 12), uniq('Iv')) // a pooled candidate keeps its interviews on the calendar, which is the way to the record
    await api.post(`/api/candidates/${cand.id}/to-pool`, { reason: '暂无合适岗位', direction: '', tags: [], note: '' })

    await page.goto('/hr/calendar')
    await page.getByTestId('calendar-event').filter({ hasText: cand.name }).click()
    await page.getByRole('button', { name: t('recruit.action.fullDetail') }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) })
    await drawer.getByRole('tab', { name: t('recruit.drawer.offer') }).click()
    await expect(drawer.getByText(t('recruit.message.offerPool'))).toBeVisible()
    await expect(drawer.getByRole('button', { name: t('recruit.action.offerCreate') })).toHaveCount(0)
    await expect(drawer.getByTestId('offer-card').getByRole('button', { name: t('recruit.action.offerSendCopy') })).toBeDisabled()
  })

  /** Moves the mouse the way a person drags: down on the card, a little to start, then to the target in steps. */
  async function drag(page: Page, card: Locator, target: Locator) {
    const from = (await card.boundingBox())!
    const to = (await target.boundingBox())!
    await page.mouse.move(from.x + from.width / 2, from.y + 20)
    await page.mouse.down()
    await page.mouse.move(from.x + from.width / 2 + 15, from.y + 35, { steps: 5 })
    await page.mouse.move(to.x + to.width / 2, to.y + 120, { steps: 20 })
    await page.mouse.up()
  }
  const findOnBoard = async (page: Page, name: string) => {
    await page.goto('/hr/kanban')
    await page.getByRole('textbox', { name: t('recruit.filter.searchKeyword') }).fill(name)
    return page.getByTestId('kanban-card').filter({ hasText: name })
  }

  test('drag a card on the board to "to schedule": the stage changes and the record opens on the interviews', async ({ page }) => {
    const { cand } = await candidateAt('待审')
    const card = await findOnBoard(page, cand.name)
    await expect(page.getByRole('region', { name: t('recruit.status.review') }).getByTestId('kanban-card').filter({ hasText: cand.name })).toBeVisible()

    await drag(page, card, page.getByRole('region', { name: t('recruit.status.shortlisted') }))
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) })
    await expect(drawer).toBeVisible()
    await expect(drawer.getByRole('tab', { name: t('recruit.drawer.interviews') })).toHaveAttribute('aria-selected', 'true')
    await expect.poll(() => statusOf(cand.id)).toBe('待约面')
    await drawer.getByRole('button', { name: t('common.action.close') }).click()
    await expect(page.getByRole('region', { name: t('recruit.status.shortlisted') }).getByTestId('kanban-card').filter({ hasText: cand.name })).toBeVisible()
    await expect(page.getByRole('region', { name: t('recruit.status.review') }).getByTestId('kanban-card').filter({ hasText: cand.name })).toHaveCount(0)
  })

  test('a card that could not be moved goes back to its column, with the reason', async ({ page }) => {
    const { cand } = await candidateAt('待审')
    await page.route(`**/api/candidates/${cand.id}/status`, (route) =>
      route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ success: false, error: { code: 'RECRUIT_CANDIDATE_NOT_FOUND', message: 'not found' } }) }),
    )
    const card = await findOnBoard(page, cand.name)
    await drag(page, card, page.getByRole('region', { name: t('recruit.status.pendingOffer') }))
    await expect(toast(page, `${t('recruit.toast.moveFailed')}${t('recruit.message.candidateNotFound')}`)).toBeVisible()
    await expect(page.getByRole('region', { name: t('recruit.status.review') }).getByTestId('kanban-card').filter({ hasText: cand.name })).toBeVisible()
    await expect(page.getByRole('region', { name: t('recruit.status.pendingOffer') }).getByTestId('kanban-card').filter({ hasText: cand.name })).toHaveCount(0)
    expect(await statusOf(cand.id)).toBe('待审')
  })
})

test.describe('the interviewer\'s feedback link', () => {
  let api: Api
  const candidateIds: number[] = []
  const jobIds: number[] = []
  const teamIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id)
    for (const id of jobIds) await api.del(`/api/jobs/${id}`)
    for (const id of teamIds) await api.del(`/api/project-teams/${id}`)
    await api.dispose()
  })

  async function interviewWithLink() {
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id)
    jobIds.push(job.id)
    const cand = await api.createCandidate(uniq('Cand'), { job_id: job.id })
    candidateIds.push(cand.id)
    const interviewer = uniq('Iv')
    const interview = await api.post<ApiInterview>(`/api/candidates/${cand.id}/interviews`, { appointment_time: inDays(1).toISOString(), interviewer_name: interviewer })
    const link = await api.post<ApiToken>(`/api/candidates/${cand.id}/interviews/${interview.id}/feedback-token`, {})
    return { cand, job, team, interview, interviewer, link }
  }

  /** A browser with no login at all: what the interviewer has. */
  async function anonymous(browser: Browser) {
    // (the browser fixture lends every context the stored login of the config unless told otherwise)
    const context = await browser.newContext({ baseURL: WEB_ORIGIN, locale: 'zh-CN', viewport: { width: 420, height: 900 }, storageState: { cookies: [], origins: [] } })
    return { context, page: await context.newPage() }
  }

  test('the interviewer answers through the link without logging in, and HR sees the answer', async ({ browser, page }) => {
    const { cand, job, team, interview, interviewer, link } = await interviewWithLink()
    const anon = await anonymous(browser)
    try {
      await anon.page.goto(link.link)
      await expect(anon.page.getByRole('heading', { name: t('recruit.label.feedbackTitle') })).toBeVisible()
      await expect(anon.page.getByRole('heading', { name: cand.name })).toBeVisible()
      await expect(anon.page.getByText(t('recruit.label.feedbackJob', { job: job.title }))).toBeVisible()
      await expect(anon.page.getByText(team.name)).toBeVisible()
      expect(new URL(anon.page.url()).pathname).toBe(link.link) // no redirect to the login
      await expect(anon.page.locator('meta[name="referrer"]')).toHaveAttribute('content', 'no-referrer')
      // the page holds no menu of the app, and nothing of the candidate beyond the background
      await expect(anon.page.getByRole('navigation')).toHaveCount(0)
      await expect(anon.page.getByText(cand.phone)).toHaveCount(0)

      // a comment that is too short is not sent, and the box says so underneath
      await anon.page.getByRole('textbox', { name: new RegExp(t('recruit.label.commentTitle')) }).fill('太短了')
      await anon.page.getByRole('button', { name: t('recruit.action.submitFeedback') }).click()
      await expect(anon.page.getByText(t('recruit.message.feedbackTooShort'))).toBeVisible()

      // ratings (a second click on a star takes it back), a recommendation, the comment
      const tech = anon.page.getByRole('group', { name: t('recruit.label.ratingTech') })
      await tech.getByRole('button', { name: t('recruit.label.stars', { count: 4 }) }).click()
      await tech.getByRole('button', { name: t('recruit.label.stars', { count: 4 }) }).click()
      await expect(tech.getByText('4/5')).toHaveCount(0)
      await tech.getByRole('button', { name: t('recruit.label.stars', { count: 5 }) }).click()
      await expect(tech.getByText('5/5')).toBeVisible()
      await anon.page.getByRole('button', { name: t('recruit.status.resultPass'), exact: true }).click()
      await anon.page.getByRole('textbox', { name: new RegExp(t('recruit.label.commentTitle')) }).fill('基础扎实，沟通顺畅，建议进入下一轮。')
      await anon.page.getByRole('button', { name: t('recruit.action.submitFeedback') }).click()
      await expect(anon.page.getByText(t('recruit.label.feedbackSubmittedTitle'))).toBeVisible()
      await expect(anon.page.getByText(t('recruit.message.feedbackSubmittedDetail'))).toBeVisible()
      // nothing of the login was ever stored in this browser
      expect(await anon.page.evaluate(() => localStorage.getItem('access_token'))).toBeNull()

      // the link now only says it was answered
      await anon.page.reload()
      await expect(anon.page.getByText(t('recruit.label.feedbackSubmittedTitle'))).toBeVisible()
      await expect(anon.page.getByRole('heading', { name: cand.name })).toHaveCount(0)
    } finally {
      await anon.context.close()
    }

    // the answer is in the record: the comment with the ratings, the interview marked answered, the timeline
    const [stored] = await api.get<ApiInterview[]>(`/api/candidates/${cand.id}/interviews`)
    expect(stored.feedback_submitted_at).not.toBeNull()
    expect(stored.technical_feedback).toBe('【评分】技术 ★★★★★\n【总体建议】通过\n【详细评语】\n基础扎实，沟通顺畅，建议进入下一轮。')
    expect(stored.result).toBe('待面试') // the interviewer's answer decides nothing by itself
    expect(await api.get<ApiCandidate>(`/api/candidates/${cand.id}`)).toMatchObject({ current_status: '面试中' })

    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(cand.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await page.getByRole('button', { name: cand.name, exact: true }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) })
    const card = drawer.getByTestId('interview-card')
    await expect(card.getByText(t('recruit.label.feedbackSubmitted'))).toBeVisible()
    await expect(card).toContainText('【详细评语】')
    await expect(card.getByRole('button', { name: t('recruit.action.regenerate') })).toHaveCount(0) // nothing to regenerate once answered
    await expect(drawer.getByTestId('timeline-event').filter({ hasText: t('recruit.audit.interviewerFeedback') })).toContainText(`第 ${stored.round_number} 轮 · ${interviewer} · 已通过反馈链接提交评价（建议：通过）`)
    expect(interview.id).toBe(stored.id)
  })

  test('a link that ran out says so, and HR regenerates it: the new link works and the old one no longer does', async ({ browser, page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    const { cand, interview, link } = await interviewWithLink()
    expireFeedbackLink(interview.id)

    const anon = await anonymous(browser)
    try {
      await anon.page.goto(link.link)
      await expect(anon.page.getByText(t('recruit.label.feedbackExpiredTitle'))).toBeVisible()
      await expect(anon.page.getByText(t('recruit.message.feedbackExpiredDetail'))).toBeVisible()
      await expect(anon.page.getByRole('button', { name: t('recruit.action.submitFeedback') })).toHaveCount(0)

      // HR: the card says the link expired; regenerate puts the message with the new link on the clipboard
      await page.goto('/hr/candidates')
      await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(cand.name)
      await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
      await page.getByRole('button', { name: cand.name, exact: true }).click()
      const card = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) }).getByTestId('interview-card')
      await expect(card.getByText(t('recruit.label.feedbackExpired'))).toBeVisible()
      await card.getByRole('button', { name: t('recruit.action.regenerate') }).click()
      await expect(card.getByText(t('recruit.label.feedbackWaiting'))).toBeVisible()
      const message = await page.evaluate(() => navigator.clipboard.readText())
      const fresh = message.match(/https?:\/\/\S+\/public\/interview-feedback\/[A-Za-z0-9_-]{43}/)?.[0]
      expect(fresh, 'the copied message carries the new link').toBeTruthy()
      expect(message).toContain(`对候选人 【${cand.name}-`)
      expect(fresh).not.toContain(link.token)

      // the new link opens the form; the old one is not a link any more
      await anon.page.goto(new URL(fresh!).pathname)
      await expect(anon.page.getByRole('heading', { name: cand.name })).toBeVisible()
      await anon.page.goto(link.link)
      await expect(anon.page.getByText(t('recruit.label.feedbackInvalidTitle'))).toBeVisible()
    } finally {
      await anon.context.close()
    }
  })

  test('an address that is not a link says so, and the page holds nothing of any candidate', async ({ browser }) => {
    const anon = await anonymous(browser)
    try {
      await anon.page.goto(`/public/interview-feedback/${'x'.repeat(43)}`)
      await expect(anon.page.getByText(t('recruit.label.feedbackInvalidTitle'))).toBeVisible()
      await expect(anon.page.getByText(t('recruit.message.feedbackInvalidDetail'))).toBeVisible()
      await anon.page.goto('/public/interview-feedback/short')
      await expect(anon.page.getByText(t('recruit.label.feedbackInvalidTitle'))).toBeVisible()
    } finally {
      await anon.context.close()
    }
  })
})

// A server that is an older build, or fails: the interview screens say so inside the layout, with a way to try again,
// and never show a white screen or an empty calendar for what is a failure.
test.describe('interview screens against a server that does not answer as they expect', () => {
  const notFound = (route: { fulfill: (o: object) => Promise<void> }) => route.fulfill({ status: 404, contentType: 'text/plain', body: '404 page not found' })

  test('the calendar says it could not load, and the menu still works', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    await page.route('**/api/interviews/range**', notFound)
    await page.goto('/hr/calendar')
    await expect(page.getByText(t('recruit.message.loadFailed'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('recruit.action.retry') })).toBeVisible()
    await expect(page.getByTestId('calendar-event')).toHaveCount(0)
    await page.getByRole('button', { name: t('nav.hrKanban') }).click()
    await expect(page).toHaveURL(/\/hr\/kanban$/)
    expect(errors).toEqual([])
  })

  test('the board says it could not load when the list is not a page', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    await page.route(/\/api\/candidates\?/, (route) => route.fulfill({ json: { success: true, data: [] } }))
    await page.goto('/hr/kanban')
    await expect(page.getByText(t('recruit.message.loadFailed'))).toBeVisible()
    await expect(page.getByRole('region', { name: t('recruit.status.review') })).toHaveCount(0)
    expect(errors).toEqual([])
  })

  test('the interviews tab of a record says it could not load while the other tabs work', async ({ page }) => {
    const api = await Api.create()
    const cand = await api.createCandidate(uniq('Cand'))
    try {
      await page.route(/\/api\/candidates\/\d+\/interviews$/, notFound)
      await page.goto('/hr/candidates')
      await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(cand.name)
      await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
      await page.getByRole('button', { name: cand.name, exact: true }).click()
      const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) })
      await expect(drawer.getByText(t('recruit.message.loadFailed'))).toBeVisible()
      await expect(drawer.getByText(t('recruit.message.noInterviews'))).toHaveCount(0)
      await drawer.getByRole('tab', { name: t('recruit.drawer.resume') }).click()
      await expect(drawer.getByText('resume text')).toBeVisible()
    } finally {
      await api.purgeCandidate(cand.id)
      await api.dispose()
    }
  })

  test('the interviewer\'s page says it could not load, and not that the link is invalid, when the server fails', async ({ browser }) => {
    const context = await browser.newContext({ baseURL: WEB_ORIGIN, locale: 'zh-CN', storageState: { cookies: [], origins: [] } })
    try {
      const page = await context.newPage()
      await page.route('**/api/interview-feedback/**', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: { code: 'INTERNAL_ERROR', message: 'boom' } }) }))
      await page.goto(`/public/interview-feedback/${'y'.repeat(43)}`)
      await expect(page.getByRole('button', { name: t('recruit.action.retry') })).toBeVisible()
      await expect(page.getByText(t('recruit.label.feedbackInvalidTitle'))).toHaveCount(0)
    } finally {
      await context.close()
    }
  })
})

// 招聘是团队工作：持有 recruit:view 的人（这里就是系统 HR 角色）看同一份面试日历、同一块看板、同一个候选人列表，
// 不按"谁录入"划分（000224）。
const HR_TOKEN = 'mock-dev-token:hr'
test.describe('interviews and candidates are shared by every recruiter', () => {
  test.use({
    storageState: {
      cookies: [],
      origins: [
        {
          origin: WEB_ORIGIN,
          localStorage: [
            { name: 'access_token', value: HR_TOKEN },
            { name: 'refresh_token', value: 'mock-refresh-token' },
            { name: 'user', value: JSON.stringify({ user_id: 'mock_hr', name: 'Mock HR', roles: ['hr'] }) },
            { name: 'language', value: 'zh' },
          ],
        },
      ],
    },
  })

  let admin: Api
  let hr: Api
  const ids: number[] = []
  test.beforeAll(async () => {
    admin = await Api.create()
    hr = new Api(await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: `Bearer ${HR_TOKEN}` } }))
  })
  test.afterAll(async () => {
    for (const id of ids) await admin.purgeCandidate(id)
    await admin.dispose()
    await hr.dispose()
  })

  test('HR sees the administrator\'s interview on the calendar, their card on the board and their row in the list', async ({ page }) => {
    const mine = await hr.createCandidate(uniq('Mine'))
    const theirs = await admin.createCandidate(uniq('Theirs'))
    ids.push(mine.id, theirs.id)
    for (const [who, cand] of [[hr, mine], [admin, theirs]] as const) {
      await who.post(`/api/candidates/${cand.id}/interviews`, { appointment_time: inDays(0, 10).toISOString(), interviewer_name: 'Iv' })
    }

    await page.goto('/hr/calendar')
    await expect(page.getByTestId('calendar-event').filter({ hasText: mine.name })).toBeVisible()
    await expect(page.getByTestId('calendar-event').filter({ hasText: theirs.name })).toBeVisible()

    await page.goto('/hr/kanban')
    await page.getByRole('textbox', { name: t('recruit.filter.searchKeyword') }).fill('E2E')
    await expect(page.getByTestId('kanban-card').filter({ hasText: mine.name })).toBeVisible()
    await expect(page.getByTestId('kanban-card').filter({ hasText: theirs.name })).toBeVisible()

    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(theirs.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await expect(gridRow(page, theirs.name)).toBeVisible()
  })
})

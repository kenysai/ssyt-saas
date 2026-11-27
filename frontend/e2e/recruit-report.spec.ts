import { expect, request, test, type Browser, type BrowserContext } from '@playwright/test'
import fs from 'node:fs'
import { runOnTestDb } from './db'
import { WEB_ORIGIN } from './env'
import { fakeAI } from './fake-ai'
import { Api, BACKEND_URL, selectControl, pickOption, t, uniq } from './helpers'

// The recruitment dashboard and reports (/hr/overview). Every figure the screens show is checked against fixtures the
// spec creates through the API. The numbers are exact only for a user whose scope is "own": nobody else enters
// candidates as that user, so what it sees is what this spec made. The administrator sees everybody's, so for it the
// spec checks the things that do not depend on the rest of the database (its own team's row, the tabs, the insight).

const stamp = Date.now().toString(36)
const ownCode = `e2erepown${stamp}`
const viewCode = `e2erepview${stamp}`

const inDays = (n: number, h = 10) => {
  const d = new Date()
  d.setDate(d.getDate() + n)
  d.setHours(h, 0, 0, 0)
  return d.toISOString()
}

/** A browser that is logged in as the mock user holding just this role. */
async function asRole(browser: Browser, code: string): Promise<BrowserContext> {
  return browser.newContext({
    baseURL: WEB_ORIGIN,
    locale: 'zh-CN',
    storageState: {
      cookies: [],
      origins: [{
        origin: WEB_ORIGIN,
        localStorage: [
          { name: 'access_token', value: `mock-dev-token:${code}` },
          { name: 'refresh_token', value: 'mock-refresh-token' },
          { name: 'user', value: JSON.stringify({ user_id: `mock_${code}`, name: `Mock ${code}`, roles: [code] }) },
          { name: 'language', value: 'zh' },
        ],
      }],
    },
  })
}

test.describe('recruitment report', () => {
  let admin: Api
  let own: Api
  const roleIds: number[] = []
  const candidateIds: number[] = []
  const employeeIds: number[] = []
  const jobIds: number[] = []
  const teamIds: number[] = []
  let teamName = ''
  let names: { review: string; interviewing: string; onboarded: string; offer: string }

  test.beforeAll(async () => {
    admin = await Api.create()
    const mkRole = async (code: string, scope: string, perms: string[]) => {
      const role = await admin.post<{ id: number }>('/api/roles', { code, name: code, menu_codes: ['menu:hr'], data_scope: 'all', recruit_data_scope: scope })
      roleIds.push(role.id)
      await admin.put(`/api/roles/${role.id}/permissions`, { permission_codes: perms })
    }
    await mkRole(ownCode, 'own', ['recruit:view', 'recruit:edit', 'recruit:report'])
    await mkRole(viewCode, 'all', ['recruit:view'])
    own = new Api(await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: `Bearer mock-dev-token:${ownCode}` } }))

    // one team and job; four candidates entered by the own-scope user: one in review, one with an interview still to come,
    // one hired, one at the offer stage (the last two have an interview too)
    const team = await admin.createTeam(uniq('RepTeam'))
    teamIds.push(team.id)
    teamName = team.name
    const job = await admin.createJob(uniq('RepJob'), team.id, { headcount: 3 })
    jobIds.push(job.id)
    const mk = async (prefix: string) => {
      const c = await own.createCandidate(uniq(prefix), { job_id: job.id })
      candidateIds.push(c.id)
      return c
    }
    const review = await mk('RepReview')
    const interviewing = await mk('RepIv')
    const onboarded = await mk('RepHired')
    const offer = await mk('RepOffer')
    for (const c of [interviewing, onboarded, offer]) {
      await own.post(`/api/candidates/${c.id}/interviews`, { appointment_time: inDays(3), interviewer_name: uniq('Iv') })
    }
    // The hired one goes the real way: an accepted offer is the only route into 待入职, and the employee record the
    // only one into 已入职 (the API refuses both by hand). The offer is issued by the admin: the own-scope role has
    // no recruit:offer.
    const companies = await admin.companies()
    const company = companies.find((c) => c.is_wecom_synced) ?? companies[0]
    const offerOfHired = await admin.post<{ id: number }>(`/api/candidates/${onboarded.id}/offers`, {
      company_id: company.id, position: '后端工程师', salary_value: 18000, onboard_date: inDays(3).slice(0, 10),
    })
    for (const action of ['send', 'accept']) {
      await admin.post(`/api/candidates/${onboarded.id}/offers/${offerOfHired.id}/${action}`, {})
    }
    const emp = await admin.post<{ employee: { id: number } }>(`/api/candidates/${onboarded.id}/create-employee`, {
      name: onboarded.name, company_id: company.id, confirm_duplicates: true, mark_onboarded: true,
    })
    employeeIds.push(emp.employee.id)
    await own.post(`/api/candidates/${offer.id}/status`, { status: '待录用' })
    names = { review: review.name, interviewing: interviewing.name, onboarded: onboarded.name, offer: offer.name }
  })

  test.afterAll(async () => {
    for (const id of candidateIds) await admin.purgeCandidate(id)
    for (const id of employeeIds) await admin.del(`/api/employees/${id}`)
    for (const id of jobIds) await admin.del(`/api/jobs/${id}`)
    for (const id of teamIds) await admin.del(`/api/project-teams/${id}`)
    for (const id of roleIds) await admin.del(`/api/roles/${id}`)
    await own.dispose()
    await admin.dispose()
  })

  test('shows the dashboard of a user whose scope is "own" with exactly the figures of its own candidates', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview')

    const kpi = (id: string, label: string, value: string) => async () => {
      const card = page.getByTestId(id)
      await expect(card.getByText(label, { exact: true })).toBeVisible()
      await expect(card.getByText(value, { exact: true }).first()).toBeVisible()
    }
    await kpi('kpi-recent-resumes', t('recruitReport.kpi.recentResumes'), '4')()
    await kpi('kpi-pending-slots', t('recruitReport.kpi.pendingSlots'), '3')()
    await kpi('kpi-interviewing', t('recruitReport.kpi.interviewing'), '1')()
    await kpi('kpi-onboarded', t('recruitReport.kpi.totalOnboarded'), '1')()
    await kpi('kpi-offers-awaiting', t('recruitReport.kpi.offersAwaiting'), '0')()

    // the funnel: 4 entered, 3 had an interview, 2 got to the offer, 1 was hired; each level says what was lost on the way
    await expect(page.getByText(t('recruitReport.funnel.share', { count: 4, rate: '100.0' }))).toBeVisible()
    await expect(page.getByText(t('recruitReport.funnel.share', { count: 3, rate: '75.0' }))).toBeVisible()
    await expect(page.getByText(t('recruitReport.funnel.share', { count: 2, rate: '50.0' }))).toBeVisible()
    await expect(page.getByText(t('recruitReport.funnel.share', { count: 1, rate: '25.0' }))).toBeVisible()
    await expect(page.getByText(t('recruitReport.funnel.lost', { count: 1, label: t('recruitReport.funnel.lossLabel_interview'), pct: '25.0' }))).toBeVisible()
    await expect(page.getByText(t('recruitReport.funnel.lost', { count: 1, label: t('recruitReport.funnel.lossLabel_offer'), pct: '33.3' }))).toBeVisible()
    await expect(page.getByText(t('recruitReport.funnel.lost', { count: 1, label: t('recruitReport.funnel.lossLabel_onboarded'), pct: '50.0' }))).toBeVisible()

    // the team's row: 4 candidates, 1 hired, 25.0%
    const row = page.getByTestId('team-performance').getByRole('row').filter({ hasText: teamName })
    await expect(row.locator('[data-field="total"]')).toHaveText('4')
    await expect(row.locator('[data-field="onboarded"]')).toHaveText('1')
    await expect(row.locator('[data-field="rate_pct"]')).toHaveText('25.0%')
    // the status of the candidates: one in review, one interviewing, one at the offer, one hired. Each row reads its
    // count and then the share of the four that count is.
    await expect(page.getByTestId('status-distribution')).toHaveText(
      '待审125%待约面00%面试中125%待录用125%待入职00%已入职125%淘汰00%',
    )

    // the efficiency tab is for who holds recruit:report-hr
    await expect(page.getByRole('tab', { name: t('recruitReport.tab.team') })).toHaveCount(0)
    await ctx.close()
  })

  test('opens the people behind a funnel figure: who got to a level, and who was lost on the way to it', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview')

    await page.getByRole('button', { name: t('recruitReport.funnel.lost', { count: 1, label: t('recruitReport.funnel.lossLabel_interview'), pct: '25.0' }) }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(names.review)).toBeVisible() // the one never interviewed
    await expect(dialog.getByText(names.onboarded)).toHaveCount(0)
    await dialog.getByRole('button', { name: t('common.action.close') }).first().click()
    await expect(dialog).toHaveCount(0)

    await page.getByRole('button', { name: t('recruitReport.funnel.reached', { count: 3 }) }).click()
    await expect(dialog.getByText(names.interviewing)).toBeVisible()
    await expect(dialog.getByText(names.onboarded)).toBeVisible()
    await expect(dialog.getByText(names.offer)).toBeVisible()
    await expect(dialog.getByText(names.review)).toHaveCount(0)
    await expect(dialog.getByText(t('recruitReport.dialog.listHint', { total: 3 }))).toBeVisible()

    // a name opens the record of the person
    await dialog.getByRole('button', { name: names.offer }).click()
    await expect(page.getByRole('dialog', { name: t('recruit.drawer.title', { name: names.offer }) })).toBeVisible()
    await ctx.close()
  })

  test('the dates limit the funnel and the teams, not the figures above them, and a wrong range is refused before it is asked', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview')
    await expect(page.getByTestId('team-performance').getByText(teamName)).toBeVisible()

    await page.getByLabel(t('recruitReport.filter.dateFrom')).fill('2020-01-01')
    await page.getByLabel(t('recruitReport.filter.dateTo')).fill('2020-01-31')
    await expect(page.getByText(t('recruitReport.message.rangeOnlyFunnel'))).toBeVisible()
    await expect(page.getByTestId('team-performance').getByText(teamName)).toHaveCount(0)
    await expect(page.getByTestId('funnel-bars')).toHaveCount(0)
    await expect(page.getByText(t('recruitReport.empty.funnel'), { exact: true }).first()).toBeVisible()
    await expect(page.getByTestId('kpi-recent-resumes').getByText('4', { exact: true })).toBeVisible()

    await page.getByLabel(t('recruitReport.filter.dateTo')).fill('2019-12-31')
    await expect(page.getByText(t('recruitReport.message.range_order'))).toBeVisible()
    await page.getByRole('button', { name: t('recruitReport.action.clearRange') }).click()
    await expect(page.getByTestId('team-performance').getByText(teamName)).toBeVisible()
    await ctx.close()
  })

  test('the daily report lists the four new resumes and none of the interviews, which are in three days', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview?tab=daily')
    await expect(page.getByTestId('kpi-new-resumes').getByText('4', { exact: true })).toBeVisible()
    const list = page.getByTestId('list-new-resumes')
    for (const n of Object.values(names)) await expect(list.getByText(n)).toBeVisible()
    await expect(page.getByTestId('list-pending')).toContainText(t('recruitReport.empty.dayPending'))
    await ctx.close()
  })

  test('the weekly report counts the same people, and any day of a week names that week', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview?tab=weekly')
    await expect(page.getByText(t('recruitReport.label.weekNew')).locator('strong')).toHaveText(t('recruitReport.label.copies', { count: 4 }))
    await expect(page.getByText(t('recruitReport.funnel.share', { count: 3, rate: '75.0' }))).toBeVisible()
    await expect(page.getByTestId('trend-bars')).toBeVisible()
    await page.getByLabel(t('recruitReport.filter.weekOf')).fill('2020-06-10')
    await expect(page.getByText('2020-06-08 → 2020-06-14', { exact: true })).toBeVisible()
    await expect(page.getByText(t('recruitReport.label.weekNew')).locator('strong')).toHaveText(t('recruitReport.label.copies', { count: 0 }))
    await ctx.close()
  })

  test('the monthly report counts the same people and the one who was hired', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview?tab=monthly')
    await expect(page.getByTestId('kpi-month-new').getByText('4', { exact: true })).toBeVisible()
    await expect(page.getByTestId('kpi-month-onboarded').getByText('1', { exact: true })).toBeVisible()
    await expect(page.getByTestId('cycle-by-job')).toContainText('1.0')
    await ctx.close()
  })

  test('the analysis tab answers block by block, and a window of more than a year is refused', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview?tab=analysis')

    // the sources: the four resumes have no source filled in, and one of them was hired
    const sources = page.getByTestId('source-rows')
    const unfilled = sources.getByRole('row').filter({ hasText: t('recruitReport.label.sourceUnfilled') })
    await expect(unfilled.locator('[data-field="intake"]')).toHaveText('4')
    await expect(unfilled.locator('[data-field="onboarded"]')).toHaveText('1')

    // the jobs, narrowed to the team of the spec: its one job with the people in hand and no reason to look at it
    const jobs = page.getByTestId('block-jobs')
    await selectControl(jobs, t('recruitReport.filter.team')).click()
    await pickOption(page, teamName)
    const job = jobs.getByTestId('job-rows').getByRole('row').filter({ hasText: 'E2ERepJob' })
    await expect(job).toHaveCount(1)
    await expect(job.locator('[data-field="headcount"]')).toHaveText('3')
    await expect(job.locator('[data-field="status_counts"]')).toContainText(`${t('recruit.status.review')} 1`)

    // grouping one block changes that block only
    const block = page.getByTestId('block-time-to-hire')
    await selectControl(block, t('recruitReport.filter.groupBy')).click()
    await pickOption(page, t('recruitReport.filter.group_job'))
    await expect(block.getByTestId('groups-table')).toBeVisible()
    await expect(page.getByTestId('block-interviews').getByTestId('interview-groups')).toBeVisible()

    await page.getByLabel(t('recruitReport.filter.dateFrom')).fill('2018-01-01')
    await expect(page.getByText(t('recruitReport.message.range_tooLong'))).toBeVisible()
    await ctx.close()
  })

  test('downloads the overview as a CSV with the figures of the user', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview')
    await expect(page.getByTestId('team-performance').getByText(teamName)).toBeVisible()
    await selectControl(page, t('report.layout.format')).click()
    await pickOption(page, 'CSV')
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: t('report.layout.export'), exact: true }).click()])
    expect(download.suggestedFilename()).toMatch(/^recruit-overview-\d{8}\.csv$/)
    const text = fs.readFileSync(await download.path(), 'utf8')
    // only the figures of this user's four candidates, not the administrator's
    const lines = text.split(/\r?\n/)
    expect(lines).toContain('指标,近 30 天入库简历,4,')
    expect(lines).toContain('指标,累计入职,1,')
    expect(lines).toContain('漏斗,简历入库,4,100')
    expect(lines).toContain('漏斗,进入面试,3,75')
    expect(lines).toContain('漏斗,待录用,2,50')
    expect(lines).toContain('漏斗,成功入职,1,25')
    await ctx.close()
  })

  test('says that the AI insight is for accounts that see all the data, to a user whose scope is "own"', async ({ browser }) => {
    const ctx = await asRole(browser, ownCode)
    const page = await ctx.newPage()
    await page.goto('/hr/overview?tab=weekly')
    await expect(page.getByTestId('insight-banner').getByText(t('recruitReport.insight.restricted'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('recruitReport.insight.generate') })).toHaveCount(0)
    await ctx.close()
  })

  test('a user without recruit:report is told so, and has no entry in the menu', async ({ browser }) => {
    const ctx = await asRole(browser, viewCode)
    const page = await ctx.newPage()
    await page.goto('/hr/candidates')
    await expect(page.getByRole('button', { name: t('nav.hrCandidates') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.hrOverview') })).toHaveCount(0)
    await page.goto('/hr/overview')
    await expect(page.getByText(t('common.error.noAccess'))).toBeVisible()
    await expect(page.getByRole('tab')).toHaveCount(0)
    await ctx.close()
  })

  test('the administrator sees every tab and the entry in the menu, and the report of the team of the spec', async ({ page }) => {
    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('nav.hrOverview') }).click()
    await expect(page).toHaveURL(/\/hr\/overview$/)
    for (const tab of ['overview', 'team', 'daily', 'weekly', 'monthly', 'analysis']) {
      await expect(page.getByRole('tab', { name: t(`recruitReport.tab.${tab}`) })).toBeVisible()
    }
    await expect(page.getByTestId('team-performance').getByRole('row').filter({ hasText: teamName }).locator('[data-field="total"]')).toHaveText('4')

    // the efficiency tab lists the recruiters, among them the user of the spec with what it entered (window: all time)
    await page.getByRole('tab', { name: t('recruitReport.tab.team') }).click()
    await page.getByRole('button', { name: t('recruitReport.filter.windowAll') }).click()
    const hr = page.getByRole('row').filter({ hasText: `Mock · ${ownCode}` })
    await expect(hr.locator('[data-field="new_resumes"]')).toHaveText('4')
    await expect(hr.locator('[data-field="onboarded"]')).toHaveText('1')
    await expect(hr.locator('[data-field="interviews_scheduled"]')).toHaveText('3')
    // a recruiter who has had no interview result has no pass rate: a dash, not 0%
    await expect(hr.locator('[data-field="interview_pass_rate_pct"]')).toHaveText('—')
  })
})

test.describe('recruitment report AI insight', () => {
  test.beforeEach(async () => {
    await fakeAI.reset()
    runOnTestDb('DELETE FROM recruit_report_insight_locks; DELETE FROM recruit_report_insights')
  })
  test.afterEach(async () => {
    await fakeAI.reset()
    runOnTestDb('DELETE FROM recruit_report_insight_locks; DELETE FROM recruit_report_insights')
  })

  test('writes the insight of the week as it comes, keeps a version for every time it is generated, and lists them', async ({ page }) => {
    await page.goto('/hr/overview?tab=weekly')
    const banner = page.getByTestId('insight-banner')
    await expect(banner.getByText(t('recruitReport.insight.idle', { span: t('recruitReport.insight.span_weekly') }))).toBeVisible()
    await expect(banner.getByRole('button', { name: t('recruitReport.insight.history') })).toBeDisabled()

    await banner.getByRole('button', { name: t('recruitReport.insight.generate') }).click()
    await expect(banner.getByTestId('insight-text')).toContainText('本期招聘整体平稳')
    await expect(banner.getByText(t('recruitReport.insight.sourceAi'))).toBeVisible()
    await expect(banner.getByText(t('recruitReport.insight.version', { version: 1 }), { exact: true })).toBeVisible()
    expect(await fakeAI.count('report')).toBe(1)

    // generating again at once is refused (a cool-down of a minute); the text of the first stays
    await banner.getByRole('button', { name: t('recruitReport.insight.regenerate') }).click()
    await expect(banner.getByText(t('errors.REPORT_RECRUIT_INSIGHT_COOLDOWN'))).toBeVisible()
    expect(await fakeAI.count('report')).toBe(1)

    // after the minute: a second version, and both are in the history, the new one current
    runOnTestDb("UPDATE recruit_report_insights SET generated_at = now() - interval '5 minutes'")
    await banner.getByRole('button', { name: t('recruitReport.action.retry') }).click()
    await expect(banner.getByText(t('recruitReport.insight.version', { version: 2 }), { exact: true })).toBeVisible()
    expect(await fakeAI.count('report')).toBe(2)
    await banner.getByRole('button', { name: t('recruitReport.insight.history') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('button', { name: t('recruitReport.insight.version', { version: 2 }) })).toContainText(t('recruitReport.insight.current'))
    await expect(dialog.getByRole('button', { name: t('recruitReport.insight.version', { version: 1 }) })).toBeVisible()
    await dialog.getByRole('button', { name: t('recruitReport.insight.version', { version: 1 }) }).click()
    await expect(dialog.getByText('本期招聘整体平稳')).toBeVisible()
  })

  test('writes the summary of the code in English on an English screen and in Chinese on a Chinese one', async ({ page }) => {
    await fakeAI.setMode('report', 'error')
    await page.addInitScript(() => localStorage.setItem('language', 'en'))
    await page.goto('/hr/overview?tab=monthly')
    const banner = page.getByTestId('insight-banner')
    await banner.getByRole('button', { name: 'Generate AI insight' }).click()
    await expect(banner.getByTestId('insight-text')).toContainText('This month:')
    await expect(banner.getByTestId('insight-text')).not.toContainText(/[\u4e00-\u9fff]/)
    // a Chinese screen asks for the Chinese text of the same month and does not get the English one
    await page.addInitScript(() => localStorage.setItem('language', 'zh'))
    await page.reload()
    await page.getByTestId('insight-banner').getByRole('button', { name: t('recruitReport.insight.generate') }).click()
    await expect(page.getByTestId('insight-text')).toContainText('本月共入库')
  })

  test('shows a summary written by the code, and says why, when the AI fails; nothing is kept as a version', async ({ page }) => {
    await fakeAI.setMode('report', 'error')
    await page.goto('/hr/overview?tab=monthly')
    const banner = page.getByTestId('insight-banner')
    await banner.getByRole('button', { name: t('recruitReport.insight.generate') }).click()
    await expect(banner.getByText(t('errors.REPORT_RECRUIT_INSIGHT_AI_FAILED'))).toBeVisible()
    await expect(banner.getByTestId('insight-text')).toContainText('本月共入库')
    await expect(banner.getByText(t('recruitReport.insight.sourceLocal'), { exact: true })).toBeVisible()
    // no internal error text of the provider reaches the screen
    await expect(page.getByText(/Internal|fake|HTTP 5/i)).toHaveCount(0)
    await expect(banner.getByRole('button', { name: t('recruitReport.insight.history') })).toBeDisabled()
  })
})

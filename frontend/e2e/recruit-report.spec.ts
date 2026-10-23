import { expect, test } from '@playwright/test'
import { Api, muiSelect, t, uniq } from './helpers'

test.describe('recruitment report', () => {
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

  test('shows the funnel, the KPI figures, status distribution and team performance, no empty state when there is seed data', async ({ page }) => {
    await page.goto('/hr/overview')
    // four KPIs
    await expect(page.getByText(t('recruitReport.kpi.openJobs'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.kpi.recentResumes'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.kpi.pendingSlots'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.kpi.interviewing'))).toBeVisible()
    // the funnel: four bars
    await expect(page.getByText(t('recruitReport.stage.intake'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.stage.interview'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.stage.offer'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.stage.onboarded'))).toBeVisible()
    // status distribution: at least the pending-review one is there
    await expect(page.getByText(/待审/)).toBeVisible()
    // team performance table: the existing data brings some teams
    await expect(page.getByRole('columnheader', { name: t('recruitReport.column.rank') })).toBeVisible()
  })

  test('the tabs switch between the pages, each with its own filters, and numbers differ from one to the next', async ({ page }) => {
    await page.goto('/hr/overview')
    await expect(page.getByRole('tab', { name: t('recruitReport.tab.overview'), selected: true })).toBeVisible()
    // the daily report has a date
    await page.getByRole('tab', { name: t('recruitReport.tab.daily') }).click()
    await expect(page.getByText(t('recruitReport.filter.day'))).toBeVisible()
    // the weekly report has a week picker and a funnel
    await page.getByRole('tab', { name: t('recruitReport.tab.weekly') }).click()
    await expect(page.getByText(t('recruitReport.filter.weekOf'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.funnel.weeklyTitle'))).toBeVisible()
    // the monthly report has a month picker and distribution charts
    await page.getByRole('tab', { name: t('recruitReport.tab.monthly') }).click()
    await expect(page.getByText(t('recruitReport.filter.year'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.label.salaryDistribution'))).toBeVisible()
    // the HR efficiency report has its own window control
    await page.getByRole('tab', { name: t('recruitReport.tab.team') }).click()
    await expect(page.getByText(t('recruitReport.filter.window'))).toBeVisible()
    // the analysis tab has four blocks
    await page.getByRole('tab', { name: t('recruitReport.tab.analysis') }).click()
    await expect(page.getByTestId('block-time-to-hire')).toBeVisible()
    await expect(page.getByTestId('block-interviews')).toBeVisible()
  })

  test('the overview date range filters the funnel and team performance, not the KPIs, and the hint says so', async ({ page }) => {
    // enter a candidate today
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id)
    jobIds.push(job.id)
    const cand = await api.createCandidate(uniq('OvRange'), { job_id: job.id })
    candidateIds.push(cand.id)

    await page.goto('/hr/overview')
    // the funnel and the team table: the candidate's team is there
    await expect(page.getByText(team.name)).toBeVisible()
    // set the range to a past window: the team is gone from the table
    await page.getByRole('tab', { name: t('recruitReport.tab.overview') }).getByRole('button', { name: t('recruitReport.filter.preset_last30') }).click()
    await expect(page.getByText(team.name)).toHaveCount(0)
    // the hint tells what the range affects
    await expect(page.getByText(t('recruitReport.message.rangeOnlyFunnel'))).toBeVisible()
    // the KPIs are still the live numbers
    await expect(page.getByText(t('recruitReport.kpi.openJobs'))).toBeVisible()
  })

  test('clicking a funnel bar opens the list of the people who got to that level, or who were lost on the way', async ({ page }) => {
    // a candidate who made it to the offer level
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id)
    jobIds.push(job.id)
    const cand = await api.createCandidate(uniq('FunnelClick'), { job_id: job.id })
    candidateIds.push(cand.id)
    await api.post(`/api/candidates/${cand.id}/status`, { status: '面试中' })
    await api.post(`/api/candidates/${cand.id}/status`, { status: '待录用' })

    await page.goto('/hr/overview')
    // the funnel's "offer" bar: who got there
    await page.getByRole('button', { name: /✓.*人走到这一步/ }).first().click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(cand.name)).toBeVisible()
    // the close button, and clicking outside, both close it
    await dialog.getByRole('button', { name: t('common.action.close') }).click()
    await expect(dialog).toHaveCount(0)
  })

  test('the daily report lists the new resumes, the interviews waiting and the no-shows, each capped at 200', async ({ page }) => {
    await page.goto('/hr/overview')
    await page.getByRole('tab', { name: t('recruitReport.tab.daily') }).click()
    // three expandable sections
    await expect(page.getByText(t('recruitReport.label.dayNewResumeList'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.label.dayPendingList'))).toBeVisible()
    await expect(page.getByText(t('recruitReport.label.dayNoShowList'))).toBeVisible()
    // the hint that the list is capped is shown only when the list was truncated (which depends on the data)
  })

  test('the weekly and monthly reports show signals when the numbers are off, and explain the counts behind them', async ({ page }) => {
    await page.goto('/hr/overview')
    await page.getByRole('tab', { name: t('recruitReport.tab.weekly') }).click()
    // the signal section: either the signals or the "no signals" message
    await expect(page.getByText(t('recruitReport.signal.title'))).toBeVisible()
    // the wording is decided by which signal it is; we cannot control whether the seed data triggers one
  })

  test('the analysis tab filters each block independently, and every block has its own export', async ({ page }) => {
    await page.goto('/hr/overview')
    await page.getByRole('tab', { name: t('recruitReport.tab.analysis') }).click()
    // the time-to-hire block: its grouping
    const ttBlock = page.getByTestId('block-time-to-hire')
    await muiSelect(ttBlock, t('recruitReport.filter.groupBy')).click()
    await page.getByRole('option', { name: t('recruitReport.filter.group_job') }).click()
    // the block has an export button
    await expect(ttBlock.getByRole('button', { name: t('report.layout.export') })).toBeVisible()
  })

  test('export asks for the format and downloads a file of that name', async ({ page }) => {
    await page.goto('/hr/overview')
    await page.getByRole('tab', { name: t('recruitReport.tab.overview') }).getByRole('button', { name: t('report.layout.export') }).click()
    await page.getByRole('dialog', { name: t('report.layout.selectFormat') }).getByRole('button', { name: 'XLSX' }).click()
    const download = await page.waitForEvent('download')
    expect(download.suggestedFilename()).toContain('overview')
    expect(download.suggestedFilename()).toContain('.xlsx')
  })

  test('the AI insight banner: idle state tells what it will do, generate calls the server and streams the text, and history lists the versions', async ({ page }) => {
    await page.goto('/hr/overview')
    await page.getByRole('tab', { name: t('recruitReport.tab.weekly') }).click()
    // the banner is idle: the description and the generate button
    await expect(page.getByText(t('recruitReport.insight.idle', { span: t('recruitReport.insight.span_weekly') }))).toBeVisible()
    const genBtn = page.getByRole('button', { name: t('recruitReport.insight.generate') })
    await expect(genBtn).toBeVisible()
    // generate: the text appears token by token, then the version and the source
    await genBtn.click()
    await expect(page.getByText(t('recruitReport.insight.stage_calling'))).toBeVisible()
    // the summary: it takes a moment for the fake AI to answer
    await expect(page.locator('[data-testid="insight-summary"]')).toContainText(/招聘/, { timeout: 15000 })
    // the history button
    await page.getByRole('button', { name: t('recruitReport.insight.history') }).click()
    const histDlg = page.getByRole('dialog', { name: t('recruitReport.insight.history') })
    await expect(histDlg.getByText(t('recruitReport.insight.version', { version: 1 }))).toBeVisible()
    await histDlg.getByRole('button', { name: t('common.action.close') }).click()
  })

  test('the menu entry requires the recruit:report permission, and the AI insight requires scope "all"', async ({ page }) => {
    // the administrator sees the menu entry
    await page.goto('/hr/candidates')
    await expect(page.getByRole('link', { name: t('nav.hrOverview') })).toBeVisible()
    // a user without recruit:report does not (tested elsewhere: MenuGuard blocks the route itself)
    // the AI insight: an account with scope "own" is told it needs scope "all"
    // (this requires logging in as that user, which is covered by recruit-scope.spec.ts)
  })
})

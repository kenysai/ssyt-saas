import { expect, test } from '@playwright/test'
import { BACKEND_URL, t } from './helpers'

test.describe('reports', () => {
  // Every report is an antd table now, so all of them expose the plain table role.
  const pages = [
    ['/reports/employee-allocation', 'nav.reportsEmployeeAllocation', 'table'],
    ['/reports/bench-overload', 'nav.reportsBenchOverload', 'table'],
    ['/reports/client-manmonth', 'nav.reportsClientManmonth', 'table'],
    ['/reports/project-summary', 'nav.reportsProjectSummary', 'table'],
    ['/reports/project-churn', 'nav.reportsProjectChurn', 'table'],
    ['/reports/certification-coverage', 'nav.reportsCertificationCoverage', 'table'],
    ['/reports/department-summary', 'nav.reportsDepartmentSummary', 'table'],
    ['/reports/headcount-structure', 'nav.reportsHeadcountStructure', 'table'],
  ] as const

  for (const [url, titleKey, tableRole] of pages) {
    test(`${url} is named by the breadcrumb, and repeats it nowhere in the body`, async ({ page }) => {
      await page.goto(url)
      // an antd table with a horizontal scroll draws a separate header table, so there are two
      await expect(page.getByRole(tableRole).first()).toBeVisible()
      // the AppBar breadcrumb names the page, from the same navigation entry the sidebar reads; the panel itself
      // opens on the filter row, so no heading of the page's own is drawn over the table
      await expect(page.locator('header').getByText(t(titleKey))).toBeVisible()
      await expect(page.getByRole('heading', { level: 1 })).toHaveCount(0)
      await expect(page.getByRole('button', { name: t('common.action.refresh') })).toBeVisible()
      await expect(page.getByRole('button', { name: t('report.layout.export') })).toBeVisible()
    })
  }

  test('asset report page switches between real-time overview and historical snapshot via top toolbar', async ({ page }) => {
    await page.goto('/assets/report')
    const overviewBtn = page.getByRole('button', { name: t('assetReport.viewOverview') })
    const snapshotBtn = page.getByRole('button', { name: t('assetReport.viewSnapshot') })
    await expect(overviewBtn).toBeVisible()
    await expect(snapshotBtn).toBeVisible()
    await expect(overviewBtn).toHaveAttribute('aria-pressed', 'true')
    await snapshotBtn.click()
    await expect(snapshotBtn).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByLabel(t('assetReport.selectDate'))).toBeVisible()
  })

  test('department summary is a tree that can be collapsed and expanded', async ({ page }) => {
    await page.goto('/reports/department-summary')
    // data rows only: the table also draws a hidden measuring row, and a placeholder row while it loads
    const rows = page.locator('tbody tr.ant-table-row')
    await expect(rows.first()).toBeVisible()
    const expanded = await rows.count()
    await page.getByRole('button', { name: t('report.dept.action.collapseAll') }).click()
    await expect.poll(() => rows.count()).toBeLessThan(expanded)
    const collapsed = await rows.count()
    await page.getByRole('button', { name: t('report.dept.action.expandAll') }).click()
    await expect.poll(() => rows.count()).toBe(expanded)
    expect(collapsed).toBeGreaterThan(0)
  })

  test('headcount structure is a tree that can be collapsed and expanded', async ({ page }) => {
    await page.goto('/reports/headcount-structure')
    await expect(page.getByText(t('report.headcount.note'))).toBeVisible()
    // data rows only: the table also draws a hidden measuring row, and a placeholder row while it loads
    const rows = page.locator('tbody tr.ant-table-row')
    await expect(rows.first()).toBeVisible()
    const expanded = await rows.count()
    await page.getByRole('button', { name: t('report.dept.action.collapseAll') }).click()
    await expect.poll(() => rows.count()).toBeLessThan(expanded)
    const collapsed = await rows.count()
    await page.getByRole('button', { name: t('report.dept.action.expandAll') }).click()
    await expect.poll(() => rows.count()).toBe(expanded)
    expect(collapsed).toBeGreaterThan(0)
  })

  test('report endpoints reject an invalid or missing token', async ({ request }) => {
    const bad = await request.get(`${BACKEND_URL}/api/reports/dashboard`, { headers: { Authorization: 'Bearer not-a-real-token' } })
    expect(bad.status()).toBe(401)
    expect((await request.get(`${BACKEND_URL}/api/reports/dashboard`)).status()).toBe(401)
  })
})

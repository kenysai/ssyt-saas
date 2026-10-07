import { expect, test } from '@playwright/test'
import { BACKEND_URL, t } from './helpers'

test.describe('reports', () => {
  const pages = [
    ['/reports/employee-allocation', 'report.empAlloc.title'],
    ['/reports/project-summary', 'report.project.title'],
    ['/reports/department-summary', 'report.dept.title'],
  ] as const

  for (const [url, titleKey] of pages) {
    test(`${url} loads in the shared layout without a duplicate page title`, async ({ page }) => {
      await page.goto(url)
      await expect(page.getByRole('grid')).toBeVisible()
      // the title lives only in the AppBar breadcrumb, not repeated in the page body
      await expect(page.getByText(t(titleKey), { exact: true })).toHaveCount(0)
      await expect(page.getByRole('button', { name: t('common.action.refresh') })).toBeVisible()
      await expect(page.getByRole('button', { name: t('report.layout.export') })).toBeVisible()
    })
  }

  test('report endpoints reject an invalid or missing token', async ({ request }) => {
    const bad = await request.get(`${BACKEND_URL}/api/reports/dashboard`, { headers: { Authorization: 'Bearer not-a-real-token' } })
    expect(bad.status()).toBe(401)
    expect((await request.get(`${BACKEND_URL}/api/reports/dashboard`)).status()).toBe(401)
  })
})

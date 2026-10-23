import { expect, test } from '@playwright/test'
import { t } from './helpers'

// A server that is an old build without the new recruitment routes answers 404, or with the shape of the old API.
// The recruitment pages must show a failure or an empty state inside the layout, never a white screen.
test.describe('recruitment pages against a server that lacks the project-team and job routes', () => {
  test.beforeEach(async ({ page }) => {
    await page.route('**/api/project-teams', (route) => route.fulfill({ status: 404, contentType: 'text/plain', body: '404 page not found' }))
    await page.route('**/api/jobs**', (route) =>
      route.request().method() === 'GET' ? route.fulfill({ json: { success: true, data: { items: [], total: 0 } } }) : route.continue(),
    )
  })

  test('the candidate list still renders inside the layout and the menu still works', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))

    await page.goto('/hr/candidates')
    await expect(page.getByPlaceholder(t('recruit.filter.searchKeyword'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('recruit.action.createCandidate') })).toBeVisible()
    // the layout is still there: the menu takes us to another page
    // the teams and the jobs sit in the setup group: its heading opens it, on the jobs page
    await page.getByRole('button', { name: t('nav.hrConfig') }).click()
    await expect(page).toHaveURL(/\/hr\/jobs$/)
    await expect(page.getByText(t('recruit.message.loadFailed'))).toBeVisible()
    await page.getByRole('button', { name: t('nav.hrTeams') }).click()
    await expect(page).toHaveURL(/\/hr\/teams$/)
    await expect(page.getByText(t('recruit.message.loadFailed'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('recruit.action.retry') })).toBeVisible()
    expect(errors).toEqual([])
  })
})

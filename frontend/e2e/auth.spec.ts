import { expect, test } from '@playwright/test'
import { t } from './helpers'

test.describe('login and menu visibility', () => {
  test.describe('without a session', () => {
    test.use({ storageState: { cookies: [], origins: [] } })

    test('protected route redirects to /login', async ({ page }) => {
      await page.goto('/employees')
      await expect(page).toHaveURL(/\/login$/)
    })

    test('dev mock login lands on the dashboard', async ({ page }) => {
      await page.goto('/login')
      await page.getByRole('button', { name: 'Mock Login (Dev Only)' }).click()
      await expect(page).toHaveURL(/localhost:\d+\/$/)
      await expect(page.getByText(t('nav.employees')).first()).toBeVisible()
    })
  })

  test('admin sees the main menus', async ({ page }) => {
    await page.goto('/')
    for (const key of ['nav.employees', 'nav.projects', 'nav.allocation', 'nav.reports', 'nav.systemSettings']) {
      await expect(page.getByText(t(key), { exact: true }).first()).toBeVisible()
    }
  })

  test('direct navigation to an admin page is allowed', async ({ page }) => {
    await page.goto('/system-settings')
    await expect(page).toHaveURL(/system-settings/)
    await expect(page.getByText(t('settings.nav.company'), { exact: true }).first()).toBeVisible()
  })
})

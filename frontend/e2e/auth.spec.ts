import { expect, test } from '@playwright/test'
import { t } from './helpers'

test.describe('login and menu visibility', () => {
  test.describe('without a session', () => {
    test.use({ storageState: { cookies: [], origins: [] } })

    test('protected route redirects to /login', async ({ page }) => {
      await page.goto('/employees')
      await expect(page).toHaveURL(/\/login$/)
    })

    test('the logo is set left of the centre of the sign-in area, so that its wordmark, not the picture, is on the axis', async ({ page }) => {
      await page.goto('/login')
      const logo = await page.getByRole('img', { name: '盛世云图' }).boundingBox()
      const button = await page.getByRole('button', { name: t('login.submit'), exact: true }).boundingBox()
      expect(logo).not.toBeNull()
      expect(button).not.toBeNull()
      // the picture is moved left by about an eighth of its width (23px at this size): the wordmark is on the axis
      const shift = logo!.x + logo!.width / 2 - (button!.x + button!.width / 2)
      expect(shift).toBeGreaterThanOrEqual(-26)
      expect(shift).toBeLessThanOrEqual(-20)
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

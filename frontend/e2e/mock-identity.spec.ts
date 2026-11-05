import { expect, test } from '@playwright/test'
import { t } from './helpers'

// Development-only switcher: the mock login can act as any role and then sees exactly what a
// person holding that role sees (real permissions and menus, from the database).
test.describe('mock identity switcher', () => {
  async function switchTo(page: import('@playwright/test').Page, role: string) {
    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    // Choosing a role reloads the page; wait for that, or the next navigation of the test runs into it.
    const reloaded = page.waitForEvent('load')
    await page.getByRole('menuitem', { name: role }).click()
    await reloaded
  }

  test('finance and project manager each see their own menu and invoice tabs', async ({ page }) => {
    await page.goto('/')
    const switcher = page.getByRole('button', { name: t('nav.mockIdentity') })
    await expect(switcher).toContainText('系统管理员')
    await expect(page.getByRole('button', { name: t('nav.employees') })).toBeVisible()

    // the finance director: the payroll, its reports, the toolbox (all three invoice tabs), and the settings page
    // where it keeps the level rates alone - the users and the roles stay the administrator's
    await switchTo(page, '财务')
    await expect(switcher).toContainText('财务')
    await expect(page.getByRole('button', { name: t('nav.tools') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.employees') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.reports') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.systemSettings') })).toBeVisible()
    await page.goto('/system-settings')
    await expect(page.getByRole('button', { name: t('settings.nav.rateCard') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('settings.nav.userList') })).toHaveCount(0)
    await expect(page.getByRole('button', { name: t('settings.nav.roleList') })).toHaveCount(0)
    await expect(page.getByRole('button', { name: t('settings.nav.data') })).toHaveCount(0)
    await page.goto('/tools/invoice')
    for (const tab of ['generate', 'history', 'sellers']) {
      await expect(page.getByRole('tab', { name: t(`invoice.tab.${tab}`) })).toBeVisible()
    }
    await expect(page.getByRole('tab', { name: t('invoice.tab.generate') })).toHaveAttribute('aria-selected', 'true')

    // project manager: can issue and look back, but cannot manage sellers; sees the projects menu
    await switchTo(page, '项目经理')
    await expect(switcher).toContainText('项目经理')
    await expect(page.getByRole('button', { name: t('nav.projects'), exact: true })).toBeVisible()
    await page.goto('/tools/invoice')
    await expect(page.getByRole('tab', { name: t('invoice.tab.generate') })).toBeVisible()
    await expect(page.getByRole('tab', { name: t('invoice.tab.history') })).toBeVisible()
    await expect(page.getByRole('tab', { name: t('invoice.tab.sellers') })).toHaveCount(0)

    // and back to the administrator
    await switchTo(page, '系统管理员')
    await expect(switcher).toContainText('系统管理员')
    await expect(page.getByRole('button', { name: t('nav.employees') })).toBeVisible()
  })
})

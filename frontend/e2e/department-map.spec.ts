import { expect, test } from '@playwright/test'
import { t } from './helpers'

// Which local department each WeCom department stands for. The data comes from a WeCom sync, which a test cannot
// run, so this covers the way in and the empty state; the mapping and the fill are covered by the API tests and the
// page's component tests.
test('the department mapping page is reachable from the system settings and explains an empty start', async ({ page }) => {
  await page.goto('/system-settings')
  await page.getByRole('button', { name: t('settings.nav.deptMap') }).click()
  await expect(page.getByText(t('wecom.deptMap.intro'))).toBeVisible()
  await expect(page.getByText(t('wecom.deptMap.empty'))).toBeVisible()
})

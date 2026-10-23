import { expect, test } from '@playwright/test'
import { t } from './helpers'

// Collapsed to the icon rail the sidebar shows no sub-menu of its own: pointing at an entry opens it beside the entry.
test.describe('collapsed sidebar', () => {
  test('pointing at an entry with a sub-menu opens it beside the rail; a choice goes there and closes it', async ({ page }) => {
    await page.goto('/')
    await page.getByTestId('ChevronLeftIcon').first().click()

    const entry = page.getByRole('button', { name: t('nav.allocation') })
    await entry.hover()
    const changes = page.getByRole('button', { name: t('nav.allocationChanges') })
    await expect(changes).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.allocationOverview') })).toBeVisible()

    // the pointer can cross from the entry onto the panel without it closing
    await changes.hover()
    await expect(changes).toBeVisible()

    await changes.click()
    await expect(page).toHaveURL(/\/allocation\/changes/)
    await expect(changes).toBeHidden()

    // away from the entry the panel goes, and Escape closes it as well
    await entry.hover()
    await expect(changes).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(changes).toBeHidden()
  })
})

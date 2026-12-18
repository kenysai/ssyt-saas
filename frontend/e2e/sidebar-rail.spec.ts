import { expect, test } from '@playwright/test'
import { t } from './helpers'

// Collapsed to the icon rail the sidebar shows no sub-menu of its own: pointing at an entry opens it beside the entry.
test.describe('collapsed sidebar', () => {
  test('pointing at an entry with a sub-menu opens it beside the rail; a choice goes there and closes it', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: t('nav.collapseSidebar'), exact: true }).click()

    // Projects and resource scheduling are siblings in the menu now, so the entry with a sub-menu is recruitment.
    const entry = page.getByRole('button', { name: t('nav.hr') })
    await entry.hover()
    const changes = page.getByRole('button', { name: t('nav.hrCandidates') })
    await expect(changes).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.hrCalendar') })).toBeVisible()

    // the pointer can cross from the entry onto the panel without it closing
    await changes.hover()
    await expect(changes).toBeVisible()

    await changes.click()
    await expect(page).toHaveURL(/\/hr\/candidates/)
    // The URL can update before the lazy route commits; wait for its UI before hovering again.
    await expect(page.getByPlaceholder(t('recruit.filter.searchKeyword'))).toBeVisible()
    await expect(changes).toBeHidden()

    // away from the entry the panel goes, and Escape closes it as well
    await entry.hover()
    await expect(changes).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(changes).toBeHidden()
  })
  test('shows the company logo; collapsed, only its mark, which turns into the expand button under the pointer', async ({ page }) => {
    await page.goto('/')
    const logo = page.getByRole('img', { name: '盛世云图' })
    await expect(logo).toBeVisible()

    await page.getByRole('button', { name: t('nav.collapseSidebar'), exact: true }).click()
    await page.mouse.move(700, 500)
    // the full logo has gone; the mark (no text) stays in its place
    await expect(logo).toHaveCSS('opacity', '0')
    const mark = page.locator('img.rail-mark:visible')
    const expand = page.locator('button.rail-toggle:visible')
    await expect(mark).toHaveCSS('opacity', '1')
    await expect(expand).toHaveCSS('opacity', '0')

    await page.mouse.move(28, 20)
    await expect(mark).toHaveCSS('opacity', '0')
    await expect(expand).toHaveCSS('opacity', '1')
    await expand.click()
    await expect(logo).toHaveCSS('opacity', '1')
  })
})

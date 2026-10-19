import { expect, test, type Page } from '@playwright/test'
import { Api, t, toast, uniq } from './helpers'

// A refused request is told by its error code, in the user's language (errors.<CODE> in zh.json), not by the
// server's raw text or by axios' "Request failed with status code ...". Both answers below come from the real backend.
test.describe('error messages from the server', () => {
  let api: Api
  const created: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of created) await api.del(`/api/companies/${id}`)
    await api.dispose()
  })

  async function openNewCompany(page: Page) {
    await page.goto('/system-settings')
    await page.getByText(t('settings.nav.company'), { exact: true }).first().click()
    await page.getByRole('button', { name: t('company.action.add') }).click()
    return page.getByRole('dialog')
  }

  test('a 400 is worded by its code', async ({ page }) => {
    const name = uniq('CoWide')
    const dialog = await openNewCompany(page)
    await dialog.getByLabel(t('company.field.name')).fill(name)
    await dialog.getByLabel(t('company.field.width')).fill('13')
    const answer = page.waitForResponse((r) => r.url().endsWith('/api/companies') && r.request().method() === 'POST')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()

    const res = await answer
    expect(res.status()).toBe(400)
    expect((await res.json()).error.code).toBe('COMPANY_EMPLOYEE_NO_WIDTH_INVALID')
    await expect(toast(page, t('errors.COMPANY_EMPLOYEE_NO_WIDTH_INVALID'))).toBeVisible()
    await expect(page.getByText(/Request failed/)).toHaveCount(0)
    await expect(dialog).toBeVisible() // still open to correct
    expect((await api.companies()).some((c) => c.name === name)).toBe(false)
  })

  test('a 409 is worded by its code', async ({ page }) => {
    const name = uniq('CoTaken')
    const co = await api.post<{ id: number }>('/api/companies', {
      name, employee_no_prefix: 'T', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false,
    })
    created.push(co.id)

    const dialog = await openNewCompany(page)
    await dialog.getByLabel(t('company.field.name')).fill(name)
    const answer = page.waitForResponse((r) => r.url().endsWith('/api/companies') && r.request().method() === 'POST')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()

    const res = await answer
    expect(res.status()).toBe(409)
    expect((await res.json()).error.code).toBe('COMPANY_NAME_TAKEN')
    await expect(toast(page, t('errors.COMPANY_NAME_TAKEN'))).toBeVisible()
    await expect(toast(page, t('company.toast.createError'))).toHaveCount(0)
    expect((await api.companies()).filter((c) => c.name === name)).toHaveLength(1)
  })
})

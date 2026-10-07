import { expect, test } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

test.describe('company management (system settings)', () => {
  let api: Api
  const created: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of created) await api.del(`/api/companies/${id}`)
    await api.dispose()
  })

  test.beforeEach(async ({ page }) => {
    await page.goto('/system-settings')
    await page.getByText(t('settings.nav.company'), { exact: true }).first().click()
    await expect(page.getByText(t('company.title'), { exact: true })).toBeVisible()
  })

  test('create a company, preview the next employee number', async ({ page }) => {
    const name = uniq('Co')
    await page.getByRole('button', { name: t('company.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('company.field.name')).fill(name)
    await dialog.getByLabel(t('company.field.prefix')).fill('E2E')
    await dialog.getByLabel(t('company.field.width')).fill('4')
    await dialog.getByLabel(t('company.field.next')).fill('7')
    await expect(dialog.getByText(t('company.message.previewNext', { no: 'E2E0007' }))).toBeVisible()
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('company.toast.createSuccess') })).toBeVisible()
    await expect(gridRow(page, name)).toContainText('E2E')

    const co = (await api.companies()).find((c) => c.name === name)!
    created.push(co.id)
  })

  test('deleting a company that still has employees is blocked with an error toast', async ({ page }) => {
    const name = uniq('CoBusy')
    const co = await api.post<{ id: number }>('/api/companies', {
      name, employee_no_prefix: 'B', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false,
    })
    created.push(co.id)
    const emp = await api.createEmployee(uniq('Emp'), { company_id: co.id })
    try {
      await page.reload()
      await page.getByText(t('settings.nav.company'), { exact: true }).first().click()
      await gridRow(page, name).getByRole('button', { name: t('company.action.delete') }).click()
      await page.getByRole('dialog').getByRole('button', { name: t('common.action.delete') }).click()
      await expect(page.getByRole('alert').filter({ hasText: t('company.toast.deleteSuccess') })).toHaveCount(0)
      await expect(page.getByRole('alert')).toBeVisible()
      await expect(gridRow(page, name)).toBeVisible()
    } finally {
      await api.del(`/api/employees/${emp.id}`)
    }
  })
})

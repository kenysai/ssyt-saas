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
  test('a company can be switched off and on for issuing offers, made the default, and the default cannot be switched off', async ({ page }) => {
    const originalDefault = (await api.companies()).find((c) => (c as { is_default?: boolean }).is_default)
    const name = uniq('CoState')
    const co = await api.post<{ id: number }>('/api/companies', { name, employee_no_prefix: 'T', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false })
    created.push(co.id)
    try {
      await page.reload()
      await page.getByText(t('settings.nav.company'), { exact: true }).first().click()
      const row = gridRow(page, name)
      await expect(row).toContainText(t('company.status.active'))

      await row.getByRole('button', { name: t('company.action.disable') }).click()
      await expect(page.getByRole('alert').filter({ hasText: t('company.toast.disableSuccess') })).toBeVisible()
      await expect(row).toContainText(t('company.status.inactive'))
      // a company that is switched off cannot be made the default
      await expect(row.getByRole('button', { name: t('company.action.setDefault') })).toBeDisabled()
      await row.getByRole('button', { name: t('company.action.enable') }).click()
      await expect(row).toContainText(t('company.status.active'))

      await row.getByRole('button', { name: t('company.action.setDefault') }).click()
      await expect(page.getByRole('alert').filter({ hasText: t('company.toast.defaultSuccess') })).toBeVisible()
      await expect(row).toContainText(t('company.status.default'))
      // the default is not switched off (the server refuses it too)
      await expect(row.getByRole('button', { name: t('company.action.disable') })).toBeDisabled()
      const defaults = (await api.get<{ id: number; is_default: boolean }[]>('/api/companies')).filter((c) => c.is_default)
      expect(defaults.map((c) => c.id)).toEqual([co.id]) // exactly one
    } finally {
      // the seeded default company is the default again, so this company can be deleted and other specs find things as they were
      if (originalDefault) await api.post(`/api/companies/${originalDefault.id}/default`, {})
    }
  })

  test('marks the company WeCom mirrors with the switch in the list, and the previous one loses it', async ({ page }) => {
    const original = (await api.companies()).find((c) => c.is_wecom_synced)
    const name = uniq('CoWeCom')
    const co = await api.post<{ id: number }>('/api/companies', {
      name, employee_no_prefix: 'W', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false,
    })
    created.push(co.id)
    try {
      await page.reload()
      await page.getByText(t('settings.nav.company'), { exact: true }).first().click()
      const sw = gridRow(page, name).getByRole('switch', { name: t('company.column.wecom') })
      await expect(sw).not.toBeChecked()
      await sw.click()
      await expect(sw).toBeChecked()
      await expect(page.getByRole('alert').filter({ hasText: t('company.toast.wecomOn') })).toBeVisible()
      const synced = (await api.companies()).filter((c) => c.is_wecom_synced)
      expect(synced.map((c) => c.id)).toEqual([co.id]) // exactly one, and it is this one
      // switching it off again leaves none marked
      await sw.click()
      await expect(page.getByRole('alert').filter({ hasText: t('company.toast.wecomOff') })).toBeVisible()
      expect((await api.companies()).filter((c) => c.is_wecom_synced)).toHaveLength(0)
    } finally {
      // put the flag back so the rest of the suite (and the next run) find the world as they left it
      if (original) await api.put(`/api/companies/${original.id}/wecom-synced`, { is_wecom_synced: true })
    }
  })
})

import { expect, test, type Page } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// Rewards and penalties are their own permissions (employee:view-discipline / employee:edit-discipline, 000219):
// hr reads and writes them and not the pay, finance the other way round.
test.describe('employee drawer: rewards and penalties', () => {
  let api: Api
  let employeeId = 0
  const name = uniq('E2EDisc')

  test.beforeAll(async () => {
    api = await Api.create()
    employeeId = (await api.createEmployee(name)).id
    await api.post(`/api/employees/${employeeId}/salary-records`, { salary: 25000, salary_frequency: 'monthly', effective_date: '2025-01-01' })
  })
  test.afterAll(async () => {
    await api.del(`/api/employees/${employeeId}`)
    await api.dispose()
  })

  async function switchTo(page: Page, role: string) {
    await page.goto('/')
    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    const reloaded = page.waitForEvent('load')
    await page.getByRole('menuitem', { name: role }).click()
    await reloaded
  }

  async function openDrawer(page: Page) {
    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(name)
    await gridRow(page, name).click()
    const drawer = page.getByRole('dialog', { name: t('employee.drawer.title') })
    await expect(drawer).toBeVisible()
    return drawer
  }

  test('hr enters a penalty with a file, reads it back, downloads the file and deletes the record', async ({ page }) => {
    await switchTo(page, 'HR人员')
    const drawer = await openDrawer(page)
    await drawer.getByRole('tab', { name: t('employee.drawer.tabHr') }).click()
    await drawer.getByRole('button', { name: t('employee.discipline.add') }).click()

    const dialog = page.getByRole('dialog', { name: t('employee.discipline.add') })
    await dialog.getByLabel(t('employee.discipline.amount')).fill('200')
    await dialog.getByLabel(t('employee.discipline.reason')).fill('E2E 迟到')
    await dialog.getByTestId('discipline-file-input').setInputFiles({
      name: '通报.pdf',
      mimeType: 'application/pdf',
      buffer: Buffer.from('%PDF-1.4\nhello e2e'),
    })
    await expect(dialog.getByText('通报.pdf')).toBeVisible()
    await dialog.getByRole('button', { name: t('employee.hr.save') }).click()

    const row = drawer.getByRole('listitem').filter({ hasText: 'E2E 迟到' })
    await expect(row).toBeVisible()
    await expect(row.getByText(t('employee.discipline.kind.penalty'), { exact: true })).toBeVisible()
    await expect(row.getByText('200', { exact: true })).toBeVisible()

    await row.getByRole('button', { name: t('employee.discipline.attachmentCount', { count: 1 }) }).click()
    const download = page.waitForEvent('download')
    await row.getByRole('button', { name: /通报\.pdf/ }).first().click()
    expect((await download).suggestedFilename()).toBe('通报.pdf')

    await row.getByRole('button', { name: t('common.action.delete'), exact: true }).first().click()
    await page
      .getByRole('dialog', { name: t('employee.discipline.deleteTitle') })
      .getByRole('button', { name: t('common.action.delete') })
      .click()
    await expect(drawer.getByText('E2E 迟到')).toHaveCount(0)
  })

  test('the HR tab shows rewards and penalties to hr and the pay to finance, never the other way round', async ({ page }) => {
    await switchTo(page, 'HR人员')
    let drawer = await openDrawer(page)
    await expect(drawer.getByText(t('employee.field.company'))).toBeVisible()
    await drawer.getByRole('tab', { name: t('employee.drawer.tabHr') }).click()
    await expect(drawer.getByRole('button', { name: t('employee.discipline.add') })).toBeVisible()
    await expect(drawer.getByText(t('employee.hr.currentSalary'))).toHaveCount(0)
    await expect(drawer.getByText(t('employee.field.company'))).toHaveCount(0)

    await switchTo(page, '财务')
    drawer = await openDrawer(page)
    await drawer.getByRole('tab', { name: t('employee.drawer.tabHr') }).click()
    await expect(drawer.getByText(t('employee.hr.currentSalary'))).toBeVisible()
    await expect(drawer.getByText(t('employee.discipline.title'), { exact: true })).toHaveCount(0)
  })
})

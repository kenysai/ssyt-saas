import { expect, test, type Page } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// The pay and the personal fields are two permissions since 000210: employee:view-salary guards the salary history
// (GET /employees/:id/salary-records), employee:view-sensitive the birth date, the address and the emergency contact in
// the employee payload. The recruiter holds the second and not the first - it onboards people, it does not read
// what they earn.
test.describe('employee drawer: the personal fields and the pay', () => {
  let api: Api
  let employeeId = 0
  const name = uniq('E2EPay')

  test.beforeAll(async () => {
    api = await Api.create()
    const emp = await api.createEmployee(name, {
      birth_date: '1990-05-01',
      address: '上海市浦东新区世纪大道 100 号',
      emergency_contact: '张三丰',
      emergency_phone: '13900001111',
    })
    employeeId = emp.id
    await api.post(`/api/employees/${employeeId}/salary-records`, { salary: 25000, salary_frequency: 'monthly', effective_date: '2025-01-01' })
  })
  test.afterAll(async () => {
    await api.del(`/api/employees/${employeeId}`)
    await api.dispose()
  })

  async function switchTo(page: Page, role: string) {
    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    // Choosing a role reloads the page: wait for that, or the next navigation runs into it.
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
    await drawer.getByRole('tab', { name: t('employee.drawer.tabHr') }).click()
    return drawer
  }

  test('the recruiter reads the birth date and the emergency contact, and never asks for the pay', async ({ page }) => {
    const asked: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/salary-records')) asked.push(r.url())
    })
    await page.goto('/')
    await switchTo(page, 'HR人员')

    const drawer = await openDrawer(page)
    await expect(drawer.getByText(t('employee.field.birthDate'))).toBeVisible()
    await expect(drawer.getByText('1990-05-01')).toBeVisible()
    await expect(drawer.getByText('张三丰')).toBeVisible()
    await expect(drawer.getByText(t('employee.hr.currentSalary'))).toHaveCount(0)
    // not hidden after the fact: the salary history is never requested
    expect(asked).toEqual([])
  })

  test('the administrator reads the pay next to the personal fields', async ({ page }) => {
    const drawer = await openDrawer(page)
    await expect(drawer.getByText(t('employee.hr.currentSalary'))).toBeVisible()
    await expect(drawer.getByText('25,000').first()).toBeVisible()
    await expect(drawer.getByText(t('employee.field.birthDate'))).toBeVisible()
    await expect(drawer.getByText('张三丰')).toBeVisible()
  })

  test('the administrator adds an adjustment, sees it as the current pay, and deletes a wrong one', async ({ page }) => {
    const drawer = await openDrawer(page)
    await drawer.getByRole('button', { name: t('employee.hr.addAdjustment') }).click()
    const dialog = page.getByRole('dialog', { name: t('employee.hr.addAdjustment') })
    await dialog.getByLabel(t('employee.field.salary'), { exact: true }).fill('31000')
    await dialog.getByLabel(t('employee.field.effectiveDate')).fill('2025-06-01')
    await dialog.getByLabel(t('employee.hr.reason')).fill('E2E 调薪')
    await dialog.getByRole('button', { name: t('employee.hr.save') }).click()
    await expect(drawer.getByText('31,000').first()).toBeVisible()
    await expect(drawer.getByText(t('employee.hr.current'), { exact: true })).toBeVisible()

    // delete it again: the 25,000 record is the current pay once more
    const row = drawer.getByRole('listitem').filter({ hasText: '31,000' })
    await row.getByRole('button', { name: t('common.action.delete') }).click()
    await page
      .getByRole('dialog', { name: t('employee.hr.deleteTitle') })
      .getByRole('button', { name: t('common.action.delete') })
      .click()
    await expect(drawer.getByText('31,000')).toHaveCount(0)
    await expect(drawer.getByText('25,000').first()).toBeVisible()
  })
})

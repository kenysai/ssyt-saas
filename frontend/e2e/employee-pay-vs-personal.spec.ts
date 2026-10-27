import { expect, test, type Page } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// The pay and the personal fields are two permissions since 000210: employee:view-salary guards the salary history
// (GET /employees/:id/hr-profile), employee:view-sensitive the birth date, the address and the emergency contact in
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
    await api.put(`/api/employees/${employeeId}/hr-profile`, { salary: 25000, salary_frequency: 'monthly', effective_date: '2025-01-01' })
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
    // the accordion header, not the "edit HR info" button that would open the dialog
    await drawer.getByRole('button', { name: t('employee.hr.title'), exact: true }).click()
    return drawer
  }

  test('the recruiter reads the birth date and the emergency contact, and never asks for the pay', async ({ page }) => {
    const asked: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/hr-profile')) asked.push(r.url())
    })
    await page.goto('/')
    await switchTo(page, 'HR人员')

    const drawer = await openDrawer(page)
    await expect(drawer.getByText(t('employee.field.birthDate'))).toBeVisible()
    await expect(drawer.getByText('1990-05-01')).toBeVisible()
    await expect(drawer.getByText('张三丰')).toBeVisible()
    await expect(drawer.getByText(t('employee.field.salary'), { exact: true })).toHaveCount(0)
    // not hidden after the fact: the salary history is never requested
    expect(asked).toEqual([])
  })

  test('the administrator reads the pay next to the personal fields', async ({ page }) => {
    const drawer = await openDrawer(page)
    await expect(drawer.getByText(t('employee.field.salary'), { exact: true })).toBeVisible()
    await expect(drawer.getByText('25000')).toBeVisible()
    await expect(drawer.getByText(t('employee.field.birthDate'))).toBeVisible()
    await expect(drawer.getByText('张三丰')).toBeVisible()
  })
})

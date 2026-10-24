import { expect, test } from '@playwright/test'
import { Api, t, uniq } from './helpers'

// The home page: what needs action first, the headline figures that open their lists, and only the blocks of the
// modules the person has a menu for.
test.describe('dashboard', () => {
  let api: Api
  const employeeIds: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
  })
  test.afterAll(async () => {
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    await api.dispose()
  })

  test('lists the allocation issues to act on, and the headline figures open their lists', async ({ page }) => {
    // an active employee on no project: total allocation 0, not 100
    const emp = await api.createEmployee(uniq('IdleEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)

    await page.goto('/')
    await expect(page.getByRole('heading', { name: new RegExp(t('report.dashboard.greeting', { name: '.*' })) })).toBeVisible()
    const attention = page.getByText(t('report.dashboard.attention.title')).locator('xpath=ancestor::*[contains(@class,"MuiCard-root")][1]')
    const row = attention.getByRole('button', { name: new RegExp(t('report.dashboard.attention.allocation').slice(0, 6)) })
    await expect(row).toBeVisible()
    await row.click()
    await expect(page).toHaveURL(/\/allocation$/)

    await page.goto('/')
    await page.getByRole('button', { name: t('report.dashboard.activeEmployeesLabel') }).click()
    await expect(page).toHaveURL(/\/employees$/)
  })

  test('the report menu has no overview any more: the group opens its first report', async ({ page }) => {
    await page.goto('/reports')
    await expect(page).toHaveURL(/\/reports\/employee-allocation$/)
    await expect(page.getByRole('button', { name: t('nav.reportsEmployeeAllocation') })).toBeVisible()
  })

  test('finance, who has the dashboard and the toolbox only, is told there is nothing to show', async ({ page }) => {
    await page.goto('/')
    // choosing a role reloads the page; wait for that, or the next step runs into it
    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    const reloaded = page.waitForEvent('load')
    await page.getByRole('menuitem', { name: '财务' }).click()
    await reloaded
    await expect(page.getByText(t('report.dashboard.nothingForYou'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('report.dashboard.activeEmployeesLabel') })).toHaveCount(0)
  })
})

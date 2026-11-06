import { expect, test } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// The employee list has three views: the people employed today, the ones who have left, and everyone. A
// resignation dated in the past moves a person from the first to the second, even though both rows are
// status='resigned' only for the second.
test.describe('employee employment views', () => {
  let api: Api
  let stayingId = 0
  let leftId = 0
  const prefix = uniq('E2EEmpView')
  const staying = `${prefix}Staying`
  const left = `${prefix}Left`

  test.beforeAll(async () => {
    api = await Api.create()
    stayingId = (await api.createEmployee(staying, { hire_date: '2024-01-01' })).id
    leftId = (await api.createEmployee(left, { hire_date: '2024-01-01' })).id
    await api.post(`/api/employees/${leftId}/resign`, { resign_date: '2025-03-31', reason: 'personal' })
  })
  test.afterAll(async () => {
    await api.del(`/api/employees/${leftId}`)
    await api.del(`/api/employees/${stayingId}`)
    await api.dispose()
  })

  test('the former staff view reads back a resignation the current view no longer shows', async ({ page }) => {
    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(prefix)

    // employed today: only the one who is still here
    await expect(gridRow(page, staying)).toBeVisible()
    await expect(gridRow(page, left)).toBeHidden()

    await page.getByRole('button', { name: t('employee.view.left') }).click()
    const row = gridRow(page, left)
    await expect(row).toBeVisible()
    await expect(row).toContainText('2025-03-31')
    await expect(row).toContainText(t('employee.employment.left'))
    await expect(gridRow(page, staying)).toBeHidden()
    // nothing to resign or assign for someone who has left
    await expect(row.getByRole('button', { name: t('lifecycle.resign.action') })).toHaveCount(0)

    await page.getByRole('button', { name: t('employee.view.all') }).click()
    await expect(gridRow(page, staying)).toBeVisible()
    await expect(gridRow(page, left)).toBeVisible()
  })
})

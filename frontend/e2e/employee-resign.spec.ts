import { expect, test } from '@playwright/test'
import { Api, gridRow, t, toast, uniq } from './helpers'

// Resigning ends every assignment on the resign date and returns the assets in one server transaction.
test.describe('employee resign', () => {
  let api: Api
  let clientId = 0
  let projectId = 0
  let assetId = 0
  let employeeId = 0
  const name = uniq('E2EResign')

  test.beforeAll(async () => {
    api = await Api.create()
    clientId = (await api.createClient(uniq('RClient'))).id
    const project = await api.createActiveProject(uniq('RProj'), clientId)
    projectId = project.id
    employeeId = (await api.createEmployee(name)).id
    await api.post('/api/allocations/assignments', { employee_id: employeeId, project_id: projectId, join_date: '2026-01-01', allocation_pct: 100 })
    assetId = (await api.post<{ id: number }>('/api/assets', { name: uniq('RLaptop'), asset_type: 'laptop' })).id
    await api.post(`/api/assets/${assetId}/assign`, { employee_id: employeeId })
  })
  test.afterAll(async () => {
    await api.del(`/api/assets/${assetId}`)
    await api.del(`/api/projects/${projectId}`)
    await api.del(`/api/employees/${employeeId}`)
    await api.del(`/api/clients/${clientId}`)
    await api.dispose()
  })

  test('one confirm ends the assignment on the resign date and returns the laptop', async ({ page }) => {
    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(name)
    await gridRow(page, name).getByRole('button', { name: t('lifecycle.resign.action') }).click()

    const dialog = page.getByRole('dialog', { name: t('lifecycle.resign.title', { name }) })
    await expect(dialog.getByText(t('lifecycle.resign.sectionAllocations', { count: 1 }))).toBeVisible()
    await expect(dialog.getByText(t('lifecycle.resign.sectionAssets', { count: 1 }))).toBeVisible()
    await dialog.getByLabel(t('lifecycle.resign.resignDate')).fill('2026-03-31')
    await dialog.getByRole('button', { name: t('lifecycle.resign.confirmBtn') }).click()

    await expect(toast(page, t('lifecycle.resign.success', { name, allocCount: 1, assetCount: 1 }))).toBeVisible()
    await expect(dialog).toBeHidden()

    const emp = await api.get<{ status: string }>(`/api/employees/${employeeId}`)
    expect(emp.status).toBe('resigned')
    const assignments = await api.get<{ items: { status: string; leave_date: string }[] }>(`/api/allocations/assignments?employee_id=${employeeId}`)
    expect(assignments.items.map((a) => [a.status, a.leave_date.slice(0, 10)])).toEqual([['left', '2026-03-31']])
    const asset = await api.get<{ status: string; assigned_to: number | null }>(`/api/assets/${assetId}`)
    expect(asset).toMatchObject({ status: 'in_stock', assigned_to: null })
  })
})

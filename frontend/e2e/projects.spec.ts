import { expect, test } from '@playwright/test'
import { Api, gridRow, muiSelect, t, uniq } from './helpers'

test.describe('projects', () => {
  let api: Api
  let clientId = 0
  const projectIds: number[] = []
  const employeeIds: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
    clientId = (await api.createClient(uniq('Client'))).id
  })
  test.afterAll(async () => {
    for (const id of projectIds) await api.del(`/api/projects/${id}`)
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    await api.del(`/api/clients/${clientId}`)
    await api.dispose()
  })

  test('edit dialog: internal owner, client owner, allowed status transitions only, persists', async ({ page }) => {
    const owner = await api.createEmployee(uniq('Owner'))
    employeeIds.push(owner.id)
    const proj = await api.post<{ id: number; name: string }>('/api/projects', { client_id: clientId, name: uniq('Proj') })
    projectIds.push(proj.id) // new projects start as 'pending' => allowed: active, cancelled

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    const row = gridRow(page, proj.name)
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: t('common.action.edit') }).click()

    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('project.dialog.edit'))).toBeVisible()

    await muiSelect(dialog, t('common.label.status')).click()
    const options = page.getByRole('option')
    await expect(options).toHaveText([t('project.status.pending'), t('project.status.active'), t('project.status.cancelled')])
    await options.filter({ hasText: t('project.status.active') }).click()

    const ownerBox = dialog.getByRole('combobox', { name: t('project.field.owner') })
    await ownerBox.fill(owner.name)
    await page.getByRole('option', { name: new RegExp(owner.name) }).click()
    await dialog.getByLabel(t('project.field.clientOwnerName')).fill('张三')
    await dialog.getByLabel(t('project.field.clientOwnerPhone')).fill('13800000000')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('project.toast.updateSuccess') })).toBeVisible()

    const saved = await api.get<{ status: string; owner_id: number; client_owner_name: string; client_owner_phone: string }>(`/api/projects/${proj.id}`)
    expect(saved.status).toBe('active')
    expect(saved.owner_id).toBe(owner.id)
    expect(saved.client_owner_name).toBe('张三')
    expect(saved.client_owner_phone).toBe('13800000000')
    await expect(gridRow(page, proj.name)).toContainText('张三')
  })

  test('status menu offers only the transitions allowed from the current status', async ({ page }) => {
    const proj = await api.post<{ id: number; name: string }>('/api/projects', { client_id: clientId, name: uniq('ProjSt') })
    projectIds.push(proj.id)
    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    await gridRow(page, proj.name).getByRole('button', { name: t('project.action.changeStatus') }).click()
    await expect(page.getByRole('menuitem')).toHaveText([t('project.status.active'), t('project.status.cancelled')])
    await page.keyboard.press('Escape')
  })
  test('headcount opens the project member table; the parent menu entry opens its first child', async ({ page }) => {
    const proj = await api.createActiveProject(uniq('ProjMem'), clientId)
    projectIds.push(proj.id)
    const emp = await api.createEmployee(uniq('MemEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2024-02-01', role: 'Dev', allocation_pct: 100 })

    await page.goto('/')
    await page.getByRole('button', { name: t('nav.projects'), exact: true }).click()
    await expect(page).toHaveURL(/\/projects$/)

    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    const row = gridRow(page, proj.name)
    await row.getByRole('button', { name: t('project.members.view') }).click()
    const dialog = page.getByRole('dialog').filter({ hasText: t('project.members.title', { name: proj.name }) })
    await expect(dialog.getByRole('row').filter({ hasText: emp.name })).toContainText('100%')
    await expect(dialog.getByRole('row').filter({ hasText: emp.name })).toContainText('Dev')
  })
})

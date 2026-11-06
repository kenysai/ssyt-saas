import { expect, test, type Page } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// The assignment change history (资源调度 → 变更记录): every change to an assignment, plus remarks added by hand.
test.describe('allocation change history', () => {
  let api: Api
  let clientId = 0
  const projectIds: number[] = []
  const employeeIds: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
    clientId = (await api.createClient(uniq('CClient'))).id
  })
  test.afterAll(async () => {
    for (const id of projectIds) await api.del(`/api/projects/${id}`)
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    await api.del(`/api/clients/${clientId}`)
    await api.dispose()
  })

  async function newEmployee(prefix: string) {
    const emp = await api.createEmployee(uniq(prefix))
    employeeIds.push(emp.id)
    return emp
  }
  async function newProject(prefix: string) {
    const p = await api.createActiveProject(uniq(prefix), clientId)
    projectIds.push(p.id)
    return p
  }
  async function openHistory(page: Page) {
    await page.goto('/allocation/changes')
    await expect(page.getByRole('columnheader', { name: t('allocation.column.change') })).toBeVisible()
  }

  test('a join and a transfer can be found by project and by person, and read as sentences', async ({ page }) => {
    const emp = await newEmployee('CEmp')
    const a = await newProject('CProjA')
    const b = await newProject('CProjB')
    const first = await api.post<{ id: number }>('/api/allocations/assignments', { employee_id: emp.id, project_id: a.id, join_date: '2026-01-01', allocation_pct: 100 })
    await api.post(`/api/allocations/assignments/${first.id}/transfer`, { target_project_id: b.id, effective_date: '2026-03-01' })

    await openHistory(page)
    await page.getByLabel(t('allocation.filter.employee')).fill(emp.name)
    await expect(gridRow(page, emp.name)).toHaveCount(2)
    await expect(gridRow(page, emp.name).filter({ hasText: `${emp.name} 加入 ${a.name}，占比 100%，自 2026-01-01` })).toBeVisible()
    await expect(gridRow(page, emp.name).filter({ hasText: `${emp.name} 从 ${a.name} 转到 ${b.name}，占比 100%，自 2026-03-01` })).toBeVisible()

    // by the project it moved TO: only the transfer
    await page.getByLabel(t('allocation.filter.project')).fill(b.name)
    await expect(gridRow(page, emp.name)).toHaveCount(1)
    await expect(gridRow(page, emp.name)).toContainText(`${a.name} → ${b.name}`)

    // by change type: the join only
    await page.getByLabel(t('allocation.filter.project')).fill('')
    await page.getByRole('combobox', { name: t('allocation.filter.action') }).click()
    await page.getByRole('option', { name: t('allocation.label.changeAction.join') }).click()
    await page.keyboard.press('Escape')
    await expect(gridRow(page, emp.name)).toHaveCount(1)
    await expect(gridRow(page, emp.name)).toContainText(t('allocation.label.changeAction.join'))
  })

  test('a remark added from the page shows up under "only with remarks"', async ({ page }) => {
    const emp = await newEmployee('CRemEmp')
    const proj = await newProject('CRemProj')
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2026-01-01', allocation_pct: 100 })
    const remark = uniq('客户要求延期')

    await openHistory(page)
    await page.getByRole('button', { name: t('allocation.action.addRemark') }).first().click()
    const dialog = page.getByRole('dialog').filter({ hasText: t('allocation.dialog.addRemark') })
    const save = dialog.getByRole('button', { name: t('common.action.save') })
    await expect(save).toBeDisabled()
    await dialog.getByRole('combobox', { name: new RegExp(t('allocation.dialog.remarkEmployee')) }).fill(emp.name)
    await page.getByRole('option', { name: new RegExp(emp.name) }).click()
    await dialog.getByRole('combobox', { name: t('allocation.dialog.remarkProject') }).click()
    await page.getByRole('option', { name: proj.name }).click()
    await expect(save).toBeDisabled() // no text yet
    await dialog.getByLabel(t('allocation.dialog.remarkText'), { exact: false }).fill(`  ${remark}  `)
    await save.click()
    await expect(page.getByText(t('allocation.toast.remarkAdded'))).toBeVisible()

    await page.getByLabel(t('allocation.filter.employee')).fill(emp.name)
    await expect(gridRow(page, emp.name)).toHaveCount(2) // join + remark
    // the dates, the operator and the remark switch are behind "more filters"
    await page.getByRole('button', { name: t('common.filter.more') }).click()
    await page.getByRole('switch', { name: t('allocation.filter.onlyRemark') }).check()
    await page.keyboard.press('Escape')
    await expect(gridRow(page, emp.name)).toHaveCount(1)
    await expect(gridRow(page, emp.name)).toContainText(remark)
    await expect(gridRow(page, emp.name)).toContainText(`${emp.name} / ${proj.name}：添加了备注`)

    // stored trimmed, with the real user as operator
    const stored = await api.get<{ items: { remark: string; action: string; project_id: number }[] }>(`/api/allocations/changes?action=remark&employee_id=${emp.id}`)
    expect(stored.items).toHaveLength(1)
    expect(stored.items[0]).toMatchObject({ remark, project_id: proj.id })
  })

  test('a row can take a remark that is already tied to its person and project', async ({ page }) => {
    const emp = await newEmployee('CRowEmp')
    const proj = await newProject('CRowProj')
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2026-01-01', allocation_pct: 100 })
    const remark = uniq('RowRemark')

    await openHistory(page)
    await page.getByLabel(t('allocation.filter.employee')).fill(emp.name)
    await gridRow(page, emp.name).getByRole('button', { name: t('allocation.action.addRemark') }).click()
    const dialog = page.getByRole('dialog').filter({ hasText: t('allocation.dialog.addRemark') })
    await expect(dialog.getByLabel(t('allocation.dialog.remarkEmployee'))).toBeDisabled()
    await expect(dialog.getByLabel(t('allocation.dialog.remarkProject'))).toHaveValue(proj.name)
    await dialog.getByLabel(t('allocation.dialog.remarkText'), { exact: false }).fill(remark)
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(page.getByText(t('allocation.toast.remarkAdded'))).toBeVisible()
    await expect(gridRow(page, remark)).toBeVisible()
  })

  test('a row of a project deleted later still takes a remark', async ({ page }) => {
    const emp = await newEmployee('CDelEmp')
    const proj = await newProject('CDelProj')
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2026-01-01', allocation_pct: 100 })
    expect((await api.raw().delete(`/api/projects/${proj.id}`)).ok()).toBe(true)
    const remark = uniq('DelRemark')

    await openHistory(page)
    await page.getByLabel(t('allocation.filter.employee')).fill(emp.name)
    await expect(gridRow(page, emp.name)).toHaveCount(1)
    await gridRow(page, emp.name).getByRole('button', { name: t('allocation.action.addRemark') }).click()
    const dialog = page.getByRole('dialog').filter({ hasText: t('allocation.dialog.addRemark') })
    await expect(dialog.getByLabel(t('allocation.dialog.remarkProject'))).toHaveValue(proj.name)
    await dialog.getByLabel(t('allocation.dialog.remarkText'), { exact: false }).fill(remark)
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(page.getByText(t('allocation.toast.remarkAdded'))).toBeVisible()
    await expect(dialog).toHaveCount(0)
    await expect(gridRow(page, remark)).toContainText(`${emp.name} / ${proj.name}：添加了备注`)

    const stored = await api.get<{ items: { remark: string; project_id: number }[] }>(`/api/allocations/changes?action=remark&employee_id=${emp.id}`)
    expect(stored.items).toEqual([expect.objectContaining({ remark, project_id: proj.id })])
  })

  test('the history is still found by the old project name after the project is renamed', async ({ page }) => {
    const emp = await newEmployee('CRenEmp')
    const proj = await newProject('COldName')
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2026-01-01', allocation_pct: 100 })
    const newName = uniq('CNewName')
    await api.put(`/api/projects/${proj.id}`, { name: newName })

    await openHistory(page)
    await page.getByLabel(t('allocation.filter.project')).fill(proj.name)
    await expect(gridRow(page, emp.name)).toHaveCount(1)
    await expect(gridRow(page, emp.name)).toContainText(`${emp.name} 加入 ${proj.name}`)
    await page.getByLabel(t('allocation.filter.project')).fill(newName)
    await expect(gridRow(page, emp.name)).toHaveCount(0)
    await expect(page.getByText(t('allocation.status.noChanges'))).toBeVisible()
  })

  test('when the server fails the page says so, the menu keeps working, and retry recovers', async ({ page }) => {
    const emp = await newEmployee('CErrEmp')
    const proj = await newProject('CErrProj')
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2026-01-01', allocation_pct: 100 })

    let failing = true
    await page.route('**/api/allocations/changes?*', (route) => (failing ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":{"code":"INTERNAL","message":"boom"}}' }) : route.continue()))
    await openHistory(page)
    await expect(page.getByText(t('allocation.message.loadChangesFailed'))).toBeVisible()
    await expect(gridRow(page, emp.name)).toHaveCount(0)
    // the layout and the menu are still there
    await expect(page.getByRole('button', { name: t('nav.employees') })).toBeVisible()

    failing = false
    await page.getByRole('button', { name: t('allocation.action.retry') }).click()
    await page.getByLabel(t('allocation.filter.employee')).fill(emp.name)
    await expect(gridRow(page, emp.name)).toHaveCount(1)
    await expect(page.getByText(t('allocation.message.loadChangesFailed'))).toHaveCount(0)

    await page.getByRole('button', { name: t('nav.employees') }).click()
    await expect(page).toHaveURL(/\/employees/)
  })

  test('someone who may only view sees the history but no way to add a remark', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    const reloaded = page.waitForEvent('load')
    await page.getByRole('menuitem', { name: '普通员工' }).click()
    await reloaded

    await page.goto('/allocation/changes')
    await expect(page.getByRole('columnheader', { name: t('allocation.column.change') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('allocation.action.addRemark') })).toHaveCount(0)
    await expect(page.getByRole('button', { name: t('common.action.refresh') })).toBeVisible()

    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    const back = page.waitForEvent('load')
    await page.getByRole('menuitem', { name: '系统管理员' }).click()
    await back
  })
})

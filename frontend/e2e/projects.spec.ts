import { expect, test, type Page } from '@playwright/test'
import { Api, gridRow, selectControl, optionItems, pickOption, selectBox, t, uniq } from './helpers'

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
    const proj = await api.post<{ id: number; name: string }>('/api/projects', { client_id: clientId, name: uniq('Proj'), bu_id: await api.projectBU() })
    projectIds.push(proj.id) // new projects start as 'pending' => allowed: active, cancelled

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    const row = gridRow(page, proj.name)
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: t('common.action.edit') }).click()

    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('project.dialog.edit'))).toBeVisible()

    await selectControl(dialog, t('common.label.status')).click()
    const options = optionItems(page)
    await expect(options).toHaveText([t('project.status.pending'), t('project.status.active'), t('project.status.cancelled')])
    await pickOption(page, t('project.status.active'))

    const ownerBox = dialog.getByRole('combobox', { name: t('project.field.owner') })
    await ownerBox.fill(owner.name)
    await optionItems(page).filter({ hasText: owner.name }).click()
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
    const proj = await api.post<{ id: number; name: string }>('/api/projects', { client_id: clientId, name: uniq('ProjSt'), bu_id: await api.projectBU() })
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
    const dialog = page.getByRole('dialog').filter({ hasText: t('project.detail.title', { name: proj.name }) })
    await expect(dialog.getByRole('row').filter({ hasText: emp.name })).toContainText('100%')
    await expect(dialog.getByRole('row').filter({ hasText: emp.name })).toContainText('Dev')

    // The ten columns must fit the widened drawer: a 720px drawer left them scrolling sideways and wrapping.
    const width = await dialog.evaluate((el) => {
      const table = el.querySelector('table') as HTMLElement
      const container = table.parentElement as HTMLElement
      return { table: table.scrollWidth, container: container.clientWidth }
    })
    expect(width.table, 'the team table fits the drawer instead of being squeezed').toBeLessThanOrEqual(width.container + 1)
  })
  test('editing a project with dates fills the date fields back and saves; billing fields are editable', async ({ page }) => {
    const proj = await api.post<{ id: number; name: string }>('/api/projects', {
      client_id: clientId, name: uniq('ProjDates'), bu_id: await api.projectBU(), start_date: '2024-02-01', end_date: '2024-12-31', estimated_end_date: '2024-11-30',
      billing_type: 'monthly', billing_frequency: 'quarterly',
    })
    projectIds.push(proj.id)

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    await gridRow(page, proj.name).getByRole('button', { name: t('common.action.edit') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel(t('project.field.startDate'), { exact: true })).toHaveValue('2024-02-01')
    await expect(dialog.getByLabel(t('project.field.endDate'), { exact: true })).toHaveValue('2024-12-31')
    await expect(dialog.getByLabel(t('project.field.estimatedEndDate'))).toHaveValue('2024-11-30')
    await expect(selectBox(dialog, t('project.field.billingType'))).toContainText(t('project.billingType.monthly'))
    await expect(selectBox(dialog, t('project.field.billingFrequency'))).toContainText(t('project.billingFrequency.quarterly'))

    await dialog.getByLabel(t('project.field.estimatedEndDate')).fill('2025-01-31')
    await selectControl(dialog, t('project.field.billingType')).click()
    await pickOption(page, t('project.billingType.fixed_price'))
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('project.toast.updateSuccess') })).toBeVisible()

    const saved = await api.get<{ start_date: string; estimated_end_date: string; billing_type: string; billing_frequency: string }>(`/api/projects/${proj.id}`)
    expect(saved.start_date).toContain('2024-02-01')
    expect(saved.estimated_end_date).toContain('2025-01-31')
    expect(saved.billing_type).toBe('fixed_price')
    expect(saved.billing_frequency).toBe('quarterly')
  })

  test('creating a project can set estimated end date and billing', async ({ page }) => {
    const name = uniq('ProjBill')
    await api.projectBU() // every project names a BU, and the form offers the ones that exist
    await page.goto('/projects')
    await page.getByRole('button', { name: t('project.action.create') }).click()
    const dialog = page.getByRole('dialog')
    await selectControl(dialog, t('project.field.client')).click()
    await optionItems(page).first().click()
    await dialog.getByLabel(t('project.field.projectName'), { exact: false }).first().fill(name)
    await selectControl(dialog, t('project.field.bu')).click()
    await pickOption(page, 'E2E-BU') // the earlier runs left their own
    await dialog.getByLabel(t('project.field.estimatedEndDate')).fill('2026-06-30')
    await selectControl(dialog, t('project.field.billingType')).click()
    await pickOption(page, t('project.billingType.time_materials'))
    await selectControl(dialog, t('project.field.billingFrequency')).click()
    await pickOption(page, t('project.billingFrequency.monthly'))
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('project.toast.createSuccess') })).toBeVisible()

    const list = await api.get<{ items: { id: number; billing_type: string; billing_frequency: string; estimated_end_date: string }[] }>(`/api/projects?name=${encodeURIComponent(name)}`)
    expect(list.items).toHaveLength(1)
    projectIds.push(list.items[0].id)
    expect(list.items[0]).toMatchObject({ billing_type: 'time_materials', billing_frequency: 'monthly' })
    expect(list.items[0].estimated_end_date).toContain('2026-06-30')
  })
  test('the member table can send someone off the project (to put right a wrong assignment)', async ({ page }) => {
    const proj = await api.createActiveProject(uniq('ProjLeave'), clientId)
    projectIds.push(proj.id)
    const emp = await api.createEmployee(uniq('LeaveEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2024-02-01', allocation_pct: 100 })

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    await gridRow(page, proj.name).getByRole('button', { name: t('project.members.view') }).click()
    const members = page.getByRole('dialog').filter({ hasText: t('project.detail.title', { name: proj.name }) })
    await members.getByRole('button', { name: `${t('project.members.leave')} ${emp.name}` }).click()

    const leave = page.getByRole('dialog').filter({ hasText: t('allocation.remove.title') })
    await expect(leave).toContainText(emp.name)
    await leave.getByLabel(t('allocation.dialog.leaveDate'), { exact: false }).fill('2026-10-01')
    await leave.getByLabel(t('allocation.dialog.leaveReason')).fill('assigned by mistake')
    await leave.getByRole('button', { name: t('allocation.dialog.confirmLeave') }).click()

    // (the toast is outside the open drawer, so it is not reachable by role here: check the result instead)
    // they are not erased from the project, but the list shows only who is on it: the ended stint is one click away,
    // in the group of stints that ended, with its last day, and the leave action went with the active group it left
    await expect(members.getByRole('row').filter({ hasText: emp.name })).toHaveCount(0)
    await members.getByRole('button', { name: t('project.members.showLeft') }).click()
    await expect(members.getByRole('row').filter({ hasText: t('project.members.groupLeft') })).toContainText('1')
    await expect(members.getByRole('row').filter({ hasText: emp.name })).toContainText('2026-10-01')
    await expect(members.getByRole('button', { name: `${t('project.members.leave')} ${emp.name}` })).toHaveCount(0)
    const left = await api.get<{ items: { status: string; leave_date: string }[] }>(
      `/api/allocations/assignments?project_id=${proj.id}&employee_id=${emp.id}`)
    expect(left.items).toHaveLength(1)
    expect(left.items[0].status).toBe('left')
    expect(left.items[0].leave_date).toContain('2026-10-01')
  })
  test('the same entry also withdraws a mistaken assignment, which needs a reason and leaves no trace in the lists', async ({ page }) => {
    const proj = await api.createActiveProject(uniq('ProjWithdraw'), clientId)
    projectIds.push(proj.id)
    const emp = await api.createEmployee(uniq('WithdrawEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: proj.id, join_date: '2024-02-01', allocation_pct: 100 })

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    await gridRow(page, proj.name).getByRole('button', { name: t('project.members.view') }).click()
    const members = page.getByRole('dialog').filter({ hasText: t('project.detail.title', { name: proj.name }) })
    await members.getByRole('button', { name: `${t('project.members.leave')} ${emp.name}` }).click()

    const remove = page.getByRole('dialog').filter({ hasText: t('allocation.remove.title') })
    await remove.getByRole('radio', { name: new RegExp(t('allocation.remove.modeWithdraw')) }).check()
    const confirm = remove.getByRole('button', { name: t('allocation.remove.confirmWithdraw') })
    await expect(confirm).toBeDisabled() // no reason yet
    await remove.getByLabel(t('allocation.remove.withdrawReason'), { exact: false }).fill('assigned to the wrong project')
    await confirm.click()
    // the members dialog is aria-hidden while this one is open, so its rows count 0 at once: wait for the request to finish
    await expect(remove).toBeHidden()

    await expect(members.getByRole('row').filter({ hasText: emp.name })).toHaveCount(0)
    // gone from every list, not turned into a stint that ended
    for (const status of ['', '&status=left']) {
      const list = await api.get<{ items: unknown[] }>(`/api/allocations/assignments?project_id=${proj.id}&employee_id=${emp.id}${status}`)
      expect(list.items).toHaveLength(0)
    }
  })

  // Opens the member table of `from`, starts "remove" for the person and chooses "move to another project".
  async function startTransfer(page: Page, from: { name: string }, empName: string, to: { name: string }, date: string) {
    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(from.name)
    await gridRow(page, from.name).getByRole('button', { name: t('project.members.view') }).click()
    const members = page.getByRole('dialog').filter({ hasText: t('project.detail.title', { name: from.name }) })
    await members.getByRole('button', { name: `${t('project.members.leave')} ${empName}` }).click()
    const dialog = page.getByRole('dialog').filter({ hasText: t('allocation.remove.title') })
    await dialog.getByRole('radio', { name: new RegExp(t('allocation.remove.modeTransfer')) }).check()
    await dialog.getByLabel(t('allocation.remove.transferTarget'), { exact: false }).click()
    await pickOption(page, to.name)
    await dialog.getByLabel(t('allocation.remove.transferDate'), { exact: false }).fill(date)
    return { members, dialog }
  }

  test('the member table moves someone to another project in one step: the old one ends, the new one starts on the same day', async ({ page }) => {
    const from = await api.createActiveProject(uniq('ProjFrom'), clientId)
    const to = await api.createActiveProject(uniq('ProjTo'), clientId)
    projectIds.push(from.id, to.id)
    const emp = await api.createEmployee(uniq('MoveEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: from.id, join_date: '2024-02-01', allocation_pct: 100 })

    const { members, dialog } = await startTransfer(page, from, emp.name, to, '2026-10-01')
    await expect(dialog.getByText(t('allocation.remove.transferLastDay', { day: '2026-09-30' }))).toBeVisible()
    await dialog.getByRole('button', { name: t('allocation.remove.confirmTransfer') }).click()

    // (while the second dialog is open the member table is hidden from the accessibility tree, so "no rows" is true at
    // once: wait for the person to leave the list, which only happens after it has been reloaded, then ask for the
    // stints that ended)
    await expect(members.getByRole('row').filter({ hasText: emp.name })).toHaveCount(0)
    await members.getByRole('button', { name: t('project.members.showLeft') }).click()
    await expect(members.getByRole('row').filter({ hasText: emp.name })).toContainText('2026-10-01')
    const oldOne = await api.get<{ items: { status: string; leave_date: string }[] }>(`/api/allocations/assignments?project_id=${from.id}&employee_id=${emp.id}`)
    expect(oldOne.items).toHaveLength(1)
    expect(oldOne.items[0].status).toBe('left')
    expect(oldOne.items[0].leave_date).toContain('2026-10-01')
    const newOne = await api.get<{ items: { status: string; join_date: string; allocation_pct: number }[] }>(`/api/allocations/assignments?project_id=${to.id}&employee_id=${emp.id}`)
    expect(newOne.items).toHaveLength(1)
    expect(newOne.items[0]).toMatchObject({ status: 'active', allocation_pct: 100 })
    expect(newOne.items[0].join_date).toContain('2026-10-01')
  })

  test('moving only part of the share leaves the rest on the old project from that day', async ({ page }) => {
    const from = await api.createActiveProject(uniq('ProjSplitFrom'), clientId)
    const to = await api.createActiveProject(uniq('ProjSplitTo'), clientId)
    projectIds.push(from.id, to.id)
    const emp = await api.createEmployee(uniq('SplitEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: from.id, join_date: '2024-02-01', allocation_pct: 100 })

    const { members, dialog } = await startTransfer(page, from, emp.name, to, '2026-10-01')
    await dialog.getByLabel(t('allocation.remove.transferPct'), { exact: false }).fill('40')
    await expect(dialog.getByText(t('allocation.remove.transferKeepHint', { keep: 60 }))).toBeVisible()
    await dialog.getByRole('button', { name: t('allocation.remove.confirmTransfer') }).click()

    // still on the old project, now with the part that stayed, next to the full stint that ended that day
    await expect(members.getByRole('row').filter({ hasText: emp.name }).filter({ hasText: '60%' })).toBeVisible()
    const mine = await api.get<{ items: { project_id: number; status: string; allocation_pct: number; join_date: string }[] }>(`/api/allocations/assignments?employee_id=${emp.id}`)
    const rows = mine.items.map((a) => `${a.project_id}:${a.status}:${a.allocation_pct}:${a.join_date.slice(0, 10)}`).sort()
    expect(rows).toEqual([
      `${from.id}:active:60:2026-10-01`,
      `${from.id}:left:100:2024-02-01`,
      `${to.id}:active:40:2026-10-01`,
    ].sort())
  })

  test('the member table edits member profile fields and manages editable tracking notes', async ({ page }) => {
    const proj = await api.createActiveProject(uniq('ProjProfile'), clientId)
    projectIds.push(proj.id)
    const emp = await api.createEmployee(uniq('ProfileEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)
    await api.post('/api/allocations/assignments', {
      employee_id: emp.id,
      project_id: proj.id,
      join_date: '2024-02-01',
      role: '后端开发',
      allocation_pct: 100,
    })

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    await gridRow(page, proj.name).getByRole('button', { name: t('project.members.view') }).click()
    const members = page.getByRole('dialog').filter({ hasText: t('project.detail.title', { name: proj.name }) })
    await expect(members.getByRole('row').filter({ hasText: emp.name })).toBeVisible()

    // 1. Edit assignment profile fields
    await members.getByRole('button', { name: `${t('project.members.editAndTrack')} ${emp.name}` }).click()
    const profileDialog = page.getByRole('dialog').filter({ hasText: t('project.members.editDialog.title', { name: emp.name }) })
    await expect(profileDialog).toBeVisible()

    await profileDialog.getByLabel(t('project.members.externalEmployeeNo')).fill('WB2026088')
    await profileDialog.getByLabel(t('project.members.businessDomain')).fill('数据底座')
    await profileDialog.getByLabel(t('project.members.clientContact')).fill('陈接口')
    await profileDialog.getByLabel(t('project.members.mentorName')).fill('刘导师(深圳)')

    // Add a project certification directly inside the dialog
    await profileDialog.getByLabel(t('project.members.editDialog.certLevel')).fill('L2')
    await profileDialog.getByRole('button', { name: t('project.members.editDialog.addCertBtn') }).click()
    await expect(profileDialog.getByText(/L2/)).toBeVisible()

    await profileDialog.getByRole('button', { name: t('project.members.editDialog.saveProfile') }).click()
    await expect(profileDialog).toBeHidden()

    // Verify member table reflects updated profile fields and certification badge
    const memberRow = members.getByRole('row').filter({ hasText: emp.name })
    await expect(memberRow).toContainText('WB2026088')
    await expect(memberRow).toContainText('数据底座')
    await expect(memberRow).toContainText('L2')

    // 2. Re-open dialog, switch to Tracking Notes tab and add a tracking note
    await members.getByRole('button', { name: `${t('project.members.editAndTrack')} ${emp.name}` }).click()
    await expect(profileDialog).toBeVisible()
    await profileDialog.getByRole('tab', { name: t('project.members.editDialog.tabTracking', { count: 0 }) }).click()
    await profileDialog.getByLabel(t('project.members.tracking.content')).fill('20261026 已完成 L1 答辩并提交升档申请')
    await profileDialog.getByRole('button', { name: t('project.members.tracking.addBtn') }).click()
    await expect(profileDialog.getByText('20261026 已完成 L1 答辩并提交升档申请')).toBeVisible()

    // 3. Edit the tracking note
    await profileDialog.getByRole('button', { name: t('common.action.edit') }).click()
    await profileDialog.getByLabel(t('project.members.tracking.content')).fill('20261026 已通过 L1 认证，下月调整商务档位')
    await profileDialog.getByRole('button', { name: t('project.members.tracking.saveBtn') }).click()
    await expect(profileDialog.getByText('20261026 已通过 L1 认证，下月调整商务档位')).toBeVisible()

    await profileDialog.getByRole('button', { name: t('common.action.close') }).click()
    await expect(profileDialog).toBeHidden()

    // Verify member table reflects tracking note summary
    await expect(memberRow).toContainText('20261026 已通过 L1 认证，下月调整商务档位')
  })
  test('the member table searches members, and system changes live in the audit tab', async ({ page }) => {
    const proj = await api.createActiveProject(uniq('ProjSearch'), clientId)
    projectIds.push(proj.id)
    const one = await api.createEmployee(uniq('SearchOne'), { hire_date: '2024-02-01' })
    const two = await api.createEmployee(uniq('SearchTwo'), { hire_date: '2024-02-01' })
    employeeIds.push(one.id, two.id)
    await api.post('/api/allocations/assignments', { employee_id: one.id, project_id: proj.id, join_date: '2024-02-01', allocation_pct: 100 })
    await api.post('/api/allocations/assignments', { employee_id: two.id, project_id: proj.id, join_date: '2024-02-01', allocation_pct: 100 })

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(proj.name)
    await gridRow(page, proj.name).getByRole('button', { name: t('project.members.view') }).click()
    const members = page.getByRole('dialog').filter({ hasText: t('project.detail.title', { name: proj.name }) })
    const rowOf = (name: string) => members.getByRole('row').filter({ hasText: name })

    const search = members.getByPlaceholder(t('project.members.searchPlaceholder'))
    await search.fill(one.name)
    await expect(rowOf(one.name)).toBeVisible()
    await expect(rowOf(two.name)).toHaveCount(0)
    await search.fill('')
    await expect(rowOf(two.name)).toBeVisible()

    await members.getByRole('button', { name: `${t('project.members.editAndTrack')} ${two.name}` }).click()
    const profile = page.getByRole('dialog').filter({ hasText: t('project.members.editDialog.title', { name: two.name }) })
    await profile.getByRole('tab', { name: t('project.members.editDialog.tabAudit', { count: 1 }) }).click()
    await expect(profile.getByText(t('allocation.label.changeAction.join'), { exact: true })).toBeVisible()
    await profile.getByRole('tab', { name: t('project.members.editDialog.tabAudit', { count: 1 }) }).getByTestId('tab-hint').hover()
    await expect(page.getByRole('tooltip')).toContainText(t('project.members.audit.hint'))
  })

  // Regression: quick assign from the free-resource match sent the free share with no split, so anyone already on a
  // project over the same days was always refused. It now opens the join dialog on this project and asks for the split.
  test('quick assign from the free-resource match splits the time with the project the person is already on', async ({ page }) => {
    const current = await api.createActiveProject(uniq('ProjCurrent'), clientId)
    const target = await api.createActiveProject(uniq('ProjMatch'), clientId)
    projectIds.push(current.id, target.id)
    const emp = await api.createEmployee(uniq('MatchEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(emp.id)
    // starts next month: this month the person is all free, yet the open-ended period overlaps a join from today
    const now = new Date()
    const nextMonth = new Date(Date.UTC(now.getFullYear(), now.getMonth() + 1, 1)).toISOString().slice(0, 10)
    const existing = await api.post<{ id: number }>('/api/allocations/assignments', { employee_id: emp.id, project_id: current.id, join_date: nextMonth, allocation_pct: 100 })

    const assignRequests: number[] = []
    page.on('response', (r) => {
      if (r.request().method() === 'POST' && r.url().endsWith('/api/allocations/assignments')) assignRequests.push(r.status())
    })

    await page.goto('/projects')
    await page.getByPlaceholder(t('project.filter.searchName')).fill(target.name)
    await gridRow(page, target.name).getByRole('button', { name: t('project.members.view') }).click()
    await page.getByRole('button', { name: t('projectLink.matchInternal') }).click()
    const match = page.getByRole('dialog').filter({ hasText: t('projectLink.matchDialogTitle', { name: target.name }) })
    await match.getByPlaceholder(t('employee.field.techStack')).fill(emp.name)
    await match.getByRole('row').filter({ hasText: emp.name }).getByRole('button', { name: t('projectLink.quickAssign') }).click()

    const join = page.getByRole('dialog').filter({ hasText: t('allocation.dialog.employee', { name: emp.name }) })
    await expect(join.getByRole('combobox', { name: new RegExp(t('allocation.dialog.project')) })).toHaveValue(target.name)
    const shares = join.getByRole('spinbutton')
    await expect(shares).toHaveCount(2)
    await shares.nth(0).fill('30')
    await shares.nth(1).fill('70')
    await join.getByRole('button', { name: t('common.action.confirm') }).click()
    await expect(join).toBeHidden()
    // the old code posted the free share straight away and the server refused it (400)
    expect(assignRequests).toEqual([201])

    const joined = await api.get<{ items: { allocation_pct: number }[] }>(`/api/allocations/assignments?project_id=${target.id}&employee_id=${emp.id}`)
    expect(joined.items).toHaveLength(1)
    expect(joined.items[0].allocation_pct).toBe(30)
    const kept = await api.get<{ allocation_pct: number }>(`/api/allocations/assignments/${existing.id}`)
    expect(kept.allocation_pct).toBe(70)
  })
})


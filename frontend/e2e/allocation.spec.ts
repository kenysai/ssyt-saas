import { expect, test } from '@playwright/test'
import { Api, gridRow, muiSelect, t, uniq } from './helpers'

test.describe('allocation', () => {
  let api: Api
  let clientId = 0
  const projectIds: number[] = []
  const employeeIds: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
    clientId = (await api.createClient(uniq('AClient'))).id
  })
  test.afterAll(async () => {
    for (const id of projectIds) await api.del(`/api/projects/${id}`)
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    await api.del(`/api/clients/${clientId}`)
    await api.dispose()
  })

  // The page opens on the people with a gap; this opens anyone, assigned or not.
  async function openProjectOps(page: import('@playwright/test').Page, empName: string) {
    await page.goto('/allocation')
    await page.getByRole('tab', { name: t('allocation.tab.all') }).click()
    const row = gridRow(page, empName)
    await expect(row).toBeVisible()
    await row.click()
  }

  async function joinProject(page: import('@playwright/test').Page, projectName: string) {
    await page.getByRole('button', { name: t('allocation.action.joinProject') }).click()
    const dialog = page.getByRole('dialog').filter({ hasText: t('allocation.dialog.joinProject') })
    await muiSelect(dialog, t('allocation.dialog.project')).click()
    await page.getByRole('option', { name: new RegExp(projectName) }).click()
    return dialog
  }

  test('first project hides the percentage; second overlapping project requires shares totalling 100', async ({ page }) => {
    const emp = await api.createEmployee(uniq('AEmp'))
    employeeIds.push(emp.id)
    const p1 = await api.createActiveProject(uniq('AProj1'), clientId)
    const p2 = await api.createActiveProject(uniq('AProj2'), clientId)
    projectIds.push(p1.id, p2.id)

    // 1st project: single-project hint, no share editor / percentage input
    await openProjectOps(page, emp.name)
    let dialog = await joinProject(page, p1.name)
    await expect(dialog.getByText(t('allocation.dialog.singleProjectHint'))).toBeVisible()
    await expect(dialog.getByRole('spinbutton')).toHaveCount(0)
    await dialog.getByRole('button', { name: t('common.action.confirm') }).click()
    await expect(page.getByText(t('allocation.toast.joinSuccess'))).toBeVisible()

    // 2nd overlapping project: shares table with an even split, save blocked until total = 100
    await openProjectOps(page, emp.name)
    dialog = await joinProject(page, p2.name)
    const inputs = dialog.getByRole('spinbutton')
    await expect(inputs).toHaveCount(2)
    await expect(inputs.nth(0)).toHaveValue('50')
    await expect(inputs.nth(1)).toHaveValue('50')
    await expect(dialog.getByText(t('allocation.shares.total', { total: 100 }))).toBeVisible()
    const confirm = dialog.getByRole('button', { name: t('common.action.confirm') })
    await expect(confirm).toBeEnabled()

    await inputs.nth(0).fill('60')
    await expect(dialog.getByText(t('allocation.shares.total', { total: 110 }))).toBeVisible()
    await expect(confirm).toBeDisabled()
    await inputs.nth(1).fill('40')
    await expect(dialog.getByText(t('allocation.shares.total', { total: 100 }))).toBeVisible()
    await expect(confirm).toBeEnabled()
    await confirm.click()
    await expect(page.getByText(t('allocation.toast.joinSuccess'))).toBeVisible()

    // 调整占比 for the now-parallel employee
    await openProjectOps(page, emp.name)
    await page.getByRole('button', { name: t('allocation.action.rebalance') }).click()
    const rebalance = page.getByRole('dialog').filter({ hasText: t('allocation.dialog.rebalance') })
    const rb = rebalance.getByRole('spinbutton')
    await expect(rb).toHaveCount(2)
    const save = rebalance.getByRole('button', { name: t('common.action.save') })
    await rb.nth(0).fill('70')
    await expect(save).toBeDisabled() // 70 + 40 = 110
    await rb.nth(1).fill('30')
    await expect(save).toBeEnabled()
    await save.click()
    await expect(page.getByText(t('allocation.toast.rebalanceSuccess'))).toBeVisible()

    const list = await api.get<{ items: { allocation_pct: number; status: string }[] }>(`/api/allocations/assignments?employee_id=${emp.id}&status=active`)
    expect(list.items.map((a) => a.allocation_pct).sort()).toEqual([30, 70])
  })

  test('month range picker: same month twice = single month, a 2-month range = period, >12 months disabled', async ({ page }) => {
    const queries: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/api/allocations/monthly')) queries.push(new URL(r.url()).search)
    })
    await page.goto('/allocation')
    const input = page.getByLabel(t('common.monthRange.label'))
    const current = await input.inputValue()
    expect(current).toMatch(/^\d{4}-\d{2}$/)
    await expect.poll(() => queries.some((q) => q.includes('month=') && !q.includes('start_month'))).toBe(true)

    // same month clicked twice -> still a single month
    await input.click()
    await page.getByRole('button', { name: '3月', exact: true }).click()
    await page.getByRole('button', { name: '3月', exact: true }).click()
    const year = new Date().getFullYear()
    await expect(input).toHaveValue(`${year}-03`)

    // two different months -> period
    await input.click()
    await page.getByRole('button', { name: '5月', exact: true }).click()
    await page.getByRole('button', { name: '6月', exact: true }).click()
    await expect(input).toHaveValue(`${year}-05 ~ ${year}-06`)
    await expect.poll(() => queries.some((q) => q.includes(`start_month=${year}-05`) && q.includes(`end_month=${year}-06`))).toBe(true)
    await expect(page.getByRole('columnheader', { name: t('allocation.column.totalPctAvg') })).toBeVisible()

    // choosing an end more than 12 months after the start is not possible
    await input.click()
    await page.getByRole('button', { name: '1月', exact: true }).click()
    await page.getByRole('button', { name: t('common.monthRange.nextYear') }).click()
    await expect(page.getByRole('button', { name: '1月', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: '12月', exact: true })).toBeDisabled()
    await page.keyboard.press('Escape')
    await expect(input).toHaveValue(`${year}-05 ~ ${year}-06`) // cancelled, unchanged
  })
  test('opens on the people to schedule, and keeps everyone one tab away', async ({ page }) => {
    const idle = await api.createEmployee(uniq('GapIdle'))
    const full = await api.createEmployee(uniq('GapFull'))
    employeeIds.push(idle.id, full.id)
    const project = await api.createActiveProject(uniq('GapProj'), clientId)
    projectIds.push(project.id)
    await api.post('/api/allocations/assignments', { employee_id: full.id, project_id: project.id, join_date: '2024-02-01', allocation_pct: 100 })

    await page.goto('/allocation')
    // today's gap list: the person with nothing is on it, the one at exactly 100% is not
    await expect(page.getByRole('tab', { name: t('allocation.tab.scheduling') })).toHaveAttribute('aria-selected', 'true')
    await expect(gridRow(page, idle.name)).toBeVisible()
    await expect(gridRow(page, full.name)).toHaveCount(0)
    // the department of the month is a column, not only a filter
    await expect(page.getByRole('columnheader', { name: t('allocation.column.department') })).toBeVisible()

    // the idle chip counts the same people the list holds, and picking it narrows the list to them
    await page.getByText(new RegExp(`^${t('allocation.stat.idle')} \\d+$`)).click()
    await expect(gridRow(page, idle.name)).toBeVisible()
    await expect(gridRow(page, full.name)).toHaveCount(0)

    // someone at exactly 100% is still findable: the full list is a tab away
    await page.getByRole('tab', { name: t('allocation.tab.all') }).click()
    await expect(gridRow(page, full.name)).toBeVisible()
  })
  test('searching by name narrows the list to matching people', async ({ page }) => {
    const a = await api.createEmployee(uniq('SrchAlpha'))
    const b = await api.createEmployee(uniq('SrchBeta'))
    employeeIds.push(a.id, b.id)
    await page.goto('/allocation')
    await expect(gridRow(page, a.name)).toBeVisible()
    await expect(gridRow(page, b.name)).toBeVisible()
    await page.getByPlaceholder(t('allocation.filter.searchName')).fill(a.name.toUpperCase())
    await expect(gridRow(page, a.name)).toBeVisible()
    await expect(gridRow(page, b.name)).toHaveCount(0)
  })
  test('the history drawer shows join and leave as dates, not as raw timestamps', async ({ page }) => {
    const emp = await api.createEmployee(uniq('HistEmp'))
    employeeIds.push(emp.id)
    const p1 = await api.createActiveProject(uniq('HistProj1'), clientId)
    const p2 = await api.createActiveProject(uniq('HistProj2'), clientId)
    projectIds.push(p1.id, p2.id)
    const left = await api.post<{ id: number }>('/api/allocations/assignments', { employee_id: emp.id, project_id: p1.id, join_date: '2024-02-01', allocation_pct: 100 })
    await api.post(`/api/allocations/assignments/${left.id}/leave`, { leave_date: '2024-06-30' })
    await api.post('/api/allocations/assignments', { employee_id: emp.id, project_id: p2.id, join_date: '2024-07-01', allocation_pct: 100 })

    await page.goto('/allocation')
    await page.getByRole('tab', { name: t('allocation.tab.all') }).click()
    await page.getByPlaceholder(t('allocation.filter.searchName')).fill(emp.name)
    // the row opens the person's current projects; every assignment is one button further
    await gridRow(page, emp.name).click()
    await page.getByRole('button', { name: t('allocation.drawer.allRecords') }).click()
    const drawer = page.getByRole('dialog', { name: t('allocation.drawer.historyTitle', { name: emp.name }) })
    await expect(drawer).toContainText(t('allocation.field.joinDate', { date: '2024-02-01' }))
    await expect(drawer).toContainText(t('allocation.field.leaveDate', { date: '2024-06-30' }))
    await expect(drawer).toContainText(t('allocation.field.joinDate', { date: '2024-07-01' }))
    await expect(drawer).not.toContainText('T00:00:00')
  })
  test('adding an assignment that overlaps one that already ended is refused, and says which one', async ({ page }) => {
    const emp = await api.createEmployee(uniq('ClashEmp'))
    employeeIds.push(emp.id)
    const p1 = await api.createActiveProject(uniq('ClashProj1'), clientId)
    const p2 = await api.createActiveProject(uniq('ClashProj2'), clientId)
    projectIds.push(p1.id, p2.id)
    const first = await api.post<{ id: number }>('/api/allocations/assignments', { employee_id: emp.id, project_id: p1.id, join_date: '2026-01-01', allocation_pct: 100 })
    await api.post(`/api/allocations/assignments/${first.id}/leave`, { leave_date: '2026-10-10' })

    await openProjectOps(page, emp.name)
    const dialog = await joinProject(page, p2.name)
    await dialog.getByLabel(t('allocation.dialog.joinDate'), { exact: false }).fill('2025-08-01')
    await dialog.getByRole('button', { name: t('common.action.confirm') }).click()

    // (the toast sits outside the open dialog, so look for its text rather than its role)
    await expect(page.getByText(new RegExp(`${p1.name}.*2026-01-01 ~ 2026-10-10`))).toBeVisible()
    const mine = await api.get<{ items: unknown[] }>(`/api/allocations/assignments?employee_id=${emp.id}&project_id=${p2.id}`)
    expect(mine.items).toHaveLength(0)
  })
})

import { expect, test } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// The home page: what needs action first, the headline figures that open their lists, and only the blocks of the
// modules the person has a menu for.
test.describe('dashboard', () => {
  let api: Api
  const employeeIds: number[] = []
  const projectIds: number[] = []
  const clientIds: number[] = []
  const roleIds: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
  })
  test.afterAll(async () => {
    for (const id of projectIds) await api.del(`/api/projects/${id}`)
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    for (const id of clientIds) await api.del(`/api/clients/${id}`)
    for (const id of roleIds) await api.del(`/api/roles/${id}`)
    await api.dispose()
  })

  test('lists the allocation issues to act on, each opening just the people it counts', async ({ page }) => {
    // one active employee on no project (idle) and one fully assigned (not an issue)
    const idle = await api.createEmployee(uniq('IdleEmp'), { hire_date: '2024-02-01' })
    const full = await api.createEmployee(uniq('FullEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(idle.id, full.id)
    const client = await api.createClient(uniq('DashClient'))
    clientIds.push(client.id)
    const project = await api.createActiveProject(uniq('DashProj'), client.id)
    projectIds.push(project.id)
    await api.post('/api/allocations/assignments', { employee_id: full.id, project_id: project.id, join_date: '2024-02-01', allocation_pct: 100 })

    await page.goto('/')
    await expect(page.getByRole('heading', { name: new RegExp(t('report.dashboard.greeting', { name: '.*' })) })).toBeVisible()
    const attention = page.getByText(t('report.dashboard.attention.title')).locator('xpath=ancestor::*[@data-testid="dashboard-attention"][1]')
    const row = attention.getByRole('button', { name: new RegExp(t('report.dashboard.attention.allocationIdle').slice(0, 5)) })
    await expect(row).toBeVisible()
    const counted = Number((await row.innerText()).match(/\d+/)?.[0])
    expect(counted).toBeGreaterThan(0)
    await row.click()

    // the page opens on the idle people: the one without a project is listed, the fully assigned one is not
    await expect(page).toHaveURL(/\/allocation\?state=idle$/)
    await expect(gridRow(page, idle.name)).toBeVisible()
    await expect(gridRow(page, full.name)).toHaveCount(0)
    // the page it lands on opens on the gap list, with the idle chip holding the count the card showed
    await expect(page.getByRole('tab', { name: t('allocation.tab.scheduling') })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText(new RegExp(`^${t('allocation.stat.idle')} \\d+$`))).toBeVisible()
    // and it lists exactly the people the button counted: the count and the rows read one day status, on the server
    // the total the list reports, which antd states as "共 N 条"
    const listed = Number((await page.locator('.ant-pagination-total-text').innerText()).match(/\d+(?=\D*$)/)?.[0])
    expect(listed).toBe(counted)

    // clearing the chip keeps the gap list; the person at exactly 100% is on the full list, a tab away
    await page.getByText(new RegExp(`^${t('allocation.stat.idle')} \\d+$`)).click()
    await expect(gridRow(page, idle.name)).toBeVisible()
    await expect(gridRow(page, full.name)).toHaveCount(0)
    await page.getByRole('tab', { name: t('allocation.tab.all') }).click()
    await expect(gridRow(page, full.name)).toBeVisible()
  })

  test('lists a project ending soon by name, and draws the structures of the staff', async ({ page }) => {
    const client = await api.createClient(uniq('EndClient'))
    clientIds.push(client.id)
    const project = await api.createActiveProject(uniq('EndingProj'), client.id)
    projectIds.push(project.id)
    const end = new Date(Date.now() + 5 * 86400000).toISOString().slice(0, 10)
    await api.put(`/api/projects/${project.id}`, { estimated_end_date: end })

    await page.goto('/')
    // an event is a list, not a chart: the project is named, with its date
    const ending = page.getByText(t('report.dashboard.attention.projectsEnding')).locator('xpath=ancestor::*[@data-testid="dashboard-expiring"][1]')
    await expect(ending.getByText(project.name)).toBeVisible()
    await expect(ending.getByText(end)).toBeVisible()
    await ending.getByText(project.name).click()
    await expect(page).toHaveURL(/\/projects$/)

    // the structures are charts; the ones that were not worth watching are gone
    await page.goto('/')
    for (const key of ['unitStructure', 'clientShare', 'positionStructure', 'levelStructure']) {
      await expect(page.getByText(t(`report.chart.${key}`))).toBeVisible()
    }
    await expect(page.getByText('招聘管道')).toHaveCount(0)
  })

  test('the headline figures open their lists', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: t('report.dashboard.activeEmployeesLabel') }).click()
    await expect(page).toHaveURL(/\/employees$/)
  })

  test('the onboarding page opens on the risk the dashboard linked to', async ({ page }) => {
    await page.goto('/hr/onboarding?risk=overdue')
    // the risk filter shows "overdue" chosen, as if it had been picked by hand. antd's combobox input always has an
    // empty value and the chosen text sits in the .ant-select around it, so the text is read from there.
    const risk = page.getByRole('combobox', { name: t('recruit.filter.onboardingRisk') })
    await expect(page.locator('.ant-select').filter({ has: risk })).toContainText(t('recruit.label.onboarding.riskFilter_overdue'))
  })

  test('the report menu has no overview any more: the group opens its first report', async ({ page }) => {
    await page.goto('/reports')
    await expect(page).toHaveURL(/\/reports\/employee-allocation$/)
    await expect(page.getByRole('button', { name: t('nav.reportsEmployeeAllocation') })).toBeVisible()
  })

  test('a role with the dashboard menu and no data permission is told there is nothing to show', async ({ page }) => {
    // the blocks come from the menus of the other modules, so a role that has only the dashboard has none of them
    const roleName = uniq('DashNone')
    const role = await api.post<{ id: number }>('/api/roles', {
      code: roleName.toLowerCase(),
      name: roleName,
      menu_codes: ['menu:dashboard'],
      data_scope: 'all',
    })
    roleIds.push(role.id)
    // the figures are only served to someone who may read reports; without it the page fails instead of emptying
    await api.put(`/api/roles/${role.id}/permissions`, { permission_codes: ['report:view'] })

    await page.goto('/')
    // choosing a role reloads the page; wait for that, or the next step runs into it
    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    const reloaded = page.waitForEvent('load')
    await page.getByRole('menuitem', { name: roleName }).click()
    await reloaded
    await expect(page.getByText(t('report.dashboard.nothingForYou'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('report.dashboard.activeEmployeesLabel') })).toHaveCount(0)
  })
})

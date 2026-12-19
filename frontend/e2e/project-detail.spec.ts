import { expect, test } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// A project has its own page: the list's open action goes there, and its team is listed on the page itself
// instead of in a drawer.
test.describe('the project page', () => {
  let api: Api
  const employeeIds: number[] = []
  const projectIds: number[] = []
  const departmentIds: number[] = []

  test.beforeAll(async () => {
    api = await Api.create()
  })

  test.afterEach(async () => {
    for (const id of employeeIds.splice(0)) await api.del(`/api/employees/${id}`)
    for (const id of projectIds.splice(0)) await api.del(`/api/projects/${id}`)
    for (const id of departmentIds.splice(0).reverse()) await api.del(`/api/departments/${id}`)
  })

  test.afterAll(async () => {
    await api.dispose()
  })

  test('opens from the list, and lists the people on it', async ({ page }) => {
    const department = await api.createDepartment(uniq('PageDept'))
    departmentIds.push(department.id)
    const memberName = uniq('页面成员')
    const member = await api.createEmployee(memberName, { department_ids: [department.id], primary_dept_id: department.id, hire_date: '2024-01-01' })
    employeeIds.push(member.id)

    const client = await api.createClient(uniq('页面客户'))
    const projectName = uniq('页面项目')
    const project = await api.createActiveProject(projectName, client.id)
    projectIds.push(project.id)
    await api.post('/api/allocations/assignments', {
      employee_id: member.id, project_id: project.id, join_date: '2025-01-06', allocation_pct: 100,
    })

    await page.goto('/projects')
    await gridRow(page, projectName).getByRole('button', { name: t('project.action.open') }).click()

    await expect(page).toHaveURL(new RegExp(`/projects/${project.id}$`))
    await expect(page.getByText(projectName, { exact: true })).toBeVisible()
    await page.getByRole('tab', { name: t('project.detail.tabTeam') }).click()
    // antd renders a hidden measure row with the same cells: the visible one is the first
    await expect(page.getByRole('cell', { name: memberName }).first()).toBeVisible()
  })
})

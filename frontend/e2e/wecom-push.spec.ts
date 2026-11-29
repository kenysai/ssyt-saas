import { expect, test } from '@playwright/test'
import { Api, t, uniq } from './helpers'
import { fakeWeCom } from './fake-wecom'

// Pushing the local employees into the WeCom address book. The test backend talks to the fake WeCom directory
// (backend/cmd/fakewecom, started by scripts/test-backend.sh), which applies what the backend sends and records it:
// the preview writes nothing, the apply writes one member, and the local record is linked to it.
test.describe('WeCom push', () => {
  let api: Api
  const departmentIds: number[] = []
  const employeeIds: number[] = []

  test.beforeAll(async () => {
    api = await Api.create()
  })

  test.afterEach(async () => {
    // unmap first: the mapping points at a department about to be deleted
    await api.put('/api/wecom/sync/department-map', { changes: [{ wx_dept_id: 1, department_id: null }] })
    for (const id of employeeIds.splice(0)) await api.del(`/api/employees/${id}`)
    for (const id of departmentIds.splice(0).reverse()) await api.del(`/api/departments/${id}`)
    await fakeWeCom.reset()
  })

  test.afterAll(async () => {
    await api.dispose()
  })

  test('previews, confirms and pushes one employee, then finds nothing left to do', async ({ page }) => {
    const department = await api.createDepartment(uniq('PushDept'))
    departmentIds.push(department.id)
    // The department mapping page is where a local department is linked to a WeCom one (explicit mapping wins).
    await api.put('/api/wecom/sync/department-map', { changes: [{ wx_dept_id: 1, department_id: department.id }] })
    const name = uniq('Push')
    const employee = await api.createEmployee(name, { department_ids: [department.id], primary_dept_id: department.id })
    employeeIds.push(employee.id)

    await page.goto('/employees/wecom-push')
    await page.getByRole('textbox', { name: t('wecom.push.search') }).fill(employee.employee_no)
    const row = page.getByRole('row').filter({ hasText: employee.employee_no })
    await expect(row).toBeVisible()
    await expect(row).toContainText(t('wecom.push.action.create'))
    // the preview is read-only
    expect((await fakeWeCom.state()).writes).toHaveLength(0)

    await row.getByRole('checkbox').check()
    await page.getByRole('button', { name: t('wecom.push.apply') }).click()
    const dialog = page.getByRole('dialog', { name: t('wecom.push.confirm.title') })
    await expect(dialog).toBeVisible()
    await expect(dialog).toContainText(t('wecom.push.confirm.message', { count: 1 }))
    await dialog.getByRole('button', { name: t('wecom.push.apply') }).click()

    await expect(page.getByText(t('wecom.push.result.summary', { applied: 1, failed: 0, refused: 0, skipped: 0 }))).toBeVisible()

    // what the address book received: the employee number as userid, the mapped department as main department
    const state = await fakeWeCom.state()
    expect(state.writes).toHaveLength(1)
    expect(state.writes[0].path).toBe('/user/create')
    expect(state.writes[0].body.userid).toBe(employee.employee_no)
    expect(state.writes[0].body.name).toBe(name)
    expect(state.writes[0].body.department).toEqual([1])
    expect(state.writes[0].body.main_department).toBe(1)

    // the local record is linked to it
    const linked = await api.get<{ wecom_userid?: string }>(`/api/employees/${employee.id}`)
    expect(linked.wecom_userid).toBe(employee.employee_no)

    // a fresh preview finds nothing left for this employee
    await page.getByRole('button', { name: t('common.action.refresh') }).click()
    await expect(page.getByRole('row').filter({ hasText: employee.employee_no })).toHaveCount(0)
  })

  test('refuses to select an employee whose department is not mapped', async ({ page }) => {
    const department = await api.createDepartment(uniq('PushDept'))
    departmentIds.push(department.id)
    const name = uniq('Push')
    // no mapping for this department: the preview flags it and the row cannot be pushed
    const employee = await api.createEmployee(name, { department_ids: [department.id], primary_dept_id: department.id })
    employeeIds.push(employee.id)

    await page.goto('/employees/wecom-push')
    await page.getByRole('textbox', { name: t('wecom.push.search') }).fill(employee.employee_no)
    const row = page.getByRole('row').filter({ hasText: employee.employee_no })
    await expect(row).toBeVisible()
    await expect(row).toContainText(t('wecom.push.action.create'))
    await expect(row).toContainText('部门未映射到企业微信')
    await expect(row.getByRole('checkbox')).toBeDisabled()

    await row.getByRole('checkbox').check({ force: true }).catch(() => undefined)
    await expect(page.getByRole('button', { name: t('wecom.push.apply') })).toHaveCount(0)
    expect((await fakeWeCom.state()).writes).toHaveLength(0)
  })
})

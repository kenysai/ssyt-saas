import { expect, test } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'
import { fakeWeCom } from './fake-wecom'

// A run reports itself on its record; wait until it is no longer 'running' before reading the page it produced.
async function waitForRun(api: Api, id: number) {
  for (let i = 0; i < 150; i++) {
    const record = await api.get<{ status: string }>(`/api/wecom/sync/records/${id}`)
    if (record.status !== 'running') return record
    await new Promise((resolve) => setTimeout(resolve, 100))
  }
  throw new Error(`sync run ${id} never finished`)
}

// The review page of the WeCom -> local sync: a new member is first reviewed (the differences, with readable
// departments), then linked to an existing employee, and only then approved — the link is what is written, never a
// second record.
test.describe('WeCom org sync review', () => {
  let api: Api
  const employeeIds: number[] = []
  const departmentIds: number[] = []

  test.beforeAll(async () => {
    api = await Api.create()
  })

  test.beforeEach(async () => {
    await fakeWeCom.reset() // one department (id 1) and one member (wx-e2e, 企业微信成员)
  })

  test.afterEach(async () => {
    for (const id of employeeIds.splice(0)) await api.del(`/api/employees/${id}`)
    for (const id of departmentIds.splice(0).reverse()) await api.del(`/api/departments/${id}`)
  })

  test.afterAll(async () => {
    await api.dispose()
  })

  test('links a new WeCom member to an existing employee and approves it as that person', async ({ page }) => {
    const department = await api.createDepartment(uniq('SyncDept'))
    departmentIds.push(department.id)
    // The local department stands for the fake directory's department, so the member lands somewhere.
    await api.put('/api/wecom/sync/department-map', { changes: [{ wx_dept_id: 1, department_id: department.id }] })
    const name = uniq('LinkTarget')
    // hire_date is what "employed today" (the picker's default) filters on
    const employee = await api.createEmployee(name, { department_ids: [department.id], primary_dept_id: department.id, hire_date: '2024-01-01' })
    employeeIds.push(employee.id)

    // The sync answers as soon as it has started; the page reads its progress from the record it left behind.
    const run = await api.post<{ id: number }>('/api/wecom/sync/employees', {})
    await waitForRun(api, run.id)

    await page.goto('/employees/wecom-sync')
    const row = gridRow(page, '企业微信成员')
    await expect(row).toContainText(t('wecom.sync.review.change.create'))
    // the summary names the WeCom department instead of a bare id
    await expect(row).toContainText('主部门')

    await row.getByRole('button', { name: t('wecom.sync.review.link') }).click()
    const dialog = page.getByRole('dialog', { name: t('wecom.sync.review.linkTitle') })
    await dialog.getByRole('combobox', { name: t('wecom.sync.review.linkPlaceholder') }).click()
    // the options are drawn in a portal at the body, not inside the dialog
    await page.getByTitle(new RegExp(name)).click()
    await dialog.getByRole('button', { name: t('wecom.sync.review.linkConfirm') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('wecom.sync.review.linked') })).toBeVisible()

    // it is now a conflict against that employee; approving writes the link (no second record)
    await page.reload()
    const conflict = gridRow(page, name)
    await expect(conflict).toContainText(t('wecom.sync.review.change.conflict'))
    const [approve] = await Promise.all([
      page.waitForResponse((r) => r.url().includes('/approve') && r.request().method() === 'POST'),
      conflict.getByRole('button', { name: t('wecom.sync.review.approve') }).click(),
    ])
    expect(approve.status()).toBe(200)
    await expect(page.getByRole('alert').filter({ hasText: t('wecom.sync.review.approved') })).toBeVisible()

    const after = await api.get<{ name: string; wecom_userid?: string }>(`/api/employees/${employee.id}`)
    expect(after.wecom_userid).toBe('wx-e2e')
    expect(after.name).toBe('企业微信成员') // the reviewed WeCom fields were applied to the same record
  })
})

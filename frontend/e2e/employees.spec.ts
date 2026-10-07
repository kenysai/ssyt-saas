import { expect, test } from '@playwright/test'
import { Api, cascaderInput, muiSelect, cascaderRow, gridRow, t, uniq } from './helpers'

test.describe('employees', () => {
  let api: Api
  const employeeIds: number[] = []
  const deptIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    for (const id of deptIds.reverse()) await api.del(`/api/departments/${id}`)
    await api.dispose()
  })

  test('create without employee_no: read-only number, department via cascader, default company, auto number', async ({ page }) => {
    const parent = await api.createDepartment(uniq('DeptP'))
    const child = await api.createDepartment(uniq('DeptC'), parent.id)
    deptIds.push(parent.id, child.id)
    const companies = await api.companies()
    const defaultCompany = (companies.find((c) => c.is_wecom_synced) ?? companies[0]).name
    const name = uniq('Emp')

    await page.goto('/employees')
    await page.getByRole('button', { name: t('employee.action.add') }).click()
    const dialog = page.getByRole('dialog')

    const noField = dialog.getByLabel(t('employee.field.employeeNo'))
    await expect(noField).toBeDisabled()
    await expect(noField).toHaveAttribute('placeholder', t('employee.message.employeeNoAuto'))
    await expect(muiSelect(dialog, t('employee.field.company'))).toHaveText(defaultCompany)

    await dialog.getByLabel(t('employee.field.name'), { exact: false }).first().fill(name)
    await cascaderInput(dialog, t('common.label.department')).click()
    await cascaderRow(page, parent.name).click()
    await cascaderRow(page, child.name).getByRole('checkbox').check()
    await page.keyboard.press('Escape')
    await expect(dialog.getByText(`${parent.name} / ${child.name}`)).toBeVisible()

    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('employee.toast.createSuccess') })).toBeVisible()

    await page.getByPlaceholder(t('employee.filter.searchName')).fill(name)
    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    await expect(row).toContainText(defaultCompany)
    // auto-generated number: a non-empty value in the employee-no column
    await expect(row.locator('[data-field="employee_no"]')).toHaveText(/\S+/)

    const list = await api.get<{ items: { id: number; name: string }[] }>(`/api/employees?name=${encodeURIComponent(name)}`)
    for (const e of list.items) employeeIds.push(e.id)
  })

  test('filter by department via the single cascader includes child departments', async ({ page }) => {
    const parent = await api.createDepartment(uniq('FDeptP'))
    const child = await api.createDepartment(uniq('FDeptC'), parent.id)
    deptIds.push(parent.id, child.id)
    const inChild = await api.createEmployee(uniq('InChild'), { main_department_id: child.id, department_ids: [child.id], primary_dept_id: child.id })
    const outside = await api.createEmployee(uniq('Outside'))
    employeeIds.push(inChild.id, outside.id)

    await page.goto('/employees')
    await expect(gridRow(page, outside.name)).toBeVisible()
    const filter = cascaderInput(page, t('common.label.department'))
    await filter.click()
    await cascaderRow(page, parent.name).click()
    // single mode: no checkbox/radio, selecting a parent keeps the popover open to narrow down
    await expect(page.getByRole('presentation').getByRole('checkbox')).toHaveCount(0)
    await page.keyboard.press('Escape')
    await expect(filter).toHaveValue(parent.name)
    await expect(gridRow(page, inChild.name)).toBeVisible()
    await expect(gridRow(page, outside.name)).toHaveCount(0)

    await page.getByLabel('clear').click()
    await expect(filter).toHaveValue('')
    await expect(gridRow(page, outside.name)).toBeVisible()
  })
})

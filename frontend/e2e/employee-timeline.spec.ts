import { expect, test, type Page } from '@playwright/test'
import { Api, cascaderInput, cascaderRow, gridRow, t, toast, uniq } from './helpers'

// A transfer does not overwrite the past: the day it is said to have happened is recorded, and the drawer can then
// say where the person was before it. That day is what makes a closed month correctable.
test.describe('employee history: a transfer keeps its day', () => {
  let api: Api
  let employeeId = 0
  const name = uniq('E2EHistory')
  const fromDept = uniq('E2E原部门')
  const toDept = uniq('E2E新部门')
  const projectName = uniq('E2E历史项目')

  test.beforeAll(async () => {
    api = await Api.create()
    const from = await api.createDepartment(fromDept)
    await api.createDepartment(toDept)
    const emp = await api.createEmployee(name, {
      hire_date: '2024-03-01', department_ids: [from.id], primary_dept_id: from.id,
    })
    employeeId = emp.id
    const client = await api.createClient(uniq('E2E历史客户'))
    const project = await api.createActiveProject(projectName, client.id)
    await api.post('/api/allocations/assignments', {
      employee_id: employeeId, project_id: project.id, join_date: '2024-04-01', allocation_pct: 60,
    })
  })
  test.afterAll(async () => {
    await api.del(`/api/employees/${employeeId}`).catch(() => {})
    await api.dispose()
  })

  const openEdit = async (page: Page) => {
    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(name)
    await gridRow(page, name).getByRole('button', { name: t('common.action.edit'), exact: true }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel(t('employee.field.name'), { exact: false }).first()).toHaveValue(name)
    return dialog
  }

  const openHistory = async (page: Page) => {
    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(name)
    await gridRow(page, name).locator('[data-field="display_title"]').click()
    const drawer = page.getByRole('dialog', { name: t('employee.drawer.title') })
    await drawer.getByRole('tab', { name: t('employee.drawer.tabHistory') }).click()
    return drawer
  }

  test('the edit asks for the day, records the move on it, and the drawer reads the two stretches back', async ({ page }) => {
    const dialog = await openEdit(page)
    const day = dialog.getByLabel(t('employee.field.effectiveDate'))
    await expect(day).toHaveValue(new Date().toISOString().slice(0, 10))

    await cascaderInput(dialog, t('common.label.department')).click()
    await cascaderRow(page, toDept).getByRole('checkbox').check()
    await cascaderRow(page, fromDept).getByRole('checkbox').uncheck()
    await page.keyboard.press('Escape')
    await day.fill('2024-09-01')
    await dialog.getByRole('button', { name: t('common.action.update') }).click()
    await expect(toast(page, t('employee.toast.updateSuccess'))).toBeVisible()

    const drawer = await openHistory(page)
    const postings = drawer.getByTestId('employee-timeline-postings')
    await expect(postings.getByRole('listitem')).toHaveCount(2)
    await expect(postings.getByRole('listitem').nth(0)).toContainText(fromDept)
    await expect(postings.getByRole('listitem').nth(0)).toContainText(`2024-03-01 — 2024-09-01`)
    await expect(postings.getByRole('listitem').nth(1)).toContainText(toDept)
    await expect(postings.getByRole('listitem').nth(1)).toContainText(`2024-09-01 — ${t('employee.timeline.ongoing')}`)

    const stays = drawer.getByTestId('employee-timeline-assignments')
    await expect(stays.getByRole('listitem')).toHaveCount(1)
    await expect(stays).toContainText(projectName)
    await expect(stays).toContainText('2024-04-01')
  })

  test('a day the record cannot tell apart is refused, and nothing moves', async ({ page }) => {
    const dialog = await openEdit(page)
    await dialog.getByLabel(t('employee.field.effectiveDate')).fill('2099-01-01')
    await dialog.getByRole('button', { name: t('common.action.update') }).click()
    // the answer names the field, and the dialog stays open so the day can be corrected
    await expect(toast(page, /生效日期/)).toBeVisible()
    await expect(dialog).toBeVisible()

    const record = await api.get<{ postings: { department_name: string; from: string; to: string | null }[] }>(
      `/api/employees/${employeeId}/timeline`)
    expect(record.postings).toHaveLength(2)
    expect(record.postings[0]).toMatchObject({ department_name: fromDept, from: '2024-03-01', to: '2024-09-01' })
    expect(record.postings[1]).toMatchObject({ department_name: toDept, from: '2024-09-01', to: null })
  })
})

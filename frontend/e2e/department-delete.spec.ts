import { expect, test, type Page } from '@playwright/test'
import { Api, t, uniq } from './helpers'

interface Node {
  id: number
  children?: Node[]
}

test.describe('deleting a department', () => {
  let api: Api
  const created: number[] = []
  const employees: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
  })
  test.afterAll(async () => {
    for (const id of employees) await api.del(`/api/employees/${id}`)
    for (const id of [...created].reverse()) await api.del(`/api/departments/${id}`)
    await api.dispose()
  })

  async function make(name: string, parent?: number) {
    const d = await api.createDepartment(name, parent)
    created.push(d.id)
    return d
  }

  async function exists(id: number) {
    const tree = await api.get<{ departments: Node[] }>('/api/departments/tree')
    const walk = (list: Node[]): boolean => list.some((n) => n.id === id || walk(n.children ?? []))
    return walk(tree.departments)
  }

  async function startDelete(page: Page, id: number) {
    await page.goto('/departments')
    await page.getByRole('tab', { name: t('org.tab.edit') }).click()
    const row = page.getByTestId(`dept-row-${id}`)
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: t('common.action.delete') }).click()
    return page.getByRole('dialog').filter({ hasText: t('deptSettings.delete.title') })
  }

  test('an empty department is deleted after a plain confirmation', async ({ page }) => {
    const d = await make(uniq('DelEmpty'))
    const dialog = await startDelete(page, d.id)
    await expect(dialog).toContainText(d.name)
    await dialog.getByRole('button', { name: t('common.action.delete') }).click()
    await expect.poll(() => exists(d.id)).toBe(false)
  })

  test('a department with people asks where they go, then moves them and deletes the department in one step', async ({ page }) => {
    const old = await make(uniq('DelOld'))
    const target = await make(uniq('DelNew'))
    const emp = await api.createEmployee(uniq('DelEmp'), { hire_date: '2024-02-01', department_ids: [old.id], primary_dept_id: old.id })
    employees.push(emp.id)

    const dialog = await startDelete(page, old.id)
    await expect(dialog).toContainText(t('deptSettings.delete.inUse', { name: old.name, members: 1, mappings: 0 }))
    const confirm = dialog.getByRole('button', { name: t('deptSettings.delete.confirmMove') })
    await expect(confirm).toBeDisabled() // no department to hand them to yet

    await dialog.getByLabel(t('deptSettings.delete.moveTo'), { exact: false }).click()
    await page.getByRole('option', { name: target.name }).click()
    await expect(confirm).toBeEnabled()
    await confirm.click()

    await expect.poll(() => exists(old.id)).toBe(false)
    // the person is in the new department, as their main one, and in nothing else
    const moved = await api.get<{ departments: { department_id: number; is_primary: boolean }[] }>(`/api/employees/${emp.id}`)
    expect(moved.departments).toHaveLength(1)
    expect(moved.departments[0]).toMatchObject({ department_id: target.id, is_primary: true })
  })

  test('a department with sub-departments cannot be deleted from the dialog', async ({ page }) => {
    const p = await make(uniq('DelParent'))
    await make(uniq('DelChild'), p.id)
    const dialog = await startDelete(page, p.id)
    await expect(dialog).toContainText(t('deptSettings.delete.hasChildren', { name: p.name }))
    await expect(dialog.getByRole('button', { name: t('common.action.delete') })).toBeDisabled()
    expect(await exists(p.id)).toBe(true)
  })
})

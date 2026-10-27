import { expect, test } from '@playwright/test'
import { Api, deptRowMenu, t, toast, uniq } from './helpers'

// The organization page: the tree on the left (managed in place), the people of the chosen department on the right.
test.describe('organization page', () => {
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

  test('choosing a department shows where it is in the tree, who leads it and the people in it', async ({ page }) => {
    const parent = await make(uniq('OrgTop'))
    const child = await make(uniq('OrgChild'), parent.id)
    const leader = await api.createEmployee(uniq('OrgLead'), { hire_date: '2024-02-01', department_ids: [child.id], primary_dept_id: child.id })
    employees.push(leader.id)
    await api.put(`/api/departments/${child.id}`, { leader_id: leader.id })

    await page.goto('/departments')
    // the tree counts the people, those of the sub-departments included
    const parentRow = page.getByTestId(`dept-row-${parent.id}`)
    await expect(parentRow).toContainText('1')
    await page.getByTestId(`dept-row-${child.id}`).click()

    await expect(page.getByText(`${parent.name} / ${child.name}`)).toBeVisible()
    await expect(page.getByText(`${t('deptSettings.field.leader')}: ${leader.name}`)).toBeVisible()
    await expect(page.getByRole('cell', { name: leader.name, exact: true })).toBeVisible()
  })

  test('adds a department at the top and a sub-department under it, then renames one, all in place', async ({ page }) => {
    const top = uniq('OrgNew')
    const sub = uniq('OrgSub')
    const renamed = uniq('OrgRen')

    await page.goto('/departments')
    await page.getByRole('button', { name: t('deptSettings.addRoot') }).click()
    let dialog = page.getByRole('dialog').filter({ hasText: t('deptSettings.dialog.add') })
    await dialog.getByLabel(t('deptSettings.field.name'), { exact: false }).fill(top)
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(toast(page, t('deptSettings.toast.createSuccess'))).toBeVisible()
    const topRow = page.getByRole('treeitem').filter({ hasText: top })
    await expect(topRow).toBeVisible()
    const topId = Number((await topRow.getAttribute('data-testid'))!.replace('dept-row-', ''))
    created.push(topId)

    await deptRowMenu(topRow, t('deptSettings.action.addChild'))
    dialog = page.getByRole('dialog').filter({ hasText: t('deptSettings.dialog.add') })
    await dialog.getByLabel(t('deptSettings.field.name'), { exact: false }).fill(sub)
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    const subRow = page.getByRole('treeitem').filter({ hasText: sub })
    await expect(subRow).toBeVisible()
    const subId = Number((await subRow.getAttribute('data-testid'))!.replace('dept-row-', ''))
    created.push(subId)
    const made = await api.get<{ parent_id?: number }>(`/api/departments/${subId}`)
    expect(made.parent_id).toBe(topId)

    await deptRowMenu(subRow, t('common.action.edit'))
    dialog = page.getByRole('dialog').filter({ hasText: t('deptSettings.dialog.edit') })
    await dialog.getByLabel(t('deptSettings.field.name'), { exact: false }).fill(renamed)
    await dialog.getByRole('button', { name: t('common.action.update') }).click()
    await expect(page.getByRole('treeitem').filter({ hasText: renamed })).toBeVisible()
    await expect.poll(async () => (await api.get<{ name: string }>(`/api/departments/${subId}`)).name).toBe(renamed)
  })

  test('there is no overview or edit tab any more: the tree is managed where it is shown', async ({ page }) => {
    await page.goto('/departments')
    await expect(page.getByRole('tree')).toBeVisible()
    await expect(page.getByRole('tab')).toHaveCount(0)
  })
})

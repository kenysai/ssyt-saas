import { expect, test, type Page } from '@playwright/test'
import { Api, gridRow, pickOption, t, uniq } from './helpers'

// Menu access (which entries a role sees) and data access (what it may read inside them) are set separately in
// the role editor, which warns when a shown menu would open to a page the role cannot read.
// This table starts on 20 rows; the helper is kept so a page big enough for every role is explicit.
async function showAllRoles(page: Page) {
  await page.getByRole('combobox', { name: /每页行数|Rows per page/ }).click()
  // antd's list items carry role="option" only on a hidden copy that takes no click; pickOption clicks the drawn item
  await pickOption(page, '100')
}

test.describe('role editor: menus and permissions', () => {
  let api: Api
  const roleIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of roleIds) await api.del(`/api/roles/${id}`)
    await api.dispose()
  })

  test('menus come from the sidebar list, and a menu without its data permission is flagged in the same dialog', async ({ page }) => {
    const code = uniq('e2erole').toLowerCase()
    const name = uniq('E2ERole')
    const role = await api.post<{ id: number }>('/api/roles', { code, name, menu_codes: ['menu:projects'], data_scope: 'all' })
    roleIds.push(role.id)

    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.roleList') }).click()
    await showAllRoles(page)
    // the table scrolls and draws only the rows in view; the new role is the last one
    // the rows live in the scrolling body, which is what the wheel has to sit on
    await page.locator('.ant-table-body, .ant-table-content').first().hover()
    await page.mouse.wheel(0, 5000)
    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: t('common.action.edit') }).click()

    const dialog = page.getByRole('dialog')
    // the menus offered are the sidebar's, including the settings menu that could not be granted before
    // exact: a permission is named 招聘系统设置, which a loose match also finds
    await expect(dialog.getByLabel(t('nav.systemSettings'), { exact: true })).toBeVisible()
    await expect(dialog.getByLabel(t('nav.tools'), { exact: true })).toBeVisible()
    await expect(dialog.getByLabel(t('nav.projects'), { exact: true })).toBeChecked()
    // shown, but the role cannot read projects: the menus and the permissions share one dialog, with no tabs
    const warning = dialog.getByText(t('role.warning.menuNeeds', { menu: t('nav.projects'), permissions: '查看项目' }))
    await expect(warning).toBeVisible()
    await expect(dialog.getByRole('tab')).toHaveCount(0)

    // ticking the permission in the same place clears the warning, and the save keeps it
    await dialog.getByLabel('查看项目', { exact: true }).check()
    await expect(warning).toHaveCount(0)
    await dialog.getByRole('button', { name: t('common.action.save') }).click()

    await expect.poll(async () => (await api.get<{ permission_codes: string[] }>(`/api/roles/${role.id}/permissions`)).permission_codes)
      .toEqual(['project:view'])
  })
  test('the department data scope is offered with what it limits, and a role that has it opens on it', async ({ page }) => {
    const name = uniq('E2EScoped')
    const role = await api.post<{ id: number }>('/api/roles', { code: uniq('e2escoped').toLowerCase(), name, menu_codes: [], data_scope: 'department' })
    roleIds.push(role.id)

    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.roleList') }).click()
    await showAllRoles(page)

    // creating: the three scopes are offered, and picking the department one says what it limits
    await page.getByRole('button', { name: t('role.action.create') }).click()
    const create = page.getByRole('dialog')
    await expect(create.getByRole('radio', { name: t('role.dataScope.all') })).toBeVisible()
    await expect(create.getByRole('radio', { name: t('role.dataScope.department') })).toBeVisible()
    await create.getByRole('radio', { name: t('role.dataScope.department') }).check()
    await expect(create.getByText(t('role.dataScope.departmentLimits'))).toBeVisible()
    await create.getByRole('button', { name: t('common.action.cancel') }).click()

    // a role that already has it opens with it chosen, with the same explanation
    // the rows live in the scrolling body, which is what the wheel has to sit on
    await page.locator('.ant-table-body, .ant-table-content').first().hover()
    await page.mouse.wheel(0, 5000)
    await gridRow(page, name).getByRole('button', { name: t('common.action.edit') }).click()
    const edit = page.getByRole('dialog')
    await expect(edit.getByRole('radio', { name: t('role.dataScope.department') })).toBeChecked()
    await expect(edit.getByText(t('role.dataScope.departmentLimits'))).toBeVisible()
  })

  test('the recruitment data scope is set apart from the data scope, and is saved', async ({ page }) => {
    const name = uniq('E2ERecruit')
    const role = await api.post<{ id: number }>('/api/roles', { code: uniq('e2erecruit').toLowerCase(), name, menu_codes: [], data_scope: 'all' })
    roleIds.push(role.id)

    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.roleList') }).click()
    await showAllRoles(page)
    // the rows live in the scrolling body, which is what the wheel has to sit on
    await page.locator('.ant-table-body, .ant-table-content').first().hover()
    await page.mouse.wheel(0, 5000)
    await gridRow(page, name).getByRole('button', { name: t('common.action.edit') }).click()
    const edit = page.getByRole('dialog')
    // all candidates until chosen otherwise
    await expect(edit.getByRole('radio', { name: t('role.recruitDataScope.all') })).toBeChecked()
    await edit.getByRole('radio', { name: t('role.recruitDataScope.own') }).check()
    await edit.getByRole('button', { name: t('common.action.save') }).click()
    await expect.poll(async () => (await api.get<{ items: { id: number; recruit_data_scope: string; data_scope: string }[] }>('/api/roles')).items.find((r) => r.id === role.id))
      .toMatchObject({ recruit_data_scope: 'own', data_scope: 'all' })
  })

  test('the project data scope is a second dimension, and the list reads it back', async ({ page }) => {
    const name = uniq('E2EProject')
    const role = await api.post<{ id: number }>('/api/roles', { code: uniq('e2eproject').toLowerCase(), name, menu_codes: [], data_scope: 'all' })
    roleIds.push(role.id)

    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.roleList') }).click()
    await showAllRoles(page)
    // the rows live in the scrolling body, which is what the wheel has to sit on
    await page.locator('.ant-table-body, .ant-table-content').first().hover()
    await page.mouse.wheel(0, 5000)
    const row = gridRow(page, name)
    await row.getByRole('button', { name: t('common.action.edit') }).click()

    // A hand-made role starts on the narrower one: the column has no "all", and people scope answers for people.
    const edit = page.getByRole('dialog')
    await expect(edit.getByRole('radio', { name: t('role.projectDataScope.own') })).toBeChecked()
    await expect(edit.getByRole('radio', { name: t('role.dataScope.all') })).toBeChecked()
    await edit.getByRole('radio', { name: t('role.projectDataScope.bu') }).check()
    await expect(edit.getByText(t('role.projectDataScope.buHint'))).toBeVisible()
    await edit.getByRole('button', { name: t('common.action.save') }).click()

    // Widening projects leaves people alone: the two scopes are saved independently.
    await expect.poll(async () => (await api.get<{ items: { id: number; project_data_scope: string; data_scope: string }[] }>('/api/roles')).items.find((r) => r.id === role.id))
      .toMatchObject({ project_data_scope: 'bu', data_scope: 'all' })
    await expect(row.getByText(t('role.projectDataScope.buShort'))).toBeVisible()
  })
})

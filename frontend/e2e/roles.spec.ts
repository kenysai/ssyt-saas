import { expect, test, type Page } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// Menu access (which entries a role sees) and data access (what it may read inside them) are set separately in
// the role editor, which warns when a shown menu would open to a page the role cannot read.
// The role table pages by 20 and the seeded roles alone nearly fill a page: show a page big enough for all of them.
async function showAllRoles(page: Page) {
  await page.getByRole('combobox', { name: /Rows per page/ }).click()
  await page.getByRole('option', { name: '50', exact: true }).click()
}

test.describe('role editor: menus and permissions', () => {
  let api: Api
  const roleIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of roleIds) await api.del(`/api/roles/${id}`)
    await api.dispose()
  })

  test('menus come from the sidebar list, a menu without its data permission is flagged, and the permission dialog has no menu tab', async ({ page }) => {
    const code = uniq('e2erole').toLowerCase()
    const name = uniq('E2ERole')
    const role = await api.post<{ id: number }>('/api/roles', { code, name, menu_codes: ['menu:projects'], data_scope: 'all' })
    roleIds.push(role.id)

    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.roleList') }).click()
    await showAllRoles(page)
    // the table scrolls and draws only the rows in view; the new role is the last one
    await page.getByRole('grid').hover()
    await page.mouse.wheel(0, 5000)
    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: t('common.action.edit') }).click()

    const dialog = page.getByRole('dialog')
    // the menus offered are the sidebar's, including the settings menu that could not be granted before
    await expect(dialog.getByLabel(t('nav.systemSettings'))).toBeVisible()
    await expect(dialog.getByLabel(t('nav.tools'))).toBeVisible()
    await expect(dialog.getByLabel(t('nav.projects'))).toBeChecked()
    // shown, but the role cannot read projects
    await expect(dialog.getByText(t('role.warning.menuNeeds', { menu: t('nav.projects'), permissions: '查看项目' }))).toBeVisible()
    await dialog.getByRole('button', { name: t('common.action.cancel') }).click()

    // give it the permission: the warning goes away; the dialog lists permissions only, no menu tab
    await row.getByRole('button', { name: t('role.action.permissions') }).click()
    const perms = page.getByRole('dialog')
    await expect(perms.getByRole('tab')).toHaveCount(0)
    await expect(perms.getByText(t('role.warning.menuNeeds', { menu: t('nav.projects'), permissions: '查看项目' }))).toBeVisible()
    await perms.getByLabel('查看项目').check()
    await expect(perms.getByText(t('role.warning.menuNeeds', { menu: t('nav.projects'), permissions: '查看项目' }))).toHaveCount(0)
    await perms.getByRole('button', { name: t('common.action.save') }).click()

    await expect.poll(async () => (await api.get<{ permission_codes: string[] }>(`/api/roles/${role.id}/permissions`)).permission_codes)
      .toEqual(['project:view'])
  })
  test('department data scope is not offered for a new choice, and a role that has it is shown with what it limits', async ({ page }) => {
    const name = uniq('E2EScoped')
    const role = await api.post<{ id: number }>('/api/roles', { code: uniq('e2escoped').toLowerCase(), name, menu_codes: [], data_scope: 'department' })
    roleIds.push(role.id)

    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.roleList') }).click()
    await showAllRoles(page)

    // creating: only "all data"
    await page.getByRole('button', { name: t('role.action.create') }).click()
    const create = page.getByRole('dialog')
    await expect(create.getByRole('radio', { name: t('role.dataScope.all') })).toBeVisible()
    await expect(create.getByRole('radio', { name: t('role.dataScope.department') })).toHaveCount(0)
    await create.getByRole('button', { name: t('common.action.cancel') }).click()

    // a role that already has it keeps it visible, with the warning
    await page.getByRole('grid').hover()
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
    await page.getByRole('grid').hover()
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
})

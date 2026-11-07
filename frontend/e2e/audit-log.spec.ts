import { expect, request, test, type Page } from '@playwright/test'
import { WEB_ORIGIN } from './env'
import { Api, BACKEND_URL, gridRow, t, uniq } from './helpers'

// 系统设置 → 审计日志. Events are written in batches (and a sign-in before its response), so a row that was just
// caused may take a moment: the specs refresh until it shows, and never sleep.

async function openAuditLog(page: Page) {
  await page.goto('/system-settings')
  await page.getByRole('button', { name: t('settings.nav.audit') }).click()
  await expect(page.getByRole('heading', { name: t('audit.title') })).toBeVisible()
}

async function pickOption(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label }).click()
  await page.getByRole('option', { name: option, exact: true }).click()
  await page.keyboard.press('Escape')
}

/** Action, resource, outcome and IP sit behind the toolbar's "more filters" button. */
async function pickMoreOption(page: Page, label: string, option: string) {
  const combo = page.getByRole('combobox', { name: label })
  if (!(await combo.isVisible())) await page.getByRole('button', { name: t('common.filter.more') }).click()
  await combo.click()
  await page.getByRole('option', { name: option, exact: true }).click()
  await page.keyboard.press('Escape')
}

/** The row whose action cell is exactly `action` (a plain text match would also catch the category 登录认证 and 登录失败). */
function rowWithAction(page: Page, action: string) {
  return page.getByRole('row').filter({ has: page.getByRole('gridcell', { name: action, exact: true }) })
}

/** Refreshes the list until `row` shows (the recorder writes in batches of up to half a second). */
async function untilVisible(page: Page, row: ReturnType<Page['getByRole']>) {
  await expect(async () => {
    await page.getByRole('button', { name: t('common.action.refresh') }).click()
    await expect(row).toBeVisible({ timeout: 1500 })
  }).toPass({ timeout: 20_000 })
}

test.describe('audit log viewer', () => {
  let api: Api
  const roleIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of roleIds) await api.del(`/api/roles/${id}`)
    await api.dispose()
  })

  test('a sign-out and a refused sign-in appear, and the detail drawer shows the request id', async ({ page }) => {
    const anon = await request.newContext({ baseURL: BACKEND_URL })
    // a made-up Passkey assertion: nobody is signed in, and the attempt is refused
    const refused = await anon.post('/api/auth/passkey/login/finish', { data: { challenge: 'no-such-challenge', assertion: { id: 'x' } } })
    expect(refused.status()).toBe(401)
    const refusedRequestId = refused.headers()['x-request-id']
    // the development login signs out like any other
    expect((await anon.post('/api/auth/logout', { headers: { Authorization: 'Bearer mock-dev-token' } })).ok()).toBe(true)
    await anon.dispose()

    await openAuditLog(page)
    await pickOption(page, t('audit.filter.category'), t('audit.category.auth'))
    const logoutRow = rowWithAction(page, t('audit.action.logout')).first()
    await untilVisible(page, logoutRow)
    await expect(logoutRow).toContainText(t('audit.outcome.success'))

    // the refused sign-in has no user, and the detail names the way it was tried and the id the server answered with
    await pickMoreOption(page, t('audit.filter.action'), t('audit.action.login_failed'))
    const failedRow = rowWithAction(page, t('audit.action.login_failed')).first()
    await untilVisible(page, failedRow)
    await expect(failedRow).toContainText(t('audit.anonymous'))
    await failedRow.click()
    const drawer = page.getByRole('dialog')
    await expect(drawer.getByText(t('audit.drawer.title'))).toBeVisible()
    await expect(drawer.getByText(refusedRequestId)).toBeVisible()
    await expect(drawer.getByLabel(t('audit.drawer.details'))).toContainText('"method": "passkey"')
  })

  test('a change shows with the object, the outcome and the user, and can be found by its path', async ({ page }) => {
    const role = await api.post<{ id: number }>('/api/roles', { code: uniq('audrole').toLowerCase(), name: uniq('AudRole'), menu_codes: [], data_scope: 'all' })
    roleIds.push(role.id)
    await api.put(`/api/roles/${role.id}/permissions`, { permission_codes: ['project:view'] })

    await openAuditLog(page)
    await page.getByRole('textbox', { name: t('audit.filter.keyword') }).fill(`/api/roles/${role.id}/permissions`)
    const row = gridRow(page, `${t('audit.resource.roles')} #${role.id}`)
    await untilVisible(page, row)
    await expect(row).toContainText(t('audit.action.update'))
    await expect(row).toContainText(t('audit.outcome.success'))
    await expect(row).toContainText('Developer')
    // the category is not a column (the filter has it); the detail does
    await row.click()
    await expect(page.getByRole('dialog').getByText(t('audit.category.security'), { exact: true })).toBeVisible()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.close') }).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)

    // a filter that excludes it: the list says so instead of staying blank
    await pickMoreOption(page, t('audit.filter.outcome'), t('audit.outcome.denied'))
    await expect(page.getByText(t('audit.empty'))).toBeVisible()
    await expect(row).toHaveCount(0)
  })

  test('the CSV export holds only the filtered rows, and exporting is itself recorded', async ({ page }) => {
    // something to export: a change to a role's permissions, which is a "security" event
    const role = await api.post<{ id: number }>('/api/roles', { code: uniq('audexp').toLowerCase(), name: uniq('AudExp'), menu_codes: [], data_scope: 'all' })
    roleIds.push(role.id)
    await api.put(`/api/roles/${role.id}/permissions`, { permission_codes: [] })

    await openAuditLog(page)
    await pickOption(page, t('audit.filter.category'), t('audit.category.security'))
    await page.getByRole('textbox', { name: t('audit.filter.keyword') }).fill(`/api/roles/${role.id}/permissions`)
    await untilVisible(page, rowWithAction(page, t('audit.action.update')))

    const downloading = page.waitForEvent('download')
    await page.getByRole('button', { name: t('audit.button.export') }).click()
    const download = await downloading
    expect(download.suggestedFilename()).toMatch(/^audit-events-\d{8}-\d{4}\.csv$/)
    const stream = await download.createReadStream()
    let csv = ''
    for await (const chunk of stream) csv += chunk.toString('utf8')
    const lines = csv.replace(/^\uFEFF/, '').trim().split('\n')
    expect(lines[0]).toMatch(/^id,occurred_at,category,action,outcome,/)
    // only what the filter shows: the changes to this role's permissions, nothing else
    expect(lines.length).toBeGreaterThan(1)
    for (const line of lines.slice(1)) {
      expect(line.split(',')[2]).toBe('security')
      expect(line).toContain(`/api/roles/${role.id}/permissions`)
    }

    // the export is an event of its own (written before the response, so it needs no wait)
    await page.getByRole('textbox', { name: t('audit.filter.keyword') }).fill('')
    await pickOption(page, t('audit.filter.category'), t('audit.category.export'))
    const row = rowWithAction(page, t('audit.action.export')).first()
    await untilVisible(page, row)
    await expect(row).toContainText(t('audit.resource.audit'))
  })

  test('pages go forward and back, and a range that cannot be asked for is not sent', async ({ page }) => {
    // enough events for a second page of 100 (identical reads are merged into one row, writes never are)
    const role = await api.post<{ id: number }>('/api/roles', { code: uniq('audpage').toLowerCase(), name: uniq('AudPage'), menu_codes: [], data_scope: 'all' })
    roleIds.push(role.id)
    for (let i = 0; i < 210; i++) await api.put(`/api/roles/${role.id}/permissions`, { permission_codes: [] })
    // the pages as the server sent them: ids of the rows on each, in order of arrival
    const pages: { cursor: string | null; ids: number[]; times: string[] }[] = []
    page.on('response', async (res) => {
      const url = new URL(res.url())
      if (url.pathname !== '/api/audit/events' || url.searchParams.get('page_size') !== '100') return
      const body = await res.json()
      pages.push({
        cursor: url.searchParams.get('cursor'),
        ids: body.data.items.map((e: { id: number }) => e.id),
        times: body.data.items.map((e: { occurred_at: string }) => e.occurred_at),
      })
    })
    await openAuditLog(page)
    await pickOption(page, t('audit.pageSize'), '100')
    await expect(page.getByText(t('audit.pageInfo', { page: 1, count: 100 }))).toBeVisible()
    await page.getByRole('button', { name: t('audit.button.next') }).click()
    await expect(page.getByText(new RegExp(t('audit.pageInfo', { page: 2, count: '\\d+' })))).toBeVisible()
    await page.getByRole('button', { name: t('audit.button.prev') }).click()
    await expect(page.getByText(t('audit.pageInfo', { page: 1, count: 100 }))).toBeVisible()

    await expect.poll(() => pages.length).toBeGreaterThanOrEqual(3)
    const [first, second] = pages
    expect(first.cursor).toBeNull()
    expect(second.cursor).not.toBeNull()
    expect(second.ids.length).toBeGreaterThan(0)
    expect(second.ids.filter((id) => first.ids.includes(id))).toEqual([]) // no row twice
    // newest first, so the second page's first row is no newer than the first page's last (ids are not the sort key)
    expect(new Date(second.times[0]).getTime()).toBeLessThanOrEqual(new Date(first.times[first.times.length - 1]).getTime())
    expect(pages[2].cursor).toBeNull() // back on the first page: asked for without a cursor again
    expect(pages[2].ids.slice(0, 1)).toEqual(first.ids.slice(0, 1))

    // a custom range over 92 days: said so, nothing is asked (from/to sit behind more filters)
    await pickOption(page, t('audit.filter.range'), t('audit.range.custom'))
    await page.getByRole('button', { name: t('common.filter.more') }).click()
    await page.getByLabel(t('audit.filter.from')).fill('2020-01-01T00:00')
    await expect(page.getByText(t('audit.error.rangeTooLong'))).toBeVisible()
    // the popover hides the toolbar from the accessibility tree
    await page.keyboard.press('Escape')
    await expect(page.getByRole('button', { name: t('audit.button.export') })).toBeDisabled()
  })
})

test.describe('who may open the audit log', () => {
  let api: Api
  const roleIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of roleIds) await api.del(`/api/roles/${id}`)
    await api.dispose()
  })

  /** The role list is paginated and ordered by id: the one just created is on the last page. */
  async function findRoleRow(page: Page, name: string) {
    const row = gridRow(page, name)
    const next = page.getByRole('button', { name: /下一页|Go to next page/ })
    for (let i = 0; i < 20 && (await row.count()) === 0; i++) {
      if (await next.isDisabled()) break
      await next.click()
    }
    return row
  }

  async function makeRole(prefix: string) {
    const code = uniq(prefix).toLowerCase()
    const name = uniq(prefix)
    const role = await api.post<{ id: number }>('/api/roles', { code, name, menu_codes: ['menu:system-settings'], data_scope: 'all' })
    roleIds.push(role.id)
    return { id: role.id, code, name }
  }

  async function asRole(browser: import('@playwright/test').Browser, code: string) {
    return browser.newContext({
      baseURL: WEB_ORIGIN,
      locale: 'zh-CN',
      storageState: {
        cookies: [],
        origins: [{
          origin: WEB_ORIGIN,
          localStorage: [
            { name: 'access_token', value: `mock-dev-token:${code}` },
            { name: 'refresh_token', value: 'mock-refresh-token' },
            { name: 'user', value: JSON.stringify({ user_id: `mock_${code}`, name: `Mock ${code}`, roles: [code] }) },
            { name: 'language', value: 'zh' },
          ],
        }],
      },
    })
  }

  test('a role without audit:view has no entry and no data; granting it in the role editor opens both', async ({ page, browser }) => {
    const role = await makeRole('audnone')
    const token = `Bearer mock-dev-token:${role.code}`
    const as = await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: token } })
    const anon = await request.newContext({ baseURL: BACKEND_URL })

    // without the permission: the settings page opens, the audit entry is not there, and the API refuses
    const before = await asRole(browser, role.code)
    const settings = await before.newPage()
    await settings.goto('/system-settings')
    // the page opens: the entries that need no permission are there (the users and the roles are the administrator's)
    await expect(settings.getByRole('button', { name: t('settings.nav.company') })).toBeVisible()
    await expect(settings.getByRole('button', { name: t('settings.nav.audit') })).toHaveCount(0)
    expect((await as.get('/api/audit/events')).status()).toBe(403)
    expect((await as.get('/api/audit/export')).status()).toBe(403)
    expect((await as.get('/api/audit/status')).status()).toBe(403)
    expect((await anon.get('/api/audit/events')).status()).toBe(401)
    await before.close()

    // the administrator grants it in the role editor, where the permission is listed under its own heading
    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.roleList') }).click()
    await page.getByRole('combobox', { name: /每页行数|Rows per page/ }).click()
    await page.getByRole('option', { name: '100', exact: true }).click()
    const roleRow = await findRoleRow(page, role.name)
    await expect(roleRow).toBeVisible()
    // a row opens the edit dialog, where menus and permissions are edited
    await roleRow.click()
    const perms = page.getByRole('dialog')
    await expect(perms.getByLabel('查看审计日志')).toBeVisible()
    await perms.getByLabel('查看审计日志').check()
    await perms.getByRole('button', { name: t('common.action.save') }).click()
    await expect.poll(async () => (await api.get<{ permission_codes: string[] }>(`/api/roles/${role.id}/permissions`)).permission_codes)
      .toEqual(['audit:view'])

    // with it: the entry shows, the log opens, and the API answers
    const after = await asRole(browser, role.code)
    const opened = await after.newPage()
    await openAuditLog(opened)
    await expect(opened.getByRole('button', { name: t('audit.button.export') })).toBeEnabled()
    expect((await as.get('/api/audit/events')).status()).toBe(200)
    await after.close()
    await as.dispose()
    await anon.dispose()
  })
})

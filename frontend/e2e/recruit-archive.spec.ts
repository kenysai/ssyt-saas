import { expect, request, test, type Browser } from '@playwright/test'
import * as XLSX from 'xlsx'
import { WEB_ORIGIN } from './env'
import { fakeAI } from './fake-ai'
import { Api, BACKEND_URL, gridRow, t, toast, uniq } from './helpers'

// The historical resume library: an administrator imports a sheet of old interview records and chooses which of its
// columns recruiters may see; a recruiter who then uploads a resume with the same phone number sees only those columns
// in the hit (and is told that more is kept back); a recruiter without the permission to read the library is not let in.
// The AI is the fake provider of the test backend.

const HR_TOKEN = 'mock-dev-token:hr'
const HR_STATE = {
  cookies: [],
  origins: [{
    origin: WEB_ORIGIN,
    localStorage: [
      { name: 'access_token', value: HR_TOKEN },
      { name: 'refresh_token', value: 'mock-refresh-token' },
      { name: 'user', value: JSON.stringify({ user_id: 'mock_hr', name: 'Mock HR', roles: ['hr'] }) },
      { name: 'language', value: 'zh' },
    ],
  }],
}

let phoneSeq = 0
const phone = () => `138${String(Date.now() + phoneSeq++).slice(-8)}`
const shortName = () => `E2E${Math.random().toString(36).slice(2, 6)}`
const resumeText = (name: string, tel: string) =>
  `姓名：${name}\n手机：${tel}\n邮箱：${name.toLowerCase()}@example.com\n工作经历：2018.03 - 至今 示例科技有限公司 高级后端工程师，负责订单系统的设计与开发，主导微服务拆分。\n教育经历：2010.09 - 2014.06 示例大学 计算机科学与技术 本科\n专业技能：Go、Redis、SQL。`
const txt = (name: string, tel: string) => ({ name: `${name}.txt`, mimeType: 'text/plain', buffer: Buffer.from(resumeText(name, tel)) })

const HEADERS = ['日期', '姓名', '电话', '岗位', '面试结果', '面试评价']
const SECRET = '内部评价：沟通有问题，不建议录用'

/** An .xlsx file with one sheet (the header on the third row, as the old sheets have it): one person and one row without a phone number. */
function sheetFile(filename: string, tel: string, name: string) {
  const rows = [['历史面试记录'], [], HEADERS, ['2023-05-06', name, tel, 'Go 后端工程师', '淘汰', SECRET], ['2023-05-07', '无号码者', '', 'Java', '通过', '无']]
  const book = XLSX.utils.book_new()
  XLSX.utils.book_append_sheet(book, XLSX.utils.aoa_to_sheet(rows), '内部简历')
  return { name: filename, mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', buffer: XLSX.write(book, { type: 'buffer', bookType: 'xlsx' }) as Buffer }
}

test.describe('historical resume library', () => {
  let api: Api
  const batchIds: string[] = []
  const jobIds: number[] = []
  const teamIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.beforeEach(async () => { await fakeAI.reset() })
  test.afterEach(async () => { await fakeAI.reset() })
  test.afterAll(async () => {
    for (const id of batchIds) await api.del(`/api/resume-archive/batches/${id}`)
    for (const id of jobIds) await api.del(`/api/jobs/${id}`)
    for (const id of teamIds) await api.del(`/api/project-teams/${id}`)
    await api.dispose()
  })

  async function vacancy() {
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id)
    jobIds.push(job.id)
    return { team, job }
  }

  /** The recruiter uploads a resume with this phone number and the dialog stops at the hit of the library. */
  async function uploadAsRecruiter(browser: Browser, tel: string) {
    const { team, job } = await vacancy()
    const context = await browser.newContext({ storageState: HR_STATE, locale: 'zh-CN', viewport: { width: 1440, height: 900 } })
    const page = await context.newPage()
    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.createCandidate') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('recruit.intake.upload.fileInput')).setInputFiles(txt(shortName(), tel))
    await dialog.getByRole('combobox', { name: /目标职位/ }).click()
    await page.getByRole('option', { name: `${team.name} - ${job.title}` }).click()
    await dialog.getByRole('button', { name: t('recruit.intake.upload.submit') }).click()
    await expect(dialog.getByText(t('recruit.intake.archive.title', { count: 1 }))).toBeVisible()
    return { page, dialog, context }
  }

  test('import a sheet, open one column to recruiters, and see a hit limited to it; then delete the batch', async ({ page, browser }) => {
    const tel = phone()
    const name = shortName()
    const file = sheetFile(`${uniq('History')}.xlsx`, tel, name)

    await page.goto('/hr/archive')
    await page.getByRole('button', { name: t('recruit.archiveLib.import.action') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('button', { name: t('recruit.archiveLib.import.start') })).toBeDisabled()
    await dialog.getByLabel(t('recruit.archiveLib.import.fileInput')).setInputFiles(file)
    await dialog.getByRole('button', { name: t('recruit.archiveLib.import.start') }).click()

    // the result: one person stored, the row without a phone number skipped, no column open yet
    await expect(dialog.getByText(t('recruit.archiveLib.import.done', { imported: 1, skipped: 1 }))).toBeVisible()
    await expect(dialog.getByRole('cell', { name: '内部简历' })).toBeVisible()
    for (const h of HEADERS) await expect(dialog.getByRole('checkbox', { name: h })).not.toBeChecked()
    await expect(dialog.getByRole('button', { name: t('recruit.archiveLib.public.save') })).toBeDisabled()

    // open two columns to recruiters
    await dialog.getByRole('checkbox', { name: '岗位', exact: true }).check()
    await dialog.getByRole('checkbox', { name: '日期', exact: true }).check()
    await dialog.getByRole('button', { name: t('recruit.archiveLib.public.save') }).click()
    await expect(toast(page, t('recruit.archiveLib.public.saved'))).toBeVisible()
    await expect(dialog).toHaveCount(0)

    const stats = await api.get<{ batches: { batch_id: string; filename: string; public_fields: string[]; row_count: number }[] }>('/api/resume-archive/stats')
    const batch = stats.batches.find((b) => b.filename === file.name)!
    expect(batch).toBeTruthy()
    batchIds.push(batch.batch_id)
    expect([...batch.public_fields].sort()).toEqual(['岗位', '日期'])
    expect(batch.row_count).toBe(1)
    const batchRow = page.getByTestId('archive-batch').filter({ hasText: file.name })
    await expect(batchRow.getByText(t('recruit.archiveLib.batch.somePublic', { count: 2, total: 6 }))).toBeVisible()

    // the administrator reads the whole record
    await page.getByPlaceholder(t('recruit.archiveLib.filter.search')).fill(tel)
    await page.getByPlaceholder(t('recruit.archiveLib.filter.search')).press('Enter')
    await expect(gridRow(page, name)).toBeVisible()
    // the whole row opens the record, with every column
    await gridRow(page, name).click()
    await expect(page.getByRole('dialog').getByText(SECRET)).toBeVisible()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.close') }).click()

    // the recruiter who uploads the same phone number sees the two public columns and the note, and not the rest
    const hr = await uploadAsRecruiter(browser, tel)
    await expect(hr.dialog.getByText('Go 后端工程师')).toBeVisible()
    await expect(hr.dialog.getByText('2023-05-06')).toBeVisible()
    await expect(hr.dialog.getByText(t('recruit.archiveLib.hiddenNote', { count: 4 }))).toBeVisible()
    await expect(hr.dialog.getByText(SECRET)).toHaveCount(0)
    await expect(hr.dialog.getByText('淘汰')).toHaveCount(0)
    await hr.dialog.getByRole('button', { name: t('recruit.intake.archive.giveUp') }).click()
    await hr.context.close()

    // opening a column from the batch settings changes the next hit at once
    await batchRow.getByRole('button', { name: `${t('recruit.archiveLib.batch.edit')} ${file.name}` }).click()
    const settings = page.getByRole('dialog')
    await settings.getByRole('checkbox', { name: '面试评价' }).check()
    await settings.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.archiveLib.batch.saved'))).toBeVisible()
    const hr2 = await uploadAsRecruiter(browser, tel)
    await expect(hr2.dialog.getByText(SECRET)).toBeVisible()
    await expect(hr2.dialog.getByText(t('recruit.archiveLib.hiddenNote', { count: 3 }))).toBeVisible()
    await hr2.dialog.getByRole('button', { name: t('recruit.intake.archive.giveUp') }).click()
    await hr2.context.close()

    // deleting the batch asks first, names the file and the rows, and the hit is gone
    await batchRow.getByRole('button', { name: `${t('common.action.delete')} ${file.name}` }).click()
    const confirm = page.getByRole('dialog', { name: t('recruit.archiveLib.batch.deleteTitle') })
    await expect(confirm).toContainText(t('recruit.archiveLib.batch.deleteConfirm', { file: file.name, count: 1 }))
    await confirm.getByRole('button', { name: t('common.action.delete') }).click()
    await expect(toast(page, t('recruit.archiveLib.batch.deleted', { count: 1 }))).toBeVisible()
    await expect(batchRow).toHaveCount(0)
    const after = await api.get<{ batches: { batch_id: string }[] }>('/api/resume-archive/stats')
    expect(after.batches.map((b) => b.batch_id)).not.toContain(batch.batch_id)
  })

  test('a batch nobody opened a column of shows recruiters the note and no content', async ({ browser }) => {
    const tel = phone()
    const file = sheetFile(`${uniq('Closed')}.xlsx`, tel, shortName())
    const res = await api.raw().post('/api/resume-archive/import', { multipart: { file } })
    expect(res.status()).toBe(201)
    const imported = (await res.json()) as { data: { batch_id: string; imported: number } }
    batchIds.push(imported.data.batch_id)
    expect(imported.data.imported).toBe(1)

    const hr = await uploadAsRecruiter(browser, tel)
    await expect(hr.dialog.getByText(t('recruit.archiveLib.hiddenNote', { count: 6 }))).toBeVisible()
    await expect(hr.dialog.getByText('Go 后端工程师')).toHaveCount(0)
    await expect(hr.dialog.getByText(SECRET)).toHaveCount(0)
    await hr.context.close()
  })

  test('importing the same file twice is refused, and says so', async ({ page }) => {
    const file = sheetFile(`${uniq('Twice')}.xlsx`, phone(), shortName())
    const first = await api.raw().post('/api/resume-archive/import', { multipart: { file } })
    expect(first.status()).toBe(201)
    batchIds.push(((await first.json()) as { data: { batch_id: string } }).data.batch_id)

    await page.goto('/hr/archive')
    await page.getByRole('button', { name: t('recruit.archiveLib.import.action') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('recruit.archiveLib.import.fileInput')).setInputFiles(file)
    await dialog.getByRole('button', { name: t('recruit.archiveLib.import.start') }).click()
    await expect(toast(page, t('recruit.message.archiveDuplicateFile'))).toBeVisible()
    await expect(dialog.getByRole('button', { name: t('recruit.archiveLib.import.start') })).toBeEnabled()
  })
})

test.describe('historical resume library without the permission', () => {
  let admin: Api
  test.beforeAll(async () => { admin = await Api.create() })
  test.afterAll(async () => { await admin.dispose() })

  test('the menu does not list the library, the page turns the user away, and the server refuses every route', async ({ browser }) => {
    // the system HR role holds recruit:archive-view (000207), so use a role of its own that does not
    const code = uniq('archnone').toLowerCase()
    const role = await admin.post<{ id: number }>('/api/roles', { code, name: uniq('ArchNone'), menu_codes: ['menu:hr'], data_scope: 'all' })
    await admin.put(`/api/roles/${role.id}/permissions`, { permission_codes: ['recruit:view'] })
    const context = await browser.newContext({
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
    const page = await context.newPage()
    const hrApi = new Api(await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: `Bearer mock-dev-token:${code}` } }))

    // both entries sit in the talent group: open it, or the absence of the library proves nothing
    await page.goto('/hr/pool')
    await expect(page.getByRole('button', { name: t('nav.hrPool') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.hrArchive') })).toHaveCount(0)

    await page.goto('/hr/archive')
    await expect(page.getByText(t('common.error.noAccess'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('recruit.archiveLib.import.action') })).toHaveCount(0)

    const raw = hrApi.raw()
    expect((await raw.get('/api/resume-archive')).status()).toBe(403)
    expect((await raw.get('/api/resume-archive/stats')).status()).toBe(403)
    expect((await raw.post('/api/resume-archive/purge-expired')).status()).toBe(403)
    expect((await raw.post('/api/resume-archive/import', { multipart: { file: sheetFile('x.xlsx', phone(), 'x') } })).status()).toBe(403)
    expect((await raw.delete('/api/resume-archive/batches/none')).status()).toBe(403)

    await hrApi.dispose()
    await context.close()
    await admin.del(`/api/roles/${role.id}`)
  })
})

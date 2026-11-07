import { expect, request, test, type Page } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { WEB_ORIGIN } from './env'
import { fakeAI } from './fake-ai'
import { Api, BACKEND_URL, gridRow, t, toast, uniq } from './helpers'

// The resume intake with the AI: a resume file goes up, the stream shows the cleaning master working, the person is
// stored at once and the analysis master scores them in the background (the real worker of the test backend, the fake AI
// provider as the model). Nothing here reaches a real AI.

const SCAN = path.resolve(process.cwd(), '../backend/internal/pkg/resumetext/testdata/golden/scanned-image-only.pdf')
let phoneSeq = 0
const phone = () => `139${String(Date.now() + phoneSeq++).slice(-8)}`
// the fake AI finds the name and the phone number in the text; the name is 2 to 8 characters
const shortName = () => `E2E${Math.random().toString(36).slice(2, 6)}`
const resumeText = (name: string, tel: string) =>
  `姓名：${name}\n手机：${tel}\n邮箱：${name.toLowerCase()}@example.com\n工作经历：2018.03 - 至今 示例科技有限公司 高级后端工程师，负责订单系统的设计与开发，主导微服务拆分。\n教育经历：2010.09 - 2014.06 示例大学 计算机科学与技术 本科\n专业技能：Go、Redis、SQL。`
const txt = (name: string, tel: string) => ({ name: `${name}.txt`, mimeType: 'text/plain', buffer: Buffer.from(resumeText(name, tel)) })

test.describe('resume intake with the AI', () => {
  let api: Api
  const jobIds: number[] = []
  const teamIds: number[] = []
  const names: string[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.beforeEach(async () => { await fakeAI.reset() })
  test.afterEach(async () => { await fakeAI.reset() })
  test.afterAll(async () => {
    for (const n of names) {
      const found = await api.get<{ items: { id: number }[] }>(`/api/candidates?keyword=${n}`).catch(() => ({ items: [] }))
      for (const c of found.items) await api.purgeCandidate(c.id)
    }
    for (const id of jobIds) await api.del(`/api/jobs/${id}`)
    for (const id of teamIds) await api.del(`/api/project-teams/${id}`)
    await api.dispose()
  })

  async function vacancy() {
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id, { job_description: '岗位要求：\n必备条件：1. 本科及以上\n加分项：有微服务经验' })
    jobIds.push(job.id)
    return { team, job }
  }

  async function chooseJob(page: Page, dialogLabel: RegExp, team: string, job: string) {
    await page.getByRole('dialog').getByRole('combobox', { name: dialogLabel }).click()
    await page.getByRole('option', { name: `${team} - ${job}` }).click()
  }

  async function findCandidate(name: string) {
    return (await api.get<{ items: { id: number; name: string; phone: string; analysis_status: string; ai_match_score: number; resume_file_name: string | null; has_resume_file: boolean }[] }>(`/api/candidates?keyword=${name}`)).items[0]
  }

  test('upload a resume, watch the stream, see the analysis turn into a score, hover for the assessment, read it in the drawer and score again', async ({ page }) => {
    const { team, job } = await vacancy()
    const name = shortName()
    names.push(name)
    // the cleaning master is slow enough to be seen working, the analysis master slow enough to be seen "analysing"
    await fakeAI.setMode('clean', 'slow', 1, 1500)
    await fakeAI.setMode('analyze', 'slow', 1, 3500)

    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.createCandidate') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('recruit.intake.upload.title'))).toBeVisible()
    // nothing can start without the file and the job
    await expect(dialog.getByRole('button', { name: t('recruit.intake.upload.submit') })).toBeDisabled()
    await dialog.getByLabel(t('recruit.intake.upload.fileInput')).setInputFiles(txt(name, phone()))
    await chooseJob(page, /目标职位/, team.name, job.title)
    await dialog.getByRole('button', { name: t('recruit.intake.upload.submit') }).click()

    // the stream: the cleaning master is at work, and the dialog cannot be closed meanwhile
    await expect(dialog.getByText(t('recruit.intake.upload.running'))).toBeVisible()
    await expect(dialog.getByRole('status')).toBeVisible()
    await expect(dialog.getByRole('button', { name: t('common.action.close') })).toBeDisabled()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeVisible()

    // stored at once; the analysis goes on in the background
    await expect(dialog.getByText(new RegExp(`^候选人 #\\d+ ${name} 已入库$`))).toBeVisible({ timeout: 20_000 })
    await expect(dialog.getByText(t('recruit.intake.upload.savedAnalyzing', { name }))).toBeVisible()
    expect(await fakeAI.count('clean')).toBe(1)

    // the list: "analysing" first, and by itself the score
    await dialog.getByRole('button', { name: t('recruit.intake.upload.done') }).click()
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await expect(gridRow(page, name).getByText(t('recruit.status.analysisAnalyzing'))).toBeVisible()
    await expect(gridRow(page, name).getByText('78', { exact: true })).toBeVisible({ timeout: 25_000 })
    expect(await fakeAI.count('analyze')).toBe(1)

    // the hover card
    await page.mouse.move(5, 5) // the pointer must come onto the chip: a chip that appeared under it does not open
    await gridRow(page, name).getByText('78', { exact: true }).hover()
    await expect(page.getByText(t('recruit.intake.hover.title', { name }))).toBeVisible()
    await expect(page.getByText('五年以上后端开发经验')).toBeVisible()
    await expect(page.getByText(t('recruit.intake.hover.overall', { score: 78 }))).toBeVisible()
    await page.mouse.move(0, 0)

    // the stored person: the file is kept, the phone and name come from the cleaning master
    const stored = await findCandidate(name)
    expect(stored).toMatchObject({ analysis_status: 'done', ai_match_score: 78, has_resume_file: true, resume_file_name: `${name}.txt` })

    // the drawer: the AI tab with the verdict on the must-have conditions, and the rescore through the stream
    await page.getByRole('button', { name }).first().click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name }) })
    await expect(drawer.getByText(t('recruit.intake.mandatory.badgePass'))).toBeVisible()
    await drawer.getByRole('tab', { name: t('recruit.drawer.ai') }).click()
    await expect(drawer.getByText('五年以上后端开发经验')).toBeVisible()
    await expect(drawer.getByRole('row', { name: /本科以上学历/ })).toBeVisible()
    await drawer.getByRole('button', { name: t('recruit.intake.eval.rescore') }).click()
    await expect(toast(page, t('recruit.intake.eval.rescoreDone'))).toBeVisible({ timeout: 20_000 })
    expect(await fakeAI.count('analyze')).toBe(2)

    // the resume tab: the structure the AI read, the original text, and the file to download
    await drawer.getByRole('tab', { name: t('recruit.drawer.resume') }).click()
    await expect(drawer.getByText('示例科技有限公司').first()).toBeVisible()
    await expect(drawer.getByText('智能风控平台')).toBeVisible()
    const download = page.waitForEvent('download')
    await drawer.getByRole('button', { name: t('recruit.intake.resume.download') }).click()
    expect((await download).suggestedFilename()).toBe(`${name}.txt`)
  })

  test('the same phone number is not stored twice, and the dialog says who has it', async ({ page }) => {
    const { team, job } = await vacancy()
    const name = shortName()
    const tel = phone()
    names.push(name)
    const first = await api.raw().post('/api/candidates/upload-stream', {
      multipart: { file: txt(name, tel), job_id: String(job.id) },
    })
    expect(first.ok()).toBe(true)
    await first.text() // the stream ends when the candidate is stored
    const stored = await findCandidate(name)
    expect(stored).toBeTruthy()

    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.createCandidate') }).click()
    const dialog = page.getByRole('dialog')
    const other = shortName()
    await dialog.getByLabel(t('recruit.intake.upload.fileInput')).setInputFiles({ name: 'again.txt', mimeType: 'text/plain', buffer: Buffer.from(resumeText(other, tel)) })
    await chooseJob(page, /目标职位/, team.name, job.title)
    await dialog.getByRole('button', { name: t('recruit.intake.upload.submit') }).click()
    await expect(dialog.getByText(t('recruit.intake.dedup.exists'))).toBeVisible({ timeout: 20_000 })
    await expect(dialog.getByText(t('recruit.intake.dedup.existing', { id: stored.id, name }))).toBeVisible()
    // nothing new was stored
    expect((await api.get<{ items: unknown[] }>(`/api/candidates?keyword=${other}`)).items).toHaveLength(0)
  })

  test('a failing cleaning master does not lose the resume: it is stored from its original text, with a warning', async ({ page }) => {
    const { team, job } = await vacancy()
    const name = shortName()
    names.push(name)
    await fakeAI.setMode('clean', 'error', 0)
    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.createCandidate') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('recruit.intake.upload.fileInput')).setInputFiles(txt(name, phone()))
    await chooseJob(page, /目标职位/, team.name, job.title)
    await dialog.getByRole('button', { name: t('recruit.intake.upload.submit') }).click()
    await expect(dialog.getByText(t('recruit.message.aiCleanFailed'))).toBeVisible({ timeout: 40_000 })
    await expect(dialog.getByText(new RegExp(`^候选人 #\\d+ ${name} 已入库$`))).toBeVisible()
    // stored, with the phone number taken from the text by pattern, and no invented score
    await expect.poll(async () => (await findCandidate(name))?.phone ?? '', { timeout: 20_000 }).toMatch(/^139\d{8}$/)
  })

  // Refuse the scan deterministically with or without local PDF rendering tools: if rendered, vision returns no text.
  test('a scanned PDF that cannot be read is refused with the reason, and nothing is stored', async ({ page }) => {
    const { team, job } = await vacancy()
    await fakeAI.setMode('vision', 'empty')
    const before = await api.get<{ total: number }>('/api/candidates')
    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.createCandidate') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('recruit.intake.upload.fileInput')).setInputFiles({ name: 'scan.pdf', mimeType: 'application/pdf', buffer: fs.readFileSync(SCAN) })
    await chooseJob(page, /目标职位/, team.name, job.title)
    await dialog.getByRole('button', { name: t('recruit.intake.upload.submit') }).click()
    await expect(dialog.getByText(t('recruit.message.resumeUnreadable'))).toBeVisible({ timeout: 20_000 })
    await expect(dialog.getByText(t('recruit.intake.upload.finished'))).toBeVisible()
    expect(await fakeAI.count('clean')).toBe(0)
    expect((await api.get<{ total: number }>('/api/candidates')).total).toBe(before.total)
    // the way back to the form: the file is still chosen, so another file or the job can be changed
    await dialog.getByRole('button', { name: t('recruit.intake.upload.back') }).click()
    await expect(dialog.getByText('scan.pdf')).toBeVisible()
    await expect(dialog.getByRole('button', { name: t('recruit.intake.upload.submit') })).toBeEnabled()
  })

  test('batch import of two files: the progress, the log in words, the counts and the best candidates', async ({ page }) => {
    const { team, job } = await vacancy()
    const a = shortName()
    const b = shortName()
    names.push(a, b)
    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.batchImport') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('recruit.intake.batch.title'))).toBeVisible()
    await dialog.getByLabel(t('recruit.intake.batch.fileInput')).setInputFiles([txt(a, phone()), txt(b, phone())])
    await expect(dialog.getByText(t('recruit.intake.batch.selected', { count: 2, size: '' }).split(' · ')[0], { exact: false })).toBeVisible()
    // the target job: the first open job is the default, pick this spec's own
    await dialog.getByRole('combobox', { name: /目标职位/ }).click()
    await page.getByRole('option', { name: `${team.name} - ${job.title}` }).click()
    await dialog.getByRole('button', { name: t('recruit.intake.batch.start') }).click()

    // done: both stored, the log tells it in words, the top list names them
    await expect(dialog.getByText(t('recruit.intake.batch.topTitle'))).toBeVisible({ timeout: 60_000 })
    await expect(dialog.getByTestId('batch-success')).toHaveText('2')
    await expect(dialog.getByTestId('batch-dup')).toHaveText('0')
    await expect(dialog.getByTestId('batch-fail')).toHaveText('0')
    const log = dialog.getByRole('log')
    await expect(log).toContainText(a)
    await expect(log).toContainText(b)
    await expect(log).toContainText(t('recruit.intake.batchLog.batch_finished', { success: 2, dup: 0, fail: 0 }))
    await expect(dialog.getByRole('button', { name: new RegExp(`打开候选人 (${a}|${b})`) })).toHaveCount(2)

    // the people are in the database with their files, and open from the report
    const first = await findCandidate(a)
    expect(first).toMatchObject({ has_resume_file: true })
    await dialog.getByRole('button', { name: `打开候选人 ${a}` }).click()
    await expect(page.getByRole('dialog', { name: t('recruit.drawer.title', { name: a }) })).toBeVisible()
  })

  test('the batch with a duplicate phone number counts it as skipped, not as a failure', async ({ page }) => {
    const { team, job } = await vacancy()
    const a = shortName()
    const tel = phone()
    names.push(a)
    const first = await api.raw().post('/api/candidates/upload-stream', { multipart: { file: txt(a, tel), job_id: String(job.id) } })
    await first.text()
    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.batchImport') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('recruit.intake.batch.fileInput')).setInputFiles([txt(shortName(), tel)])
    await dialog.getByRole('combobox', { name: /目标职位/ }).click()
    await page.getByRole('option', { name: `${team.name} - ${job.title}` }).click()
    await dialog.getByRole('button', { name: t('recruit.intake.batch.start') }).click()
    await expect(dialog.getByText(t('recruit.intake.batch.topTitle'))).toBeVisible({ timeout: 60_000 })
    await expect(dialog.getByTestId('batch-success')).toHaveText('0')
    await expect(dialog.getByTestId('batch-dup')).toHaveText('1')
    await expect(dialog.getByTestId('batch-fail')).toHaveText('0')
    await expect(dialog.getByRole('log')).toContainText(`手机号 ${tel}`)
  })
})

test.describe('the AI settings of the recruitment', () => {
  let api: Api
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    await api.raw().delete('/api/recruit/settings/ai_clean_model')
    await api.raw().delete('/api/recruit/settings/ai_vision_model')
    await api.raw().delete('/api/recruit/settings/ai_clean_temperature')
    await api.raw().delete('/api/recruit/settings/prompt_clean_master')
    await api.dispose()
  })

  test('an administrator sets and resets the vision model, a temperature and a prompt, and a refused value says why', async ({ page }) => {
    await page.goto('/hr/settings')
    await expect(page.getByText(t('recruit.intake.settings.masters'))).toBeVisible()
    // nothing is set: the page says the empty vision model is the environment's, and the path is not called off
    const vision = page.getByTestId('param-ai_vision_model')
    await expect(vision.getByText(t('recruit.intake.settings.fallsBackTo', { model: 'fake-model' }))).toBeVisible()
    await expect(page.getByText(t('recruit.intake.settings.visionOff'))).toHaveCount(0)
    // the model is picked from the gateway's list (the fake AI's default one), and saved
    await page.getByLabel(t('recruit.intake.settings.label.ai_vision_model')).click()
    await expect(page.getByRole('option', { name: 'claude-sonnet-5' })).toBeVisible()
    await expect(page.getByRole('option', { name: 'gpt-image-1' })).toHaveCount(0) // not a chat model: left out
    await page.getByRole('option', { name: 'deepseek-v4-flash' }).click()
    await expect(toast(page, t('recruit.intake.settings.saved'))).toBeVisible()
    await expect.poll(async () => (await api.get<{ values: Record<string, string> }>('/api/recruit/settings')).values.ai_vision_model).toBe('deepseek-v4-flash')

    // a number out of range is refused, the box goes back, and the reason is in words
    const temp = page.getByLabel(t('recruit.intake.settings.label.ai_clean_temperature'))
    await temp.fill('9')
    await temp.press('Tab')
    await expect(toast(page, t('recruit.message.settingInvalid', { key: t('recruit.intake.settings.label.ai_clean_temperature') }))).toBeVisible()
    await expect(temp).toHaveValue('0.2')
    await temp.fill('0.4')
    await temp.press('Tab')
    await expect.poll(async () => (await api.get<{ values: Record<string, string> }>('/api/recruit/settings')).values.ai_clean_temperature).toBe('0.4')

    // a prompt without "JSON" is refused; with it, saved; then put back to the default after the question
    const label = t('recruit.intake.settings.label.prompt_clean_master')
    const card = page.getByTestId('prompt-prompt_clean_master')
    await card.getByRole('button', { name: t('recruit.intake.settings.edit') }).first().click()
    const box = page.getByRole('textbox', { name: label })
    const original = await box.inputValue()
    await box.fill('这个提示词没有要求格式')
    await card.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.message.settingInvalid', { key: label }))).toBeVisible()
    await box.fill(`${original}\n（E2E 追加一行，输出 JSON）`)
    await card.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.intake.settings.saved'))).toBeVisible()
    await card.getByRole('button', { name: t('recruit.intake.settings.resetDefault') }).click()
    await page.getByRole('dialog', { name: t('recruit.intake.settings.resetTitle') }).getByRole('button', { name: t('recruit.intake.settings.resetDefault') }).click()
    await expect(toast(page, t('recruit.intake.settings.resetDone'))).toBeVisible()
    await expect.poll(async () => (await api.get<{ overridden: string[] }>('/api/recruit/settings')).overridden).not.toContain('prompt_clean_master')

    // the vision model back to empty (its own reset button: the last "reset" of the page, after the temperature's)
    await page.getByTestId('param-ai_vision_model').getByRole('button', { name: t('recruit.intake.settings.resetDefault') }).click()
    await expect.poll(async () => (await api.get<{ overridden: string[] }>('/api/recruit/settings')).overridden).not.toContain('ai_vision_model')
  })

  test('a model can be typed by hand, and clearing it uses the default again', async ({ page }) => {
    await page.goto('/hr/settings')
    const box = page.getByLabel(t('recruit.intake.settings.label.ai_clean_model'))
    await box.fill('typed-clean-model')
    await box.press('Tab')
    await expect(toast(page, t('recruit.intake.settings.saved'))).toBeVisible()
    await expect.poll(async () => (await api.get<{ values: Record<string, string> }>('/api/recruit/settings')).values.ai_clean_model).toBe('typed-clean-model')
    await box.fill('')
    await box.press('Tab')
    await expect.poll(async () => (await api.get<{ overridden: string[] }>('/api/recruit/settings')).overridden).not.toContain('ai_clean_model')
  })
})

test.describe('the AI settings without the permission', () => {
  test.use({
    storageState: {
      cookies: [],
      origins: [{
        origin: WEB_ORIGIN,
        localStorage: [
          { name: 'access_token', value: 'mock-dev-token:hr' },
          { name: 'refresh_token', value: 'mock-refresh-token' },
          { name: 'user', value: JSON.stringify({ user_id: 'mock_hr', name: 'Mock HR', roles: ['hr'] }) },
          { name: 'language', value: 'zh' },
        ],
      }],
    },
  })

  test('HR sees no entry for them in the menu, the address says there is no access, and the API refuses with 403', async ({ page }) => {
    // the settings entry sits in the setup group: open that group first, or its absence proves nothing
    await page.goto('/hr/jobs')
    await expect(page.getByRole('button', { name: t('nav.hrTeams') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('nav.hrSettings') })).toHaveCount(0)
    await page.goto('/hr/settings')
    await expect(page.getByText(t('common.error.noAccessDetail'))).toBeVisible()
    const hr = await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: 'Bearer mock-dev-token:hr' } })
    expect((await hr.get('/api/recruit/settings')).status()).toBe(403)
    await hr.dispose()
  })
})

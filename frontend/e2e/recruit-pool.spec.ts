import { expect, request, test, type Page } from '@playwright/test'
import { WEB_ORIGIN } from './env'
import { Api, BACKEND_URL, gridRow, modalDialog, selectControl, pickOption, t, toast, uniq } from './helpers'

// The talent pool: put a person away with the reserve fields, edit them, find the person on the pool page, take them
// out to a vacancy; and find people for a vacancy from the pool, several at a time. The people and the vacancies are made
// through the API with names that belong to the spec; nothing here depends on another spec.

interface Stats { total: number; monthly_new: number; monthly_activated: number }
interface Candidate { id: number; name: string; current_status: string; candidate_scope: string; job_id: number | null; reserve_direction: string | null; reserve_tags: string[] | null; reserve_note: string | null; reserved_at: string | null }

test.describe('talent pool', () => {
  let api: Api
  const candidateIds: number[] = []
  const jobIds: number[] = []
  const teamIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id)
    for (const id of jobIds) await api.del(`/api/jobs/${id}`)
    for (const id of teamIds) await api.del(`/api/project-teams/${id}`)
    await api.dispose()
  })

  async function vacancy(extra: Record<string, unknown> = {}) {
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id, extra)
    jobIds.push(job.id)
    return { team, job }
  }
  const stats = () => api.get<Stats>('/api/candidates/pool-stats')
  const candidate = (id: number) => api.get<Candidate>(`/api/candidates/${id}`)
  const drawerOf = (page: Page, name: string) => page.getByRole('dialog', { name: t('recruit.drawer.title', { name }) })

  async function toPool(id: number, extra: Record<string, unknown> = {}) {
    await api.post(`/api/candidates/${id}/to-pool`, { reason: '暂无编制', direction: '后端', tags: [], note: '', ...extra })
  }

  test('put a candidate in the pool, edit the reserve fields, activate them to a vacancy', async ({ page }) => {
    const { job } = await vacancy()
    const person = await api.createCandidate(uniq('Pool'), { job_id: job.id })
    candidateIds.push(person.id)
    const before = await stats()

    // from the candidate list: open the record and put the person away
    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(person.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await expect(gridRow(page, person.name)).toBeVisible()
    await page.getByRole('button', { name: person.name, exact: true }).click()
    let drawer = drawerOf(page, person.name)
    await expect(drawer).toBeVisible()
    await drawer.getByRole('button', { name: t('recruit.action.toPool') }).click()
    const dialog = modalDialog(page) // the one on top: the drawer under it is still in the accessibility tree
    await dialog.getByRole('combobox', { name: t('recruit.field.direction') }).click()
    await pickOption(page, '前端')
    await dialog.getByRole('combobox', { name: t('recruit.field.reserveReason') }).click()
    await pickOption(page, '薪资未谈拢')
    await dialog.getByLabel(t('recruit.field.tags')).fill('React，Vue')
    await dialog.getByLabel(t('recruit.field.poolNote')).fill('沟通顺畅')
    await dialog.getByRole('button', { name: t('recruit.action.toPool') }).click()
    await expect(toast(page, t('recruit.toast.poolSuccess'))).toBeVisible()

    const stored = await candidate(person.id)
    expect(stored.candidate_scope).toBe('pool')
    expect(stored.job_id).toBeNull()
    expect(stored.reserve_direction).toBe('前端')
    expect(stored.reserve_tags).toEqual(['React', 'Vue'])
    const reservedAt = stored.reserved_at
    expect(reservedAt).toBeTruthy()

    // the pool page: the person is there with the reserve fields, and the figures moved
    await page.goto('/hr/pool')
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).fill(person.name)
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).press('Enter')
    const row = gridRow(page, person.name)
    await expect(row).toBeVisible()
    await expect(row.getByText('React')).toBeVisible()
    await expect(row.getByText('沟通顺畅')).toBeVisible()
    await expect(row.getByText(t('recruit.pool.today'))).toBeVisible()
    await expect(page.getByText(t('recruit.pool.stat.total'))).toContainText(`${before.total + 1}`)
    await expect(page.getByText(t('recruit.pool.stat.monthNew'))).toContainText(`${before.monthly_new + 1}`)

    // edit the reserve fields: the direction, the tags and the note, and not when it was put away
    await page.getByRole('button', { name: person.name, exact: true }).click()
    drawer = drawerOf(page, person.name)
    await expect(drawer.getByText('React', { exact: true })).toBeVisible()
    await drawer.getByRole('button', { name: t('recruit.pool.edit.action') }).click()
    const edit = modalDialog(page) // over the candidate drawer, which is a dialog too
    await expect(edit.getByRole('button', { name: t('common.action.save') })).toBeDisabled()
    await edit.getByRole('combobox', { name: t('recruit.field.direction') }).click()
    await pickOption(page, '后端')
    await edit.getByLabel(t('recruit.field.tags')).fill('Go，K8s')
    await edit.getByLabel(t('recruit.field.poolNote')).fill('改为后端方向')
    await edit.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.pool.edit.saved'))).toBeVisible()
    await expect(drawer.getByText('K8s', { exact: true })).toBeVisible()
    await expect(drawer.getByText(t('recruit.pool.noteLine', { note: '改为后端方向' }), { exact: true })).toBeVisible()
    // and the change is on the timeline of the record
    await expect(drawer.getByTestId('timeline-event').filter({ hasText: '前端 → 后端' })).toBeVisible()

    const edited = await candidate(person.id)
    expect(edited.reserve_direction).toBe('后端')
    expect(edited.reserve_tags).toEqual(['Go', 'K8s'])
    expect(edited.reserve_note).toBe('改为后端方向')
    expect(edited.reserved_at).toBe(reservedAt) // when the person was put away does not move

    // activate to the vacancy from the record: the person leaves the pool and is under review for the vacancy
    await drawer.getByRole('button', { name: t('recruit.action.activate') }).click()
    const activate = modalDialog(page)
    await activate.getByRole('radio', { name: job.title, exact: true }).click() // the vacancies are the choices
    await activate.getByRole('button', { name: t('recruit.action.activate') }).click()
    await expect(toast(page, t('recruit.toast.activateSuccess'))).toBeVisible()

    const active = await candidate(person.id)
    expect(active.candidate_scope).toBe('pipeline')
    expect(active.current_status).toBe('待审')
    expect(active.job_id).toBe(job.id)
    expect(active.reserve_direction).toBeNull()

    await drawer.getByRole('button', { name: t('common.action.close') }).click()
    await expect(gridRow(page, person.name)).toHaveCount(0)
    const after = await stats()
    expect(after.monthly_activated).toBe(before.monthly_activated + 1)
    expect(after.total).toBe(before.total)
    await expect(page.getByText(t('recruit.pool.stat.monthActivated'))).toContainText(`${after.monthly_activated}`)
  })

  test('filter the pool by the direction and take a person out to the recycle bin', async ({ page }) => {
    const back = await api.createCandidate(uniq('Back'))
    const front = await api.createCandidate(uniq('Front'))
    candidateIds.push(back.id, front.id)
    await toPool(back.id, { direction: '后端' })
    await toPool(front.id, { direction: '前端' })

    await page.goto('/hr/pool')
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).fill('E2E')
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).press('Enter')
    await expect(gridRow(page, back.name)).toBeVisible()
    await expect(gridRow(page, front.name)).toBeVisible()
    await selectControl(page, t('recruit.field.direction')).click()
    await pickOption(page, '前端')
    await expect(gridRow(page, front.name)).toBeVisible()
    await expect(gridRow(page, back.name)).toHaveCount(0)

    // taking a person out says that the record goes to the recycle bin
    await page.getByRole('button', { name: `${t('recruit.pool.remove')} ${front.name}` }).click()
    const confirm = page.getByRole('dialog')
    await expect(confirm).toContainText(t('recruit.pool.removeConfirm', { name: front.name }))
    await confirm.getByRole('button', { name: t('recruit.pool.remove') }).click()
    await expect(toast(page, t('recruit.toast.deleteSuccess'))).toBeVisible()
    await expect(gridRow(page, front.name)).toHaveCount(0)
    const trashed = await api.get<{ items: { id: number }[] }>(`/api/candidates/trash?keyword=${front.name}`)
    expect(trashed.items.map((c) => c.id)).toContain(front.id)
  })

  test('the pool page tells an empty search from the empty pool', async ({ page }) => {
    await page.goto('/hr/pool')
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).fill(uniq('Nobody'))
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).press('Enter')
    await expect(page.getByText(t('recruit.pool.emptyFiltered'))).toBeVisible()
  })

  test('find people for a vacancy from the pool, take two of them to it, and see the answer for each', async ({ page }) => {
    const { job } = await vacancy({ title: uniq('Find'), job_description: '后端开发，Go', base_location: '杭州' })
    const best = await api.createCandidate(uniq('Best'), { base_city: '杭州' })
    const other = await api.createCandidate(uniq('Other'))
    const gone = await api.createCandidate(uniq('Gone'))
    candidateIds.push(best.id, other.id, gone.id)
    await toPool(best.id, { direction: '后端', tags: ['Go'] })
    await toPool(other.id, { direction: '后端' })
    await toPool(gone.id, { direction: '后端' })

    await page.goto('/hr/jobs')
    await page.getByRole('button', { name: `${t('recruit.pool.find.action')} ${job.title}` }).click()
    // its title changes with the stage, so the dialog is found by its role alone
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('recruit.pool.find.ruleNote'))).toBeVisible()
    await dialog.getByPlaceholder(t('recruit.pool.find.filter.keyword')).fill('E2E')
    await expect(dialog.getByRole('checkbox', { name: t('recruit.pool.find.select', { name: best.name }) })).toBeVisible()
    // the better fit (direction, city and a tag the vacancy mentions) comes first. The box takes its name from
    // the hidden label of its id (antd's Checkbox has no aria-label), so the order is read through that label.
    const names = await dialog.getByRole('checkbox').evaluateAll((boxes) => boxes.map((box) => document.querySelector(`label[for="${box.id}"]`)?.textContent ?? ''))
    expect(names.indexOf(t('recruit.pool.find.select', { name: best.name }))).toBeLessThan(names.indexOf(t('recruit.pool.find.select', { name: other.name })))

    await dialog.getByRole('checkbox', { name: t('recruit.pool.find.select', { name: best.name }) }).check()
    await dialog.getByRole('checkbox', { name: t('recruit.pool.find.select', { name: gone.name }) }).check()
    await expect(dialog.getByText(t('recruit.pool.find.selectedSummary', { count: 2, max: 20 }))).toBeVisible()
    // somebody else takes one of them first: the other one is still activated
    await api.del(`/api/candidates/${gone.id}`)
    await dialog.getByRole('button', { name: t('recruit.pool.find.next') }).click()
    await expect(dialog.getByText(t('recruit.pool.find.confirmTitle', { count: 2, job: job.title }))).toBeVisible()
    await dialog.getByRole('button', { name: t('recruit.pool.find.submit') }).click()

    await expect(dialog.getByText(t('recruit.pool.find.resultCount', { count: 2 }))).toBeVisible()
    const results = dialog.getByTestId('activation-result')
    await expect(results.filter({ hasText: best.name }).getByText(t('recruit.pool.find.result.success'), { exact: true })).toBeVisible()
    await expect(results.filter({ hasText: gone.name }).getByText(t('recruit.pool.find.result.outOfScope'), { exact: true })).toBeVisible()

    const activated = await candidate(best.id)
    expect(activated.candidate_scope).toBe('pipeline')
    expect(activated.current_status).toBe('待审')
    expect(activated.job_id).toBe(job.id)
    expect((await candidate(other.id)).candidate_scope).toBe('pool')
    await dialog.getByRole('button', { name: t('recruit.pool.find.done') }).click()
  })

  test('a vacancy that has stopped hiring offers no search, and the server refuses to activate to it', async ({ page }) => {
    const { job } = await vacancy()
    const person = await api.createCandidate(uniq('Late'))
    candidateIds.push(person.id)
    await toPool(person.id)
    await api.put(`/api/jobs/${job.id}`, { status: '已结束' })
    await page.goto('/hr/jobs')
    await expect(gridRow(page, job.title)).toBeVisible()
    await expect(page.getByRole('button', { name: `${t('recruit.pool.find.action')} ${job.title}` })).toHaveCount(0)
    const res = await api.raw().post(`/api/candidates/${person.id}/recommend`, { data: { job_id: job.id } })
    expect(res.status()).toBe(409)
    expect((await candidate(person.id)).candidate_scope).toBe('pool')
  })
})

// 招聘是团队工作：系统 HR 角色看到管理员放进池子里的人，两人的列表是同一批人（000224）。
const HR_TOKEN = 'mock-dev-token:hr'
test.describe('talent pool shared by every recruiter', () => {
  test.use({
    storageState: {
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
    },
  })

  let admin: Api
  let hr: Api
  const ids: number[] = []
  test.beforeAll(async () => {
    admin = await Api.create()
    hr = new Api(await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: `Bearer ${HR_TOKEN}` } }))
  })
  test.afterAll(async () => {
    for (const id of ids) await admin.purgeCandidate(id)
    await admin.dispose()
    await hr.dispose()
  })

  test('HR sees the pool people the administrator put away, on the list and in the figures', async ({ page }) => {
    const mine = await hr.createCandidate(uniq('HrPool'))
    const theirs = await admin.createCandidate(uniq('AdminPool'))
    ids.push(mine.id, theirs.id)
    await hr.post(`/api/candidates/${mine.id}/to-pool`, { reason: '暂无编制', direction: '后端', tags: [], note: '' })
    await admin.post(`/api/candidates/${theirs.id}/to-pool`, { reason: '暂无编制', direction: '后端', tags: [], note: '' })

    await page.goto('/hr/pool')
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).fill('E2E')
    await page.getByPlaceholder(t('recruit.pool.filter.keyword')).press('Enter')
    await expect(gridRow(page, mine.name)).toBeVisible()
    await expect(gridRow(page, theirs.name)).toBeVisible()

    // 同一个池子：两个人的接口回答里都有这两个人（关键词 E2E 只命中本用例造的数据）
    const poolNames = async (who: Api) => (await who.get<{ items: { name: string }[] }>('/api/candidates?scope=pool&keyword=E2E&page_size=100')).items.map((i) => i.name)
    for (const who of [hr, admin]) {
      expect(await poolNames(who)).toEqual(expect.arrayContaining([mine.name, theirs.name]))
    }
    // 数字也是同一个：共享之后没有"谁的池子"之分。两次读数之间若有别的用例往池子里放人，
    // 只差先后，等它稳定下来再比，而不是把断言放宽。
    await expect
      .poll(async () => {
        const own = await hr.get<Stats>('/api/candidates/pool-stats')
        const all = await admin.get<Stats>('/api/candidates/pool-stats')
        return own.total - all.total
      })
      .toBe(0)
  })
})

import { devices, expect, test, type Browser, type Page } from '@playwright/test'
import { WEB_ORIGIN } from './env'
import { Api, gridRow, pickOption, t, toast, uniq } from './helpers'

interface Company { id: number; name: string; display_name: string; version: number; offer_payroll_bank: string; offer_internship_clause: string; offer_valid_days: number | null; offer_documents: string; hr_phone: string }
interface Offer { id: number; status: string; position: string; salary_value: number | null; candidate_decided_at: string | null; has_signature: boolean; rejection_reason: string | null; link_locked: boolean; company_snapshot: { display_name: string; payroll_bank: string } | null }
interface Candidate { id: number; name: string; phone: string }

// The day it is in Beijing, `plus` days on: what the overview reckons its risks from.
const beijing = (plus = 0) => {
  const [y, m, d] = new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Shanghai' }).split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d + plus)).toISOString().slice(0, 10)
}

test.describe('offers: from the company settings to the candidate\'s signature', () => {
  let api: Api
  const candidateIds: number[] = []
  const workplaceIds: number[] = []
  const companyIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id) // the offers go with them
    for (const id of workplaceIds) await api.del(`/api/workplaces/${id}`)
    for (const id of companyIds) await api.del(`/api/companies/${id}`)
    await api.dispose()
  })

  async function makeCompany(prefix: string, extra: Record<string, unknown> = {}) {
    const name = uniq(prefix)
    const c = await api.post<Company>('/api/companies', {
      name, employee_no_prefix: 'O', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false, display_name: `${name}科技`, ...extra,
    })
    companyIds.push(c.id)
    return c
  }
  async function makeCandidate(prefix: string) {
    const c = await api.createCandidate(uniq(prefix))
    candidateIds.push(c.id)
    return c as Candidate
  }
  /** An offer sent and, when `accepted`, marked accepted by HR with that start day: no UI involved. */
  async function sentOffer(candidateId: number, companyId: number, extra: Record<string, unknown> = {}) {
    const o = await api.post<Offer>(`/api/candidates/${candidateId}/offers`, { company_id: companyId, position: '后端工程师', salary_value: 18000, onboard_date: beijing(30), ...extra })
    return api.post<Offer>(`/api/candidates/${candidateId}/offers/${o.id}/send`, {})
  }
  async function linkOf(candidateId: number, offerId: number) {
    return (await api.post<{ link: string }>(`/api/candidates/${candidateId}/offers/${offerId}/generate-link`, {})).link
  }
  const offersOf = (candidateId: number) => api.get<Offer[]>(`/api/candidates/${candidateId}/offers`)

  /** A candidate's own phone, a new browser context with no login, as a phone. */
  async function asCandidate(browser: Browser) {
    const context = await browser.newContext({ ...devices['iPhone 13'], baseURL: WEB_ORIGIN, locale: 'zh-CN' })
    return { context, page: await context.newPage() }
  }
  const digitsInput = (page: Page) => page.getByLabel(t('recruit.label.offerLink.digitsLabel'))

  async function openDrawer(page: Page, c: Candidate) {
    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(c.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await page.getByRole('button', { name: c.name, exact: true }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: c.name }) })
    await drawer.getByRole('tab', { name: t('recruit.drawer.offer') }).click()
    return drawer
  }

  test('the company clauses are kept in the company settings, and the offer made from them, opened by the candidate on a phone, signed and accepted, shows everywhere', async ({ page, context, browser }) => {
    // 1. the company: its own clauses are entered in the settings (a company-specific sentence is never written by the product)
    const name = uniq('Co')
    const display = `${name}科技`
    await page.goto('/system-settings')
    await page.getByText(t('settings.nav.company'), { exact: true }).first().click()
    await page.getByRole('button', { name: t('company.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('company.field.name')).fill(name)
    await dialog.getByLabel(t('company.field.displayName')).fill(display)
    await dialog.getByLabel(t('company.field.hrPhone')).fill('021-5555-0100')
    await dialog.getByLabel(t('company.field.offerPayrollBank')).fill('示例银行')
    await dialog.getByLabel(t('company.field.offerInternshipClause')).fill('见习期内双方均可终止劳动关系。')
    await dialog.getByLabel(t('company.field.offerValidDays')).fill('3')
    await dialog.getByLabel(t('company.field.offerDocuments')).fill('居民身份证\n毕业证')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('company.toast.createSuccess'))).toBeVisible()
    const co = (await api.get<Company[]>('/api/companies')).find((c) => c.name === name)!
    companyIds.push(co.id)
    expect(co).toMatchObject({ display_name: display, hr_phone: '021-5555-0100', offer_payroll_bank: '示例银行', offer_valid_days: 3, offer_documents: '居民身份证\n毕业证' })

    // a workplace brings its address and defaults only when it is picked
    const wp = await api.post<{ id: number; name: string }>('/api/workplaces', {
      company_id: co.id, name: uniq('Wp'), type: 'own', address: '示例市软件路 1 号', offer_salary_structure: '基本工资60%+绩效40%', offer_social_insurance_note: '入职当月缴纳', is_active: true,
    })
    workplaceIds.push(wp.id)

    // 2. the offer, in the drawer: the form starts empty
    const cand = await makeCandidate('Cand')
    const drawer = await openDrawer(page, cand)
    await drawer.getByRole('button', { name: t('recruit.action.offerCreate') }).click()
    for (const label of [t('recruit.field.offer.salary_structure'), t('recruit.field.offer.work_location'), t('recruit.field.offer.social_insurance_note'), t('recruit.field.offer.benefits'), t('recruit.field.offer.work_hours')]) {
      await expect(drawer.getByLabel(label)).toHaveValue('')
    }
    // nothing is sent until the required fields are there
    await drawer.getByRole('button', { name: t('recruit.action.offerPreview'), exact: true }).click()
    await expect(drawer.getByText(t('recruit.label.offer.salaryRequired'))).toBeVisible()
    await expect(drawer.getByText(t('recruit.label.offer.dateRequired'))).toBeVisible()
    expect(await offersOf(cand.id)).toHaveLength(0)

    await drawer.getByRole('combobox', { name: new RegExp(t('recruit.field.offer.company_id')) }).click()
    await pickOption(page, `${display} · ${name}`)
    await drawer.getByRole('combobox', { name: new RegExp(t('recruit.field.offer.workplace_id')) }).click()
    await pickOption(page, wp.name)
    await expect(drawer.getByLabel(t('recruit.field.offer.work_location'))).toHaveValue('示例市软件路 1 号')
    await expect(drawer.getByLabel(t('recruit.field.offer.salary_structure'))).toHaveValue('基本工资60%+绩效40%')
    await drawer.getByLabel(t('recruit.field.offer.position')).fill('后端工程师')
    await drawer.getByLabel(new RegExp(t('recruit.field.offer.salary_value'))).fill('18000')
    await drawer.getByLabel(new RegExp(t('recruit.field.offer.onboard_date'))).fill(beijing(30))
    await drawer.getByRole('button', { name: t('recruit.action.offerPreview'), exact: true }).click()

    // the preview is the letter: the company's clauses, and none of anybody else's
    const letter = drawer.locator('.offer-letter')
    await expect(letter).toContainText(`已经顺利通过${display}`)
    await expect(letter).toContainText('见习期内双方均可终止劳动关系。')
    await expect(letter).toContainText('a. 居民身份证')
    await expect(letter).toContainText('c. 示例银行储蓄卡')
    await expect(letter).toContainText('我们未在此 Offer 发出后 3 日内收到确认入职的回复。')
    await expect(letter).toContainText('021-5555-0100')
    await expect(letter).not.toContainText('江苏')
    await expect(letter).not.toContainText('无锡')
    expect(await offersOf(cand.id)).toHaveLength(0) // a preview makes nothing

    // 3. confirm: made, sent, the link made and copied
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await drawer.getByRole('button', { name: t('recruit.action.offerConfirmCreate') }).click()
    const card = drawer.getByTestId('offer-card')
    await expect(card.getByText(t('recruit.status.offerSent'), { exact: true })).toBeVisible()
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('/public/offer/')
    const text = await page.evaluate(() => navigator.clipboard.readText())
    expect(text).toContain(`${cand.name} 您好！恭喜您通过${display}的面试`)
    expect(text).toContain('（offer3日内有效）')
    const link = /\/public\/offer\/[\w-]+/.exec(text)![0]
    const [offer] = await offersOf(cand.id)
    expect(offer).toMatchObject({ status: '已发出', position: '后端工程师', salary_value: 18000 })
    expect(offer.company_snapshot).toMatchObject({ display_name: display, payroll_bank: '示例银行' })

    // 4. the candidate, on a phone, with no login
    const phone = await asCandidate(browser)
    await phone.page.goto(link)
    await expect(phone.page.getByRole('heading', { name: display })).toBeVisible()
    await expect(phone.page.getByText(cand.phone.slice(0, 3))).toBeVisible()
    await digitsInput(phone.page).fill('0000')
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkView') }).click()
    await expect(phone.page.getByText(t('recruit.message.offerPhoneMismatch', { remaining: 4 }))).toBeVisible()
    await digitsInput(phone.page).fill(cand.phone.slice(3, 7))
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkView') }).click()
    await expect(phone.page.getByRole('heading', { name: '录 用 通 知 书' })).toBeVisible()
    expect(phone.page.url()).not.toContain(cand.phone.slice(3, 7)) // the digits are never in the address
    await expect(phone.page.locator('.offer-letter')).toContainText('见习期内双方均可终止劳动关系。')
    // no app chrome: nothing of the menu
    await expect(phone.page.getByText(t('nav.hr'))).toHaveCount(0)

    // an empty pad is refused; a drawn signature is taken
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkSign') }).click()
    await phone.page.getByRole('button', { name: t('recruit.action.offerSignConfirm') }).click()
    await expect(toast(phone.page, t('recruit.message.offerSignatureInvalid'))).toBeVisible()
    const canvas = phone.page.locator('canvas')
    // the pad zooms in with its dialog and takes touches only once it has landed
    await expect(canvas).toHaveCSS('pointer-events', 'auto')
    const box = (await canvas.boundingBox())!
    await phone.page.mouse.move(box.x + 30, box.y + 50)
    await phone.page.mouse.down()
    for (let i = 1; i <= 25; i++) await phone.page.mouse.move(box.x + 30 + i * 6, box.y + 50 + Math.sin(i / 2) * 30)
    await phone.page.mouse.up()
    await phone.page.getByRole('button', { name: t('recruit.action.offerSignConfirm') }).click()
    await expect(phone.page.getByText(t('recruit.label.offerLink.doneAcceptTitle'))).toBeVisible()
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkReread') }).click()
    await expect(phone.page.getByRole('img', { name: '候选人签名' })).toBeVisible()
    await phone.context.close()

    // 5. back at HR: accepted, signed, and the candidate is waiting to start
    await page.reload()
    const drawer2 = await openDrawer(page, cand)
    await expect(drawer2.getByTestId('offer-card').getByText(t('recruit.label.offer.signedByCandidate'))).toBeVisible()
    const [done] = await offersOf(cand.id)
    expect(done).toMatchObject({ status: '已接受', has_signature: true })
    expect(done.candidate_decided_at).toBeTruthy()
    const after = await api.get<{ current_status: string }>(`/api/candidates/${cand.id}`)
    expect(after.current_status).toBe('待入职')

    // 6. and the overview of people waiting to start has them, with the start day 30 days off
    await page.goto('/hr/onboarding')
    await page.getByPlaceholder(t('recruit.filter.onboardingKeyword')).fill(cand.name)
    await page.getByPlaceholder(t('recruit.filter.onboardingKeyword')).press('Enter')
    const row = gridRow(page, cand.name)
    await expect(row).toBeVisible()
    await expect(row).toContainText(beijing(30))
    await expect(row).toContainText(t('recruit.label.onboarding.dayLeft', { days: 30 }))
  })

  test('a wrong phone five times locks the link with the HR phone shown; a new link from HR works', async ({ browser }) => {
    const co = await makeCompany('CoLock', { hr_phone: '021-7777-0000' })
    const cand = await makeCandidate('Lock')
    const offer = await sentOffer(cand.id, co.id)
    const link = await linkOf(cand.id, offer.id)

    const phone = await asCandidate(browser)
    await phone.page.goto(link)
    for (const left of [4, 3, 2, 1]) {
      await digitsInput(phone.page).fill('0000')
      await phone.page.getByRole('button', { name: t('recruit.action.offerLinkView') }).click()
      await expect(phone.page.getByText(t('recruit.message.offerPhoneMismatch', { remaining: left }))).toBeVisible()
    }
    await digitsInput(phone.page).fill('0000')
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkView') }).click()
    await expect(phone.page.getByRole('heading', { name: t('recruit.label.offerLink.lockedTitle') })).toBeVisible()
    await expect(phone.page.getByText(t('recruit.label.offerLink.hrPhone', { phone: '021-7777-0000' }))).toBeVisible()

    // the right digits do not open a locked link, even on a fresh load
    await phone.page.reload()
    await digitsInput(phone.page).fill(cand.phone.slice(3, 7))
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkView') }).click()
    await expect(phone.page.getByRole('heading', { name: t('recruit.label.offerLink.lockedTitle') })).toBeVisible()
    expect((await offersOf(cand.id))[0].link_locked).toBe(true)

    // HR makes a new link: the old one is dead, the new one opens
    const fresh = await linkOf(cand.id, offer.id)
    await phone.page.goto(link)
    await expect(phone.page.getByRole('heading', { name: t('recruit.label.offerLink.invalidTitle') })).toBeVisible()
    await phone.page.goto(fresh)
    await digitsInput(phone.page).fill(cand.phone.slice(3, 7))
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkView') }).click()
    await expect(phone.page.getByRole('heading', { name: '录 用 通 知 书' })).toBeVisible()
    await phone.context.close()
  })

  test('a link that does not exist says so; an expired one says so and asks for a new link', async ({ browser }) => {
    const phone = await asCandidate(browser)
    // a well-formed token nobody was ever given
    await phone.page.goto(`/public/offer/${'A'.repeat(43)}`)
    await expect(phone.page.getByRole('heading', { name: t('recruit.label.offerLink.invalidTitle') })).toBeVisible()
    await expect(phone.page.getByText(t('recruit.label.offerLink.invalidText'))).toBeVisible()

    // an expired link: the server answers 410 (its own tests make one expire; a real one needs seven days)
    await phone.page.route('**/api/offer-link/*/meta', (route) =>
      route.fulfill({ status: 410, contentType: 'application/json', json: { success: false, error: { code: 'RECRUIT_OFFER_LINK_EXPIRED', message: 'x', details: null } } }))
    await phone.page.goto(`/public/offer/${'B'.repeat(43)}`)
    await expect(phone.page.getByRole('heading', { name: t('recruit.label.offerLink.expiredTitle') })).toBeVisible()
    await expect(phone.page.getByText(t('recruit.label.offerLink.expiredText'))).toBeVisible()
    await phone.context.close()
  })

  test('declining through the link records the reason, rejects the candidate, and HR sees it', async ({ page, browser }) => {
    const co = await makeCompany('CoDecl')
    const cand = await makeCandidate('Decl')
    const offer = await sentOffer(cand.id, co.id)
    const link = await linkOf(cand.id, offer.id)

    const phone = await asCandidate(browser)
    await phone.page.goto(link)
    await digitsInput(phone.page).fill(cand.phone.slice(3, 7))
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkView') }).click()
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkDeclineStart') }).click()
    const confirm = phone.page.getByRole('button', { name: t('recruit.action.offerLinkDecline') })
    await expect(confirm).toBeDisabled()
    await phone.page.getByRole('button', { name: t('recruit.label.offerReasonLocationFactor') }).click()
    await phone.page.getByLabel(t('recruit.label.offerLink.declineNote')).fill('通勤太远')
    await confirm.click()
    await expect(phone.page.getByText(t('recruit.label.offerLink.doneDeclineTitle'))).toBeVisible()
    // the letter stays readable, as an archive
    await phone.page.getByRole('button', { name: t('recruit.action.offerLinkReread') }).click()
    await expect(phone.page.getByText(t('recruit.label.offerLink.declinedArchive'))).toBeVisible()
    await expect(phone.page.getByRole('button', { name: t('recruit.action.offerLinkSign') })).toHaveCount(0)
    await phone.context.close()

    const [declined] = await offersOf(cand.id)
    expect(declined).toMatchObject({ status: '已拒绝', rejection_reason: '地点因素' })
    expect((await api.get<{ current_status: string; rejection_reason: string }>(`/api/candidates/${cand.id}`))).toMatchObject({ current_status: '淘汰', rejection_reason: '候选人婉拒Offer' })

    const drawer = await openDrawer(page, cand)
    const card = drawer.getByTestId('offer-card')
    await expect(card.getByText(t('recruit.label.offer.rejectedReason', { reason: t('recruit.label.offerReasonLocationFactor') }))).toBeVisible()
    await expect(card.getByText('通勤太远')).toBeVisible()
  })

  test('HR marks an offer as declined with a reason and moves the candidate to rejected, and as accepted for another', async ({ page }) => {
    const co = await makeCompany('CoHr')
    const a = await makeCandidate('HrA')
    const b = await makeCandidate('HrB')
    await sentOffer(a.id, co.id)
    await sentOffer(b.id, co.id)

    const drawerA = await openDrawer(page, a)
    const cardA = drawerA.getByTestId('offer-card')
    await cardA.getByRole('button', { name: t('recruit.action.offerMarkRejected') }).click()
    const panel = drawerA.getByRole('group', { name: t('recruit.label.offer.rejectTitle') })
    await panel.getByRole('checkbox').check()
    await expect(panel.getByRole('button', { name: t('recruit.action.offerRejectConfirm') })).toBeDisabled()
    await panel.getByRole('combobox').click()
    await pickOption(page, t('recruit.label.offerReasonCompetitor'))
    await panel.getByRole('button', { name: t('recruit.action.offerRejectConfirm') }).click()
    // the buttons of a sent offer are gone once it is decided (the word "declined" is also on one of them, so it proves nothing)
    await expect(cardA.getByRole('button', { name: t('recruit.action.offerMarkRejected') })).toHaveCount(0)
    await expect.poll(async () => (await offersOf(a.id))[0].status).toBe('已拒绝')
    await expect.poll(async () => api.get<{ current_status: string; rejection_reason: string }>(`/api/candidates/${a.id}`)).toMatchObject({ current_status: '淘汰', rejection_reason: '竞争对手' })

    const drawerB = await openDrawer(page, b)
    await drawerB.getByTestId('offer-card').getByRole('button', { name: t('recruit.action.offerMarkAccepted') }).click()
    await page.getByRole('dialog', { name: t('recruit.dialog.offer.acceptTitle') }).getByRole('button', { name: t('recruit.dialog.offer.acceptConfirm') }).click()
    // the drawer behind a dialog is hidden from the accessibility tree, so "no accept button" is true while the dialog is
    // still open: wait for the dialog to close, then for the server to have the decision
    await expect(page.getByRole('dialog', { name: t('recruit.dialog.offer.acceptTitle') })).toHaveCount(0)
    await expect(drawerB.getByTestId('offer-card').getByRole('button', { name: t('recruit.action.offerMarkAccepted') })).toHaveCount(0)
    await expect.poll(async () => (await offersOf(b.id))[0].status).toBe('已接受')
    await expect.poll(async () => (await api.get<{ current_status: string }>(`/api/candidates/${b.id}`)).current_status).toBe('待入职')
  })
})

test.describe('the printed letter', () => {
  let api: Api
  let candidateId = 0
  let companyId = 0
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    if (candidateId) await api.purgeCandidate(candidateId)
    if (companyId) await api.del(`/api/companies/${companyId}`)
    await api.dispose()
  })

  test('prints the letter alone: the application and the buttons of the print view are left out of the page', async ({ page }) => {
    const co = await api.post<{ id: number; name: string }>('/api/companies', { name: uniq('CoPrint'), employee_no_prefix: 'P', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false })
    companyId = co.id
    const cand = await api.createCandidate(uniq('Print'))
    candidateId = cand.id
    const o = await api.post<{ id: number }>(`/api/candidates/${cand.id}/offers`, { company_id: co.id, position: '后端工程师', salary_value: 18000 })
    await api.post(`/api/candidates/${cand.id}/offers/${o.id}/send`, {})

    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(cand.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await page.getByRole('button', { name: cand.name, exact: true }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) })
    await drawer.getByRole('tab', { name: t('recruit.drawer.offer') }).click()
    await drawer.getByRole('button', { name: t('recruit.action.offerDownloadPdf') }).click()
    const view = page.locator('.offer-print-root')
    await expect(view.getByRole('heading', { name: '录 用 通 知 书' })).toBeVisible()
    const printButton = view.getByRole('button', { name: t('recruit.action.offerPrint') })
    await expect(printButton).toBeVisible()

    await page.emulateMedia({ media: 'print' })
    await expect(page.locator('#root')).toBeHidden() // the application is not on the paper
    await expect(view.getByRole('heading', { name: '录 用 通 知 书' })).toBeVisible()
    await expect(printButton).toBeHidden() // nor the buttons of the view
    await page.emulateMedia({ media: 'screen' })
    await expect(printButton).toBeVisible()
  })
})

test.describe('the pending-onboarding overview', () => {
  let api: Api
  const candidateIds: number[] = []
  const companyIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id)
    for (const id of companyIds) await api.del(`/api/companies/${id}`)
    await api.dispose()
  })

  test('lists those waiting to start with how near the day is, and filters by search, risk and a quick date range', async ({ page }) => {
    const company = await api.post<{ id: number }>('/api/companies', { name: uniq('CoOv'), employee_no_prefix: 'V', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false })
    companyIds.push(company.id)
    const tag = uniq('Ov')
    const make = async (suffix: string, onboardDate: string | null) => {
      const c = await api.createCandidate(`${tag}${suffix}`)
      candidateIds.push(c.id)
      const o = await api.post<{ id: number }>(`/api/candidates/${c.id}/offers`, { company_id: company.id, position: '测试工程师', salary_value: 12000, onboard_date: onboardDate })
      await api.post(`/api/candidates/${c.id}/offers/${o.id}/send`, {})
      await api.post(`/api/candidates/${c.id}/offers/${o.id}/accept`, {})
      return c
    }
    const late = await make('Overdue', beijing(-3))
    const soon = await make('Soon', beijing(5))
    const later = await make('Far', beijing(60))
    const none = await make('NoDate', null)

    await page.goto('/hr/onboarding')
    await page.getByPlaceholder(t('recruit.filter.onboardingKeyword')).fill(tag)
    await page.getByPlaceholder(t('recruit.filter.onboardingKeyword')).press('Enter')
    for (const c of [late, soon, later, none]) await expect(gridRow(page, c.name)).toBeVisible()
    await expect(gridRow(page, late.name)).toContainText(t('recruit.label.onboarding.dayOverdue', { days: 3 }))
    await expect(gridRow(page, soon.name)).toContainText(t('recruit.label.onboarding.dayLeft', { days: 5 }))
    await expect(gridRow(page, none.name)).toContainText(t('recruit.label.onboarding.dayUnknown'))
    // the soonest first, the one without a date last
    const names = await page.getByRole('row').filter({ hasText: tag }).allInnerTexts()
    // a table row reads its cells apart: antd's `td`s come out tab separated
    expect(names.map((n) => n.split(/[\t\n]/)[0])).toEqual([late.name, soon.name, later.name, none.name])

    // by risk
    await page.getByRole('combobox', { name: t('recruit.filter.onboardingRisk') }).click()
    await pickOption(page, t('recruit.label.onboarding.riskFilter_overdue'))
    await expect(gridRow(page, late.name)).toBeVisible()
    await expect(gridRow(page, soon.name)).toHaveCount(0)
    await page.getByRole('combobox', { name: t('recruit.filter.onboardingRisk') }).click()
    await pickOption(page, t('recruit.filter.onboardingRiskAll'))

    // a quick date range: up to 14 days from today leaves the late and the soon, and hides the undated, saying so
    await page.getByRole('button', { name: t('recruit.filter.onboardingPreset14') }).click()
    await expect(gridRow(page, soon.name)).toBeVisible()
    await expect(gridRow(page, later.name)).toHaveCount(0)
    await expect(gridRow(page, none.name)).toHaveCount(0)
    await expect(page.getByText(/日期范围筛选已暂不显示/)).toBeVisible()
    await page.getByRole('button', { name: t('recruit.action.onboardingClearDates') }).click()
    await expect(gridRow(page, none.name)).toBeVisible()

    // the row opens its read-only details
    await page.getByRole('button', { name: soon.name, exact: true }).click()
    await expect(page.getByRole('dialog').getByText(t('recruit.dialog.onboardingTitle', { name: soon.name }))).toBeVisible()
  })
})

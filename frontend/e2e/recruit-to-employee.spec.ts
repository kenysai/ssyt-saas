import { expect, test, type Page } from '@playwright/test'
import { Api, cascaderInput, selectBox, t, toast, uniq, toggleCascaderRow } from './helpers'

interface Candidate { id: number; name: string; phone: string }
interface Offer { id: number }

// The day it is in Beijing, `plus` days on.
const beijing = (plus = 0) => {
  const [y, m, d] = new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Shanghai' }).split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d + plus)).toISOString().slice(0, 10)
}

test.describe('candidate to employee: the record is made from the candidate and its accepted offer', () => {
  let api: Api
  const candidateIds: number[] = []
  const employeeIds: number[] = []
  const deptIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    for (const id of candidateIds) await api.purgeCandidate(id)
    for (const id of deptIds.reverse()) await api.del(`/api/departments/${id}`)
    await api.dispose()
  })

  /** A candidate waiting to onboard: an offer sent and accepted by HR, no UI involved. */
  async function pendingOnboarding(prefix: string) {
    const c = (await api.createCandidate(uniq(prefix))) as Candidate
    candidateIds.push(c.id)
    const companies = await api.companies()
    const company = companies.find((x) => x.is_wecom_synced) ?? companies[0]
    const o = await api.post<Offer>(`/api/candidates/${c.id}/offers`, { company_id: company.id, position: '后端工程师', salary_value: 18000, onboard_date: beijing(30), base: '杭州' })
    await api.post(`/api/candidates/${c.id}/offers/${o.id}/send`, {})
    await api.post(`/api/candidates/${c.id}/offers/${o.id}/accept`, {})
    return c
  }

  async function openDrawer(page: Page, c: Candidate) {
    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(c.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await page.getByRole('button', { name: c.name, exact: true }).click()
    return page.getByRole('dialog', { name: t('recruit.drawer.title', { name: c.name }) })
  }

  const employeesNamed = async (name: string) => (await api.get<{ items: { id: number }[] }>(`/api/employees?name=${encodeURIComponent(name)}`)).items

  test('the button opens the employee form filled from the offer; saving makes the employee, links it, and the candidate shows the record', async ({ page }) => {
    const dept = await api.createDepartment(uniq('LinkDept'))
    deptIds.push(dept.id)
    const c = await pendingOnboarding('Hire')

    const drawer = await openDrawer(page, c)
    await drawer.getByRole('button', { name: t('recruit.action.createEmployee') }).click()

    // the add form of the employee page, filled from the candidate and the accepted offer
    await expect(page).toHaveURL(/\/employees\?from_candidate=\d+/)
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('employee.label.fromCandidateBanner', { name: c.name }))).toBeVisible()
    await expect(dialog.getByLabel(t('employee.field.name'), { exact: false }).first()).toHaveValue(c.name)
    await expect(dialog.getByLabel(t('employee.field.phone'))).toHaveValue(c.phone)
    await expect(selectBox(dialog, t('employee.field.position'))).toContainText('后端工程师')
    await expect(dialog.getByLabel(t('employee.field.hireDate'), { exact: false })).toHaveValue(beijing(30))

    await cascaderInput(dialog, t('common.label.department')).click()
    await toggleCascaderRow(page, dept.name)
    await page.keyboard.press('Escape')
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(toast(page, /已创建员工档案，工号/)).toBeVisible()

    // the form stays on the employee page; open the candidate again to see the new record
    await expect(page).toHaveURL(/\/employees$/)
    const again = await openDrawer(page, c)
    await expect(again.getByText(/^员工档案 /)).toBeVisible()
    await expect(again.getByRole('button', { name: t('recruit.action.createEmployee') })).toHaveCount(0)

    // exactly one employee was made, with the form's values
    const made = await employeesNamed(c.name)
    expect(made).toHaveLength(1)
    employeeIds.push(...made.map((e) => e.id))
    const link = await api.get<{ linked: boolean; employee: { id: number } | null }>(`/api/candidates/${c.id}/employee-link`)
    expect(link.linked).toBe(true)
    expect(link.employee?.id).toBe(made[0].id)
  })

  test('an employee with the same phone blocks a second one; linking to them is the way out', async ({ page }) => {
    const c = await pendingOnboarding('Dup')
    const existing = await api.createEmployee(uniq('Existing'), { phone: c.phone })
    employeeIds.push(existing.id)
    const before = (await api.get<{ total: number }>('/api/employees?page_size=1')).total

    const drawer = await openDrawer(page, c)
    await drawer.getByRole('button', { name: t('recruit.action.createEmployee') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('employee.warning.duplicateBlock'))).toBeVisible()
    await expect(dialog.getByText(new RegExp(`${existing.name} \\(${existing.employee_no}\\)`))).toBeVisible()
    await expect(dialog.getByRole('button', { name: t('common.action.create') })).toBeDisabled()

    await dialog.getByRole('button', { name: t('employee.action.linkToEmployee') }).click()
    await expect(toast(page, new RegExp(`已关联到员工 ${existing.employee_no}`))).toBeVisible()

    // linking returns to the candidate it came from
    await expect(page).toHaveURL(/\/hr\/candidates/)
    const again = await openDrawer(page, c)
    await expect(again.getByText(`员工档案 ${existing.employee_no}`)).toBeVisible()
    // nobody was added
    expect((await api.get<{ total: number }>('/api/employees?page_size=1')).total).toBe(before)
  })
})

test.describe('the onboarding overview: start or reject the people waiting', () => {
  let api: Api
  const candidateIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id)
    await api.dispose()
  })

  /** A candidate waiting to onboard: an offer sent and accepted by HR, no UI involved. */
  async function pendingOnboarding(prefix: string) {
    const c = (await api.createCandidate(uniq(prefix))) as Candidate
    candidateIds.push(c.id)
    const companies = await api.companies()
    const company = companies.find((x) => x.is_wecom_synced) ?? companies[0]
    const o = await api.post<Offer>(`/api/candidates/${c.id}/offers`, { company_id: company.id, position: '后端工程师', salary_value: 18000, onboard_date: beijing(30), base: '杭州' })
    await api.post(`/api/candidates/${c.id}/offers/${o.id}/send`, {})
    await api.post(`/api/candidates/${c.id}/offers/${o.id}/accept`, {})
    return c
  }

  async function findRow(page: Page, name: string) {
    await page.goto('/hr/onboarding')
    const box = page.getByPlaceholder(t('recruit.filter.onboardingKeyword'))
    await box.fill(name)
    await box.press('Enter')
    return page.getByRole('row').filter({ hasText: name })
  }

  test('入职 opens the employee form made from the accepted offer', async ({ page }) => {
    const c = await pendingOnboarding('StartFrom')
    const row = await findRow(page, c.name)
    await row.getByRole('button', { name: t('recruit.action.onboard') }).click()
    await expect(page).toHaveURL(new RegExp(`/employees\\?from_candidate=${c.id}`))
    await expect(page.getByRole('dialog').getByText(t('employee.label.fromCandidateBanner', { name: c.name }))).toBeVisible()
  })

  test('淘汰 needs a reason and voids the offer the candidate had accepted', async ({ page }) => {
    const c = await pendingOnboarding('RejectFrom')
    expect((await api.get<{ status: string }[]>(`/api/candidates/${c.id}/offers`)).map((o) => o.status)).toEqual(['已接受'])

    const row = await findRow(page, c.name)
    await row.getByRole('button', { name: t('recruit.action.reject') }).click()
    const dialog = page.getByRole('dialog')
    // the talent pool refuses someone waiting to start, so the box is not offered
    await expect(dialog.getByText(t('recruit.label.alsoToPool'))).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: t('recruit.action.confirmReject') })).toBeDisabled()
    await dialog.getByRole('button', { name: t('recruit.label.reasonSalaryGap') }).click()
    await dialog.getByRole('button', { name: t('recruit.action.confirmReject') }).click()
    await expect(toast(page, t('recruit.toast.statusSuccess', { status: t('recruit.status.rejected') }))).toBeVisible()

    await expect.poll(async () => (await api.get<{ current_status: string }>(`/api/candidates/${c.id}`)).current_status).toBe('淘汰')
    expect((await api.get<{ status: string }[]>(`/api/candidates/${c.id}/offers`)).map((o) => o.status)).toEqual(['已作废'])
    await expect(page.getByRole('row').filter({ hasText: c.name })).toHaveCount(0)
  })
})

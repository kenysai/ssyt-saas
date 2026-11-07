import { expect, test } from '@playwright/test'
import { WEB_ORIGIN } from './env'
import { Api, t, toast, uniq } from './helpers'

const BU_LEADER_TOKEN = 'mock-dev-token:bu_leader'

const identity = (token: string, user: object) => ({
  cookies: [],
  origins: [{
    origin: WEB_ORIGIN,
    localStorage: [
      { name: 'access_token', value: token },
      { name: 'refresh_token', value: 'mock-refresh-token' },
      { name: 'user', value: JSON.stringify(user) },
      { name: 'language', value: 'zh' },
    ],
  }],
})

interface BU {
  id: number
  name: string
}

interface SettlementLine {
  id: number
  kind: 'regular' | 'adjustment'
  employee_id: number
  employee_name: string
  project_name: string
  supply_bu: BU
  demand_bu: BU
  base_level: string
  manmonths: number
  rate: number
  amount: number
}

interface MonthView {
  month: string
  status: 'draft' | 'closed'
  closed_through?: string
  can_close: boolean
  total: number
  lines: SettlementLine[]
  anomalies: { reason: string }[]
}

const addMonth = (month: string, n: number) => {
  const [y, m] = month.split('-').map(Number)
  const d = new Date(Date.UTC(y, m - 1 + n, 1))
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`
}

const money = (n: number) => n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

let api: Api
let buA: BU
let buB: BU
let emp: { id: number; name: string }
let projectId: number
let month: string
// the month as the API prices it, read before the page touches it
let priced: MonthView
// a level the rate spec does not use, so the two specs never wait on each other's price
const LEVEL = 'staff'
// A year no other spec reaches: the journey below needs a month whose lines, prices and anomalies it alone decides, and
// any other spec that left one person without a level in the same year would take the month away from it. 2099 is far
// enough that nobody will ever drift into it by writing "today" into a fixture.
const QUIET = '2099'

// Prices are append-only: the level may already be priced by an earlier run of this suite.
async function ensurePrice() {
  const rows = await api.get<{ base_level: string; valid_from: string }[]>('/api/settlement/rates')
  const mine = rows.filter((r) => r.base_level === LEVEL).map((r) => r.valid_from.slice(0, 10)).sort()
  if (mine.includes(QUIET + '-01-01')) return
  await api.post('/api/settlement/rates', { base_level: LEVEL, monthly_rate: 80000, valid_from: QUIET + '-01-01' })
}

test.beforeAll(async () => {
  api = await Api.create()
  await ensurePrice()

  // One person of BU A works the whole of the quiet year on a project of BU B: A lends, B pays.
  buA = await api.createDepartment(uniq('SettleLend'))
  buB = await api.createDepartment(uniq('SettlePay'))
  emp = await api.createEmployee(uniq('SettleEmp'), {
    hire_date: QUIET + '-01-01',
    base_level: LEVEL,
    department_ids: [buA.id],
    primary_dept_id: buA.id,
  })
  const client = await api.createClient(uniq('SettleClient'))
  const project = await api.post<{ id: number; status: string }>('/api/projects', {
    client_id: client.id,
    name: uniq('SettleProj'),
    bu_id: buB.id,
  })
  projectId = project.id
  if (project.status === 'pending') await api.put(`/api/projects/${project.id}/status`, { status: 'active' })
  await api.post('/api/allocations/assignments', {
    employee_id: emp.id,
    project_id: project.id,
    join_date: QUIET + '-01-01',
    allocation_pct: 100,
  })

  // The month to settle: the earliest one of the quiet year that is still a draft and has nothing to fix. Walking
  // forward keeps the closing order when the run is repeated.
  for (let i = 0; i < 12; i++) {
    const candidate = addMonth(QUIET + '-01', i)
    const view = await api.get<MonthView>(`/api/settlement/months/${candidate}`)
    if (view.status === 'draft' && view.anomalies.length === 0 && view.lines.some((l) => l.employee_id === emp.id)) {
      month = candidate
      priced = view
      return
    }
  }
  throw new Error('no month of the quiet year is left to settle: reset the test database (scripts/test-db.sh reset)')
})

test.afterAll(async () => {
  await api.del(`/api/projects/${projectId}`)
  await api.del(`/api/employees/${emp.id}`)
  await api.dispose()
})

test('prices the month per pair of BUs, then closes it for good', async ({ page }) => {
  const line = priced.lines.find((l) => l.employee_id === emp.id)

  await page.goto('/reports/settlement')
  await page.getByLabel(t('settlement.month.filter.month')).fill(month)

  // the detail line says who lent whom how much
  const row = page.getByRole('row').filter({ hasText: line?.employee_name ?? emp.name })
  await expect(row).toContainText(line?.project_name ?? '')
  await expect(row).toContainText(buA.name)
  await expect(row).toContainText(buB.name)
  // and the matrix sums it to the top left to bottom right total
  await expect(page.getByTestId('settlement-matrix-total')).toContainText(money(priced.total))
  await expect(page.getByTestId('settlement-status')).toHaveText(t('settlement.month.status.draft'))

  // the month also leaves as a file, named after itself
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByTestId('settlement-export').click(),
  ])
  expect(download.suggestedFilename()).toBe(`settlement-${month}.xlsx`)

  await page.getByTestId('settlement-close').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText(t('settlement.month.dialog.closeTitle', { month }))
  await dialog.getByRole('button', { name: t('settlement.month.action.close') }).click()

  await expect(toast(page, t('settlement.month.toast.closeSuccess', { month }))).toBeVisible()
  await expect(page.getByTestId('settlement-status')).toHaveText(t('settlement.month.status.closed'))
  await expect(page.getByTestId('settlement-close')).toBeDisabled()

  // the close wrote the lines: that is what every later read gets, and the month cannot be closed twice
  const frozen = await api.get<MonthView>(`/api/settlement/months/${month}`)
  expect(frozen.status).toBe('closed')
  expect(frozen.lines.filter((l) => l.employee_id === emp.id)).toHaveLength(1)
  expect(frozen.can_close).toBe(false)

  await page.getByRole('button', { name: t('settlement.correction.title') }).click()
  const correction = page.getByRole('dialog')
  await expect(correction.getByRole('button', { name: t('settlement.correction.submit') })).toBeDisabled()
  await correction.getByLabel(t('settlement.correction.reason')).fill('核实该月历史归属')
  await correction.getByRole('button', { name: t('settlement.correction.submit') }).click()
  await expect(toast(page, t('settlement.correction.success'))).toBeVisible()
  const afterCorrection = await api.get<MonthView>(`/api/settlement/months/${month}`)
  expect(afterCorrection.total).toBe(frozen.total)
  expect(afterCorrection.lines).toEqual(frozen.lines)

})

// The month the feature went live is the first one it settles: before it nothing was ever priced, so there is nothing
// to close. The test backend moves that month to 2023-01 (scripts/test-backend.sh), which is what makes 2022 readable
// as "before settlement".
test('a month older than internal settlement is shown, and cannot be closed', async ({ page }) => {
  await page.goto('/reports/settlement')
  await page.getByLabel(t('settlement.month.filter.month')).fill('2022-06')

  await expect(page.getByTestId('settlement-blocked-launch')).toBeVisible()
  await expect(page.getByTestId('settlement-close')).toBeDisabled()
})

test.describe('the month as a BU leader', () => {
  test.use({ storageState: identity(BU_LEADER_TOKEN, { user_id: 'mock_bu_leader', name: 'Mock BU', roles: ['bu_leader'] }) })

  test('sees neither side that is not its own and cannot close', async ({ page }) => {
    await page.goto('/reports/settlement')
    await page.getByLabel(t('settlement.month.filter.month')).fill(month)

    await expect(page.getByTestId('settlement-status')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: emp.name })).toHaveCount(0)
    await expect(page.getByText(buA.name)).toHaveCount(0)
    await expect(page.getByText(buB.name)).toHaveCount(0)
    // the matrix and the detail both say there is nothing: neither BU side is the leader's
    await expect(page.getByText(t('settlement.month.message.empty')).first()).toBeVisible()
    await expect(page.getByTestId('settlement-close')).toBeDisabled()
  })
})

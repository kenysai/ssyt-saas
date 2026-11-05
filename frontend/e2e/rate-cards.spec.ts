import { expect, request, test } from '@playwright/test'
import { WEB_ORIGIN } from './env'
import { BACKEND_URL, gridRow, t, toast } from './helpers'

const FINANCE_TOKEN = 'mock-dev-token:finance'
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

interface RateCard {
  id: number
  base_level: string
  monthly_rate: number
  valid_from: string
}

const LEVEL = 'expert'

const nextDay = (date: string) => {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + 1)
  return d.toISOString().slice(0, 10)
}

// The newest date this level is priced from, or "" when it has no price yet.
async function latestDate(token: string): Promise<string> {
  const ctx = await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } })
  const rows = (await (await ctx.get('/api/settlement/rates')).json()).data as RateCard[]
  await ctx.dispose()
  return rows.filter((r) => r.base_level === LEVEL).map((r) => r.valid_from).sort().pop() ?? ''
}

// Prices are append-only, so the test database keeps every row an earlier run added: the only date the API
// accepts for a level is one after that level's newest row. The spec reads the list and takes the next day,
// which is also how a price is added for real.
async function nextFreeDate(token: string): Promise<string> {
  const latest = await latestDate(token)
  return latest ? nextDay(latest) : new Date().toISOString().slice(0, 10)
}

test.describe('level rates, kept by finance', () => {
  test.use({ storageState: identity(FINANCE_TOKEN, { user_id: 'mock_finance', name: 'Mock Finance', roles: ['finance'] }) })

  test('adds the price of a level, marks it as the one in effect, and the API lists it', async ({ page }) => {
    const date = await nextFreeDate(FINANCE_TOKEN)
    // a distinct amount per run: an earlier run's rows stay in the test database, and the row is found by it
    const amount = 100000 + (Date.now() % 100000)

    await page.goto('/system-settings')
    // the finance role opens this page for the prices alone
    await expect(page.getByRole('button', { name: t('settings.nav.userList') })).toHaveCount(0)
    await page.getByRole('button', { name: t('settings.nav.rateCard') }).click()
    await expect(page.getByRole('heading', { name: t('settlement.rateCard.title') })).toBeVisible()

    await page.getByRole('button', { name: t('settlement.rateCard.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('combobox', { name: t('settlement.rateCard.field.level') }).click()
    await page.getByRole('option', { name: t('employee.baseLevel.expert') }).click()
    await dialog.getByLabel(t('settlement.rateCard.field.rate')).fill(String(amount))
    await dialog.getByLabel(t('settlement.rateCard.field.validFrom')).fill(date)
    await dialog.getByRole('button', { name: t('common.action.save') }).click()

    await expect(dialog).toHaveCount(0)
    const row = gridRow(page, amount.toLocaleString('zh-CN'))
    await expect(row).toBeVisible()
    await expect(row).toContainText(date)
    // the newest row of the level is the price the next closing run uses
    await expect(row).toContainText(t('settlement.rateCard.column.current'))

    const ctx = await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: `Bearer ${FINANCE_TOKEN}` } })
    const rows = (await (await ctx.get('/api/settlement/rates')).json()).data as RateCard[]
    await ctx.dispose()
    expect(rows.filter((r) => r.base_level === LEVEL && r.valid_from === date).map((r) => r.monthly_rate)).toEqual([amount])
  })

  test('a price that would start before the newest one is refused with the date to use', async ({ page }) => {
    const latest = await latestDate(FINANCE_TOKEN)

    await page.goto('/system-settings')
    await page.getByRole('button', { name: t('settings.nav.rateCard') }).click()
    await page.getByRole('button', { name: t('settlement.rateCard.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('combobox', { name: t('settlement.rateCard.field.level') }).click()
    await page.getByRole('option', { name: t('employee.baseLevel.expert') }).click()
    await dialog.getByLabel(t('settlement.rateCard.field.rate')).fill('999')
    await dialog.getByLabel(t('settlement.rateCard.field.validFrom')).fill('2020-01-01')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()

    await expect(toast(page, t('errors.RATE_CARD_BACKDATED', { latest }))).toBeVisible()
  })
})

test.describe('level rates, read by a BU leader', () => {
  test.use({ storageState: identity(BU_LEADER_TOKEN, { user_id: 'mock_bu_leader', name: 'Mock BU', roles: ['bu_leader'] }) })

  test('has no entry to the prices and cannot add one through the API', async ({ page }) => {
    await page.goto('/system-settings')
    await expect(page.getByText(t('common.error.noAccessDetail'))).toBeVisible()

    const ctx = await request.newContext({ baseURL: BACKEND_URL, extraHTTPHeaders: { Authorization: `Bearer ${BU_LEADER_TOKEN}` } })
    const refused = await ctx.post('/api/settlement/rates', { data: { base_level: LEVEL, monthly_rate: 1000, valid_from: '2030-01-01' } })
    await ctx.dispose()
    expect(refused.status()).toBe(403)
  })
})

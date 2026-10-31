import { expect, request, test } from '@playwright/test'
import { WEB_ORIGIN } from './env'
import { Api, BACKEND_URL, gridRow, t, toast, uniq } from './helpers'

// The system HR role sees only the candidates it entered itself, and may not delete for good.
const HR_TOKEN = 'mock-dev-token:hr'

test.describe('recruitment data scope', () => {
  test.use({
    storageState: {
      cookies: [],
      origins: [
        {
          origin: WEB_ORIGIN,
          localStorage: [
            { name: 'access_token', value: HR_TOKEN },
            { name: 'refresh_token', value: 'mock-refresh-token' },
            { name: 'user', value: JSON.stringify({ user_id: 'mock_hr', name: 'Mock HR', roles: ['hr'] }) },
            { name: 'language', value: 'zh' },
          ],
        },
      ],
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

  test('HR sees the candidates it entered and not the administrator\'s, and has no permanent delete', async ({ page }) => {
    const mine = await hr.createCandidate(uniq('Mine'))
    const theirs = await admin.createCandidate(uniq('Theirs'))
    ids.push(mine.id, theirs.id)

    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill('E2E')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await expect(gridRow(page, mine.name)).toBeVisible()
    await expect(gridRow(page, theirs.name)).toHaveCount(0)

    // HR deletes the candidate it entered: it goes to the recycle bin
    await page.getByRole('button', { name: `${t('common.action.delete')} ${mine.name}` }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.delete') }).click()
    await expect(toast(page, t('recruit.toast.deleteSuccess'))).toBeVisible()
    await expect(gridRow(page, mine.name)).toHaveCount(0)

    // the recycle bin: HR sees its own candidate and may restore it, but there is no permanent delete anywhere,
    // and the administrator's candidate is not offered at all
    await page.goto('/hr/trash')
    await page.getByPlaceholder(t('recruit.filter.searchTrash')).fill(mine.name)
    await expect(gridRow(page, mine.name)).toBeVisible()
    // batch actions sit in the selection bar, which appears once a row is picked
    await gridRow(page, mine.name).getByRole('checkbox').check()
    await expect(page.getByRole('button', { name: t('recruit.action.restoreBatch') })).toBeVisible()
    await expect(page.getByRole('button', { name: `${t('recruit.action.restore')} ${mine.name}` })).toBeVisible()
    await expect(page.getByRole('button', { name: `${t('recruit.action.purge')} ${mine.name}` })).toHaveCount(0)
    await expect(page.getByRole('button', { name: t('recruit.action.emptyTrash') })).toHaveCount(0)
    await expect(page.getByRole('button', { name: t('recruit.action.purgeBatch') })).toHaveCount(0)
  })
})

// The administrator has every permission: the same recycle bin does offer the permanent delete.
test.describe('recruitment recycle bin for the administrator', () => {
  let admin: Api
  let id = 0
  test.beforeAll(async () => { admin = await Api.create() })
  test.afterAll(async () => {
    if (id) await admin.purgeCandidate(id)
    await admin.dispose()
  })

  test('shows the permanent delete on the row, for a selection and for the whole bin', async ({ page }) => {
    const c = await admin.createCandidate(uniq('Bin'))
    id = c.id
    await admin.del(`/api/candidates/${c.id}`)

    await page.goto('/hr/trash')
    await page.getByPlaceholder(t('recruit.filter.searchTrash')).fill(c.name)
    await expect(gridRow(page, c.name)).toBeVisible()
    await expect(page.getByRole('button', { name: `${t('recruit.action.purge')} ${c.name}` })).toBeVisible()
    // the batch purge is in the selection bar
    await gridRow(page, c.name).getByRole('checkbox').check()
    await expect(page.getByRole('button', { name: t('recruit.action.purgeBatch') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('recruit.action.emptyTrash') })).toBeVisible()
  })
})

import { expect, request, test } from '@playwright/test'
import { Api, BACKEND_URL, gridRow, t, uniq } from './helpers'

// The system HR role sees only the candidates it entered itself, and may not delete for good.
const HR_TOKEN = 'mock-dev-token:hr'

test.describe('recruitment data scope', () => {
  test.use({
    storageState: {
      cookies: [],
      origins: [
        {
          origin: 'http://localhost:35273',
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

    // the recycle bin: no permanent delete for this role, and the administrator's candidate is not offered at all
    await page.goto('/hr/trash')
    // wait for the page first: an absence checked before it has rendered proves nothing
    await expect(page.getByRole('button', { name: t('recruit.action.restoreBatch') })).toBeVisible()
    await expect(page.getByRole('button', { name: t('recruit.action.emptyTrash') })).toHaveCount(0)
    await expect(page.getByRole('button', { name: t('recruit.action.purgeBatch') })).toHaveCount(0)
  })
})

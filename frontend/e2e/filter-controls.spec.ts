import { expect, test, type Locator, type Page } from '@playwright/test'
import { t } from './helpers'

// Every control in a filter row has to say what it filters. The name is one string: the words the reader sees inside
// the box (a select's prefix, a search box's placeholder — see components/antd/FilterControls.tsx) and the control's
// accessible name at the same time. A filter that arrives without it, or a facade that stops passing it on, shows up
// here — which is exactly how `Field` was caught taking the name away from the control it wrapped.
//
// The page list is every screen whose filter row is a `FilterBar` (the one place a filter row is drawn — see
// components/antd/FilterBar.tsx). The rows of the system settings are its own navigation, so they are opened by the
// words of the entry (`settings.nav.*`).
const PAGES: [name: string, url: string, entryKey?: string][] = [
  ['员工', '/employees'],
  ['项目', '/projects'],
  ['客户', '/projects/clients'],
  ['排期', '/allocation'],
  ['人员异动', '/allocation/changes'],
  ['候选人', '/hr/candidates'],
  ['招聘岗位', '/hr/jobs'],
  ['招聘看板', '/hr/kanban'],
  ['面试日历', '/hr/calendar'],
  ['人才库', '/hr/pool'],
  ['简历库', '/hr/archive'],
  ['回收站', '/hr/trash'],
  ['待入职', '/hr/onboarding'],
  ['招聘概览', '/hr/overview'],
  ['资产清单', '/assets/list'],
  ['人员排期报表', '/reports/employee-allocation'],
  ['超配/空闲报表', '/reports/bench-overload'],
  ['客户人月报表', '/reports/client-manmonth'],
  ['项目汇总', '/reports/project-summary'],
  ['项目流失报表', '/reports/project-churn'],
  ['认证覆盖报表', '/reports/certification-coverage'],
  ['月度趋势报表', '/reports/monthly-trend'],
  ['结算', '/reports/settlement'],
  ['人数结构报表', '/reports/headcount-structure'],
  ['用户', '/users'],
  ['设置 · 用户列表', '/system-settings', 'settings.nav.userList'],
  ['设置 · 审计日志', '/system-settings', 'settings.nav.audit'],
]

// The roles a filter is drawn with. A button or a segment carries its name as its text, so it is not listed here.
const CONTROLS = new Set(['combobox', 'textbox', 'searchbox', 'spinbutton', 'checkbox', 'radio', 'switch'])

interface Node {
  role?: string
  name?: string
  children?: Node[]
}

function read(nodes: Node[], seen: { controls: number; unnamed: string[] }) {
  for (const node of nodes) {
    if (node.role && CONTROLS.has(node.role)) {
      seen.controls += 1
      if (!(node.name ?? '').trim()) seen.unnamed.push(node.role)
    }
    if (node.children) read(node.children, seen)
  }
  return seen
}

// The filter rows of the page as the browser's accessibility tree sees them: the only reading of a name that counts
// for a screen reader and for every test that finds a control by its label.
async function strips(page: Page): Promise<Locator[]> {
  const rows = page.getByTestId('list-page-filters')
  await expect(rows.first()).toBeVisible()
  return rows.all()
}

const LOADED = { timeout: 30_000 }

test.describe('the name inside a filter control', () => {
  test.setTimeout(240_000)

  test('every filter control on every page names itself', async ({ page }) => {
    const failures: string[] = []
    const seen = { controls: 0, unnamed: [] as string[] }
    for (const [name, url, entryKey] of PAGES) {
      await page.goto(url)
      await expect(page.getByRole('progressbar')).toHaveCount(0, LOADED)
      if (entryKey) {
        const entry = t(entryKey)
        await page.getByText(entry, { exact: true }).first().click()
        await expect(page.getByRole('progressbar')).toHaveCount(0, LOADED)
      }
      for (const strip of await strips(page)) {
        const found = read((await strip.ariaSnapshotJSON()) as Node[], { controls: 0, unnamed: [] })
        seen.controls += found.controls
        if (found.unnamed.length) failures.push(`${name} (${url}): ${found.unnamed.join(', ')}`)
        else if (found.controls === 0) failures.push(`${name} (${url}): the row has nothing to read`)
      }
    }
    // A walk that found no control at all would pass whatever the pages did.
    expect(seen.controls, 'filter controls read').toBeGreaterThan(50)
    expect(failures, 'filter controls that do not say what they filter').toEqual([])
  })
})

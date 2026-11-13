import { expect, test, type Page } from '@playwright/test'
import { t } from './helpers'

// Every control that asks for something has to say what it asks for. For a filter that name is one string: the words
// the reader sees inside the box (a select's prefix, a search box's placeholder — see components/antd/FilterControls.tsx)
// and the control's accessible name at the same time. A form labels beside its control instead, and that is fine — what
// is not fine is no name at all, which is what a screen reader reads out and what every other test finds a control by.
//
// This walks the accessibility tree of every screen in the app and fails on any control without a name. It is how the
// `Field` bug was caught erasing the `aria-label` of the control it wrapped, and how the unnamed checkboxes of
// 设置 › 数据管理 were found.
//
// The screens of the system settings are its own navigation, so they are opened by the words of the entry
// (`settings.nav.*`).
const PAGES: [name: string, url: string, entryKey?: string][] = [
  ['仪表盘', '/'],
  ['组织架构', '/departments'],
  ['员工', '/employees'],
  ['企微同步审核', '/employees/wecom-sync'],
  ['项目', '/projects'],
  ['客户', '/projects/clients'],
  ['排期', '/allocation'],
  ['人员异动', '/allocation/changes'],
  ['招聘概览', '/hr/overview'],
  ['候选人', '/hr/candidates'],
  ['招聘看板', '/hr/kanban'],
  ['面试日历', '/hr/calendar'],
  ['回收站', '/hr/trash'],
  ['人才库', '/hr/pool'],
  ['简历库', '/hr/archive'],
  ['招聘岗位', '/hr/jobs'],
  ['项目组', '/hr/teams'],
  ['招聘设置', '/hr/settings'],
  ['待入职', '/hr/onboarding'],
  ['资产清单', '/assets/list'],
  ['资产报表', '/assets/report'],
  ['发票工具', '/tools/invoice'],
  ['人员排期报表', '/reports/employee-allocation'],
  ['超配/空闲报表', '/reports/bench-overload'],
  ['客户人月报表', '/reports/client-manmonth'],
  ['项目汇总', '/reports/project-summary'],
  ['项目流失报表', '/reports/project-churn'],
  ['认证覆盖报表', '/reports/certification-coverage'],
  ['部门汇总报表', '/reports/department-summary'],
  ['人数结构报表', '/reports/headcount-structure'],
  ['月度趋势报表', '/reports/monthly-trend'],
  ['结算', '/reports/settlement'],
  ['用户', '/users'],
  ['个人设置', '/settings'],
  ['系统设置', '/system-settings'],
  ['设置 · 用户列表', '/system-settings', 'settings.nav.userList'],
  ['设置 · 角色管理', '/system-settings', 'settings.nav.roleList'],
  ['设置 · 公司', '/system-settings', 'settings.nav.company'],
  ['设置 · 职场', '/system-settings', 'settings.nav.workplace'],
  ['设置 · Base地', '/system-settings', 'settings.nav.baseCity'],
  ['设置 · 岗位配置', '/system-settings', 'settings.nav.position'],
  ['设置 · 资产分类', '/system-settings', 'settings.nav.assetCategory'],
  ['设置 · 技术栈配置', '/system-settings', 'settings.nav.techStack'],
  ['设置 · 职级单价', '/system-settings', 'settings.nav.rateCard'],
  ['设置 · 部门对应', '/system-settings', 'settings.nav.deptMap'],
  ['设置 · 数据管理', '/system-settings', 'settings.nav.data'],
  ['设置 · 审计日志', '/system-settings', 'settings.nav.audit'],
]

// The roles a control is drawn with. A button or a segment carries its name as its text, so it is not listed here.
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

async function count(page: Page): Promise<{ controls: number; unnamed: string[] }> {
  return read((await page.locator('body').ariaSnapshotJSON()) as Node[], { controls: 0, unnamed: [] })
}

const LOADED = { timeout: 30_000 }

test.describe('the name of a control', () => {
  test.setTimeout(300_000)

  test('no screen leaves a control without a name', async ({ page }) => {
    const failures: string[] = []
    let controls = 0
    for (const [name, url, entryKey] of PAGES) {
      await page.goto(url)
      await expect(page.getByRole('progressbar')).toHaveCount(0, LOADED)
      if (entryKey) {
        await page.getByText(t(entryKey), { exact: true }).first().click()
        await expect(page.getByRole('progressbar')).toHaveCount(0, LOADED)
      }
      const found = await count(page)
      controls += found.controls
      if (found.unnamed.length) failures.push(`${name} (${url}): ${found.unnamed.join(', ')}`)
    }
    // A walk that found no control at all would pass whatever the screens did.
    expect(controls, 'controls read').toBeGreaterThan(80)
    expect(failures, 'controls with no name').toEqual([])
  })
})

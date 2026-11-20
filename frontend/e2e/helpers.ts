import { expect, request, type APIRequestContext, type Locator, type Page } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { BACKEND_URL } from './env'

// read (not import) so it works regardless of Playwright's ESM/CJS transform; cwd is frontend/
const zh: unknown = JSON.parse(fs.readFileSync(path.resolve(process.cwd(), 'src/locales/zh.json'), 'utf8'))

export { BACKEND_URL }

/** Real zh.json text, e.g. t('company.title') or t('company.dialog.confirmDelete', { name }). */
export function t(key: string, vars: Record<string, string | number> = {}): string {
  const value = key.split('.').reduce<unknown>((o, k) => (o as Record<string, unknown> | undefined)?.[k], zh)
  if (typeof value !== 'string') throw new Error(`missing zh.json key: ${key}`)
  return value.replace(/\{\{(\w+)\}\}/g, (_, k: string) => String(vars[k] ?? ''))
}

let seq = 0
/** Unique, readable name so specs never collide with seed data or with each other. */
export function uniq(prefix: string): string {
  seq += 1
  return `E2E${prefix}${Date.now().toString(36)}${seq}`
}

export class Api {
  constructor(private ctx: APIRequestContext) {}

  static async create(): Promise<Api> {
    const ctx = await request.newContext({
      baseURL: BACKEND_URL,
      extraHTTPHeaders: { Authorization: 'Bearer mock-dev-token' },
    })
    return new Api(ctx)
  }

  async dispose() {
    await this.ctx.dispose()
  }

  private async unwrap<T>(res: Awaited<ReturnType<APIRequestContext['get']>>, what: string): Promise<T> {
    const body: { success?: boolean; data?: unknown } | null = (await res.json().catch(() => null)) as { success?: boolean; data?: unknown } | null
    if (!res.ok() || body?.success === false) {
      throw new Error(`${what} failed: ${res.status()} ${JSON.stringify(body)}`)
    }
    return body?.data as T
  }

  async get<T>(url: string): Promise<T> {
    return this.unwrap<T>(await this.ctx.get(url), `GET ${url}`)
  }
  async post<T>(url: string, data: unknown): Promise<T> {
    return this.unwrap<T>(await this.ctx.post(url, { data }), `POST ${url}`)
  }
  async put<T>(url: string, data: unknown): Promise<T> {
    return this.unwrap<T>(await this.ctx.put(url, { data }), `PUT ${url}`)
  }
  /** Raw DELETE (soft delete on the backend); never throws so cleanup is best-effort. */
  async del(url: string) {
    await this.ctx.delete(url).catch(() => undefined)
  }
  raw() {
    return this.ctx
  }

  // ---- domain helpers -------------------------------------------------
  async companies() {
    return this.get<{ id: number; name: string; is_wecom_synced: boolean; employee_count: number }[]>('/api/companies')
  }
  async createDepartment(name: string, parentId?: number) {
    return this.post<{ id: number; name: string }>('/api/departments', { name, parent_id: parentId })
  }
  async createEmployee(name: string, extra: Record<string, unknown> = {}) {
    const companies = await this.companies()
    const company = companies.find((c) => c.is_wecom_synced) ?? companies[0]
    return this.post<{ id: number; employee_no: string; name: string }>('/api/employees', {
      name,
      company_id: company.id,
      status: 'active',
      ...extra,
    })
  }
  async createClient(name: string) {
    return this.post<{ id: number; name: string }>('/api/clients', { name })
  }
  private bu?: number
  /** The BU the fixture projects are filed under: a project always has one, so the suite makes its own. */
  async projectBU() {
    if (!this.bu) this.bu = (await this.createDepartment('E2E-BU')).id
    return this.bu
  }
  /** Creates a client + an ACTIVE project (only active projects are selectable when joining). */
  async createActiveProject(name: string, clientId: number) {
    const p = await this.post<{ id: number; name: string; status: string }>('/api/projects', { client_id: clientId, name, bu_id: await this.projectBU() })
    if (p.status !== 'active') {
      if (p.status === 'pending') await this.put(`/api/projects/${p.id}/status`, { status: 'active' })
    }
    return p
  }

  // ---- recruitment ------------------------------------------------------
  async createTeam(name: string, extra: Record<string, unknown> = {}) {
    return this.post<{ id: number; name: string }>('/api/project-teams', { name, description: '', ...extra })
  }
  async createJob(title: string, teamId: number, extra: Record<string, unknown> = {}) {
    return this.post<{ id: number; title: string }>('/api/jobs', {
      title,
      department: '技术中心',
      project_team_id: teamId,
      base_location: '杭州',
      job_description: 'JD',
      ...extra,
    })
  }
  /** Enters a candidate (the unique phone number is made from the clock, so specs never collide). */
  async createCandidate(name: string, extra: Record<string, unknown> = {}) {
    const phone = `13${String(Date.now()).slice(-8)}${Math.floor(Math.random() * 10)}`
    return this.post<{ id: number; name: string; phone: string }>('/api/candidates', {
      name,
      phone,
      resume_text: 'resume text',
      ...extra,
    })
  }
  /** Removes a candidate for good: into the recycle bin, then out of it. Best effort, for cleanup. */
  async purgeCandidate(id: number) {
    await this.ctx.delete(`/api/candidates/${id}`).catch(() => undefined)
    await this.ctx.delete(`/api/candidates/${id}/purge`).catch(() => undefined)
  }
}

/** The ⋮ menu of a department tree row: the row keeps one button, the actions are behind it. */
export async function deptRowMenu(row: Locator, item: string) {
  await row.getByRole('button', { name: t('common.label.actions') }).click()
  await row.page().getByRole('menuitem', { name: item }).click()
}

/** The DataGrid row whose text contains `text`. */
export function gridRow(page: Page, text: string): Locator {
  return page.getByRole('row').filter({ hasText: text })
}

/**
 * The modal on top, as opposed to a drawer: antd gives both role="dialog" and keeps the drawer underneath in the
 * accessibility tree, so a page-level `getByRole('dialog')` can match two of them.
 */
export function modalDialog(page: Page): Locator {
  return page.locator('.ant-modal[role="dialog"]')
}

/** A toast by its text, matched by its attribute so it is found whether or not a dialog sits above it. */
export function toast(page: Page, text: string | RegExp): Locator {
  return page.locator('[role="alert"]').filter({ hasText: text })
}

export async function toastText(page: Page, text: string | RegExp) {
  return page.getByRole('alert').filter({ hasText: text })
}

/** A select by its label: antd puts the accessible name on the control itself, so the label alone finds it. */
export function selectControl(scope: Page | Locator, label: string): Locator {
  return scope.getByRole('combobox', { name: label, exact: true })
}

/** The text an antd select shows for its chosen value: it lives in the box around the combobox input, whose own value is always empty. */
export function selectBox(scope: Page | Locator, label: string): Locator {
  // The box around the combobox input, not the input: this is what draws the chosen value. A locator that chains
  // `or` and `first` cannot be handed to `filter({ has })` (it resolves to nothing), so climb from the input instead.
  return selectControl(scope, label).locator('xpath=ancestor::*[contains(concat(" ", normalize-space(@class), " "), " ant-select ")][1]')
}

/** The department cascader input labelled `label`: antd's own input inside a popover, or a select/tree-select. */
export function cascaderInput(scope: Page | Locator, label: string): Locator {
  return scope
    .locator(`input[aria-label="${label}"][aria-haspopup]`)
    .or(scope.getByRole('combobox', { name: label, exact: true }))
    .first()
}

/** A row inside the open department panel: a column row of the cascader, a button named after the department, or a
 * tree node. */
export function cascaderRow(page: Page, name: string): Locator {
  const cascaderItem = page.locator(
    `.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-cascader-menu-item[title="${name}"]`,
  )
  const popoverRow = page
    .locator('.ant-popover:not(.ant-popover-hidden)')
    .getByRole('button', { name, exact: true })
  const treeNode = page
    .locator('.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-tree-node-content-wrapper')
    .filter({ hasText: name })
  return cascaderItem.or(popoverRow).or(treeNode).first()
}

/**
 * The entries of the open antd select. They are what a user clicks: the role="option" nodes rc-select renders are a
 * copy made for assistive tech, and clicking one of those does nothing.
 */
export function optionItems(page: Page): Locator {
  return page.locator('.ant-select-dropdown:not(.ant-select-dropdown-hidden):not([class*="-leave"]) .ant-select-item-option')
}

/**
 * The open dropdown of the last select that was opened. A dropdown that is closing keeps its options in the DOM until
 * it gets its -hidden class back, so one that is fading out has to be left out: it looks the same, but no click on it
 * ever lands.
 */
const openDropdown = (page: Page) =>
  page.locator('.ant-select-dropdown:not(.ant-select-dropdown-hidden):not([class*="-leave"])').last()

const escapeForRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/**
 * One option of the open select, found by what it reads. rc-select only writes a `title` when the options are given
 * labels, so a list of bare values (`options={[{ value: 'gpt-image-1' }]}`) has none: the text is the fallback.
 */
export function optionItem(page: Page, name: string | RegExp): Locator {
  const list = optionItems(page)
  return name instanceof RegExp ? list.filter({ hasText: name }) : list.filter({ hasText: new RegExp(`^\\s*${escapeForRegExp(name)}\\s*$`) })
}

/**
 * Picks `option` in the open antd select, scrolling the list until the option is rendered and inside it (it is
 * virtualised). A string matches the whole label, a RegExp matches part of it.
 */
export async function pickOption(page: Page, option: string | RegExp) {
  const list = openDropdown(page)
  // rc-select writes a `title` only for options that are given labels; a list of bare values
  // (`options={[{ value: 'gpt-image-1' }]}`) has none and its text is the whole of the option. Which of the two
  // applies can only be told once the virtual list has rendered something, so it is decided on every pass.
  const byTitle = typeof option === 'string' ? list.getByTitle(option, { exact: true }) : null
  const text = typeof option === 'string' ? new RegExp(`^\\s*${escapeForRegExp(option)}\\s*$`) : option
  // This dropdown's own options first: the select that was open a moment ago can still be in the DOM, and an option
  // found there measures outside this list, which reads as "not there" and sends the scan off looking for nothing.
  const inList = list.locator('.ant-select-item-option').filter({ hasText: text })
  const anywhere = optionItems(page).filter({ hasText: text })
  const target = async () => {
    if (byTitle && (await byTitle.count()) > 0) return byTitle.first()
    for (const scope of [inList, anywhere]) {
      const first = scope.first()
      if ((await first.count()) > 0) return first
    }
    return null
  }
  // The list is a virtual one: it renders a window of the options inside a holder that hides its overflow, so a
  // mouse wheel does not move it and only a programmatic scroll makes rc-virtual-list render the next window. The
  // list can also open scrolled to the chosen value, with the wanted option above it, hence the scan from the top.
  const holder = list.locator('.ant-select-dropdown-list-holder').first()
  const scrollTo = async (top: number) => {
    await holder.evaluate((el, y) => { el.scrollTop = y }, top)
    await page.waitForTimeout(60)
  }
  const viewport = page.viewportSize() ?? { width: 1440, height: 900 }
  // the list keeps re-rendering its window, so a locator that matches now can be gone a moment later: measure with a
  // short timeout and let the scan retry instead of waiting out the test timeout
  const rectOf = async (locator: Locator) => locator.boundingBox({ timeout: 2_000 }).catch(() => null)
  /** The option once the list renders it, preferring one that is wholly inside the viewport as well as the list. */
  const find = async (anywhere: boolean) => {
    const item = await target()
    if (!item) return null
    const box = await rectOf(list)
    const r = await rectOf(item)
    const inside = !!r && !!box && r.y >= box.y - 1 && r.y + r.height <= box.y + box.height + 1
    const onScreen = !!r && r.y >= 0 && r.y + r.height <= viewport.height
    return inside && (anywhere || onScreen) ? item : null
  }
  const scan = async () => {
    let found = await find(false)
    if (found || (await holder.count()) === 0) return found
    const height = await holder.evaluate((el) => el.scrollHeight)
    const step = Math.max(40, (await holder.evaluate((el) => el.clientHeight)) - 40)
    for (let top = 0; top <= height && !found; top += step) {
      await scrollTo(top)
      found = await find(false)
    }
    // a dropdown that hangs past the viewport: the option is rendered, clicking just needs it in view
    return found ?? (await find(true))
  }
  let item = await scan()
  // The panel asks for its options when it opens, so an empty or short list can just be one that is still on its way.
  for (let attempt = 0; attempt < 4 && !item; attempt += 1) item = await scan()
  if (!item) throw new Error(`the option ${option} is not in the list`)
  await item.click()
}

/**
 * Opens 更多筛选 and waits until it says it is open. The popover keeps its controls mounted and merely fades them out
 * when it closes, and its motion classes come and go over several frames, so the DOM does not tell whether a control
 * inside it can be clicked; the trigger's aria-expanded is state, and it is what this waits for.
 */
export async function openMoreFilters(page: Page, buttonLabel: string) {
  // exact: an empty list offers 清除这些筛选, whose name contains 筛选
  const trigger = page.getByRole('button', { name: buttonLabel, exact: true })
  if ((await trigger.getAttribute('aria-expanded')) !== 'true') await trigger.click()
  await expect(trigger).toHaveAttribute('aria-expanded', 'true')
}

/** Clicks a tree-select node (antd renders the list virtually, so a node outside the first screen is searched for). */
export async function pickTreeNode(page: Page, name: string) {
  if ((await cascaderRow(page, name).count()) === 0) {
    await page.keyboard.type(name)
    await cascaderRow(page, name).waitFor({ state: 'visible' })
  }
  await cascaderRow(page, name).click()
}

/**
 * Ticks (or unticks) a department in the multi picker. Its rows are checkable but not checkboxes: the box in a row is
 * a span, so the row says what it holds through aria-checked and clicking the box is what toggles it.
 */
export async function toggleCascaderRow(page: Page, name: string, checked = true) {
  const row = cascaderRow(page, name)
  await row.waitFor({ state: 'visible' })
  if ((await row.getAttribute('aria-checked')) !== String(checked)) {
    await row.locator('.ant-cascader-checkbox').click()
  }
  await expect(row).toHaveAttribute('aria-checked', String(checked))
}

/** Picks an antd Segmented item: its radio input has no size, so the label is what gets clicked. */
export async function pickSegmented(page: Page, label: string) {
  await page.locator('.ant-segmented-item').filter({ hasText: label }).first().click()
}

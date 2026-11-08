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

/** A toast by its text. Matched by CSS, not by role: while a dialog or drawer is open MUI hides the rest of the page from the accessibility tree, toasts included. */
export function toast(page: Page, text: string | RegExp): Locator {
  return page.locator('[role="alert"]').filter({ hasText: text })
}

export async function toastText(page: Page, text: string | RegExp) {
  return page.getByRole('alert').filter({ hasText: text })
}

function formControl(scope: Page | Locator, label: string): Locator {
  const page = 'page' in scope ? scope.page() : scope
  const exact = new RegExp(`^${label}\\s*\\*?$`)
  return scope.locator('.MuiFormControl-root').filter({ has: page.locator('label').filter({ hasText: exact }) })
}

// A control may be the MUI one (label on a sibling `label`, found through its FormControl) or the
// antd one (the accessible name is carried by the control itself, as aria-label).
/** MUI Select (role=combobox). Its InputLabel is not associated by id, so locate it via the FormControl. */
export function muiSelect(scope: Page | Locator, label: string): Locator {
  return formControl(scope, label)
    .getByRole('combobox')
    .or(scope.getByRole('combobox', { name: label, exact: true }))
    .first()
}

/** The department cascader input labelled `label`: antd's own input inside a popover, or a select/tree-select. */
export function cascaderInput(scope: Page | Locator, label: string): Locator {
  return scope
    .locator(`input[aria-label="${label}"][aria-haspopup]`)
    .or(scope.getByRole('combobox', { name: label, exact: true }))
    .or(formControl(scope, label).locator('input[aria-haspopup="true"]'))
    .first()
}

/** A row inside the open department panel: a button named after the department, or a tree node. */
export function cascaderRow(page: Page, name: string): Locator {
  const popoverRow = page
    .locator('.ant-popover:not(.ant-popover-hidden)')
    .getByRole('button', { name, exact: true })
  const treeNode = page
    .locator('.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-tree-node-content-wrapper')
    .filter({ hasText: name })
  return popoverRow.or(treeNode).first()
}

/** Picks `option` in the open antd select, scrolling the list until the option is rendered and inside it (it is virtualised). */
export async function pickOption(page: Page, option: string) {
  const list = page.locator('.ant-select-dropdown:not(.ant-select-dropdown-hidden)').last()
  const item = list.getByTitle(option, { exact: true }).first()
  // the options live in a virtual list: only a window of them is rendered, and a dropdown opened near the bottom of
  // the screen hangs past the viewport. Wheel the list until the option is both rendered and on screen, then click.
  const viewport = page.viewportSize() ?? { width: 1440, height: 900 }
  for (let i = 0; i < 25; i++) {
    const box = await list.boundingBox()
    const r = await item.boundingBox()
    const onScreen = !!r && r.y >= 0 && r.y + r.height <= viewport.height
    const inList = !!r && !!box && r.y >= box.y && r.y + r.height <= box.y + box.height
    if (onScreen && inList) break
    // wheel from inside the viewport: a point below it gets no wheel event at all
    const x = Math.min((box?.x ?? 0) + (box?.width ?? 2) / 2, viewport.width - 20)
    const y = Math.min((box?.y ?? 0) + (box?.height ?? 2) / 2, viewport.height - 20)
    await page.mouse.move(x, y)
    await page.mouse.wheel(0, r && r.y < (box?.y ?? 0) ? -300 : 300) // scrolled past it: come back
    await page.waitForTimeout(80)
  }
  await item.click()
}

/**
 * Opens 更多筛选 and waits until it says it is open. The popover keeps its controls mounted and merely fades them out
 * when it closes, and its motion classes come and go over several frames, so the DOM does not tell whether a control
 * inside it can be clicked; the trigger's aria-expanded is state, and it is what this waits for.
 */
export async function openMoreFilters(page: Page, buttonLabel: string) {
  const trigger = page.getByRole('button', { name: buttonLabel })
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

/** Picks an antd Segmented item: its radio input has no size, so the label is what gets clicked. */
export async function pickSegmented(page: Page, label: string) {
  await page.locator('.ant-segmented-item').filter({ hasText: label }).first().click()
}

import { request, type APIRequestContext, type Locator, type Page } from '@playwright/test'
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

/** MUI Select (role=combobox). Its InputLabel is not associated by id, so locate it via the FormControl. */
export function muiSelect(scope: Page | Locator, label: string): Locator {
  return formControl(scope, label).getByRole('combobox').first()
}

/** The department cascader input labelled `label`. */
export function cascaderInput(scope: Page | Locator, label: string): Locator {
  return formControl(scope, label).locator('input[aria-haspopup="true"]').first()
}

/** A row (ListItemButton) inside the open cascader popover. */
export function cascaderRow(page: Page, name: string): Locator {
  return page.getByRole('presentation').getByRole('button', { name, exact: true })
}

import { expect, test, type Locator, type Page } from '@playwright/test'
import { Api, cascaderInput, selectControl, cascaderRow, gridRow, openMoreFilters, pickOption, pickTreeNode, selectBox, t, toast, uniq, toggleCascaderRow } from './helpers'

// The Base地 control: a 省-市 picker (antd Cascader) with the box 其他（手填）opens under it. The two are named apart
// (Base地 / 其他城市), so neither is ever taken for the other.
const cityPicker = (scope: Page | Locator, label: string) => scope.getByRole('combobox', { name: label, exact: true })
const cityText = (scope: Page | Locator) => scope.getByRole('textbox', { name: t('common.placeholder.cityOther') })
// What the picker shows: the chosen name lives in the box around its input. Asked for by the name the field gives it,
// because the department picker above is a Cascader as well and the class alone would find both.
const cityBox = (scope: Page | Locator) => selectBox(scope, t('employee.field.baseCity'))
// 更多筛选, open or not: its controls keep their DOM while it fades out.
const moreFilters = (page: Page) => page.locator('.ant-popover:not(.ant-popover-hidden)')
// Picking a district by name: 浙江 opens its cities beside it, 上海 is a municipality and an answer on its own.
const pickCity = async (page: Page, picker: Locator, ...names: string[]) => {
  if ((await picker.getAttribute('aria-expanded')) !== 'true') await picker.click()
  const panel = page.locator('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)')
  for (const name of names) await panel.getByTitle(name, { exact: true }).click()
}

test.describe('employees', () => {
  let api: Api
  const employeeIds: number[] = []
  const deptIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    for (const id of deptIds.reverse()) await api.del(`/api/departments/${id}`)
    await api.dispose()
  })

  test('create without employee_no: header shows auto number, department via cascader, default company', async ({ page }) => {
    const parent = await api.createDepartment(uniq('DeptP'))
    const child = await api.createDepartment(uniq('DeptC'), parent.id)
    deptIds.push(parent.id, child.id)
    const companies = await api.companies()
    const defaultCompany = (companies.find((c) => c.is_wecom_synced) ?? companies[0]).name
    const name = uniq('Emp')

    await page.goto('/employees')
    await page.getByRole('button', { name: t('employee.action.add') }).click()
    const dialog = page.getByRole('dialog')

    await expect(dialog.getByText(t('employee.message.employeeNoAuto'))).toBeVisible()
    await expect(selectBox(dialog, t('employee.field.company'))).toContainText(defaultCompany)

    await dialog.getByLabel(t('employee.field.name'), { exact: false }).first().fill(name)
    await cascaderInput(dialog, t('common.label.department')).click()
    await cascaderRow(page, parent.name).click()
    await toggleCascaderRow(page, child.name)
    await page.keyboard.press('Escape')
    // The chip the picker holds, not the live region antd mirrors the same words into.
    await expect(dialog.locator('.ant-select-selection-item').filter({ hasText: `${parent.name} / ${child.name}` })).toBeVisible()

    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    // the guide that follows a creation hides the rest of the page from the accessibility tree, toasts included
    await expect(toast(page, t('employee.toast.createSuccess'))).toBeVisible()
    await expect(page.getByRole('dialog', { name: t('lifecycle.onboard.title', { name }) })).toBeVisible()
    await page.getByRole('button', { name: t('lifecycle.onboard.finish') }).click()

    await page.getByPlaceholder(t('employee.filter.searchName')).fill(name)
    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    await expect(row).toContainText(defaultCompany)
    // auto-generated number: a non-empty value in the employee-no column
    await expect(row.locator('[data-field="employee_no"]')).toHaveText(/\S+/)

    const list = await api.get<{ items: { id: number; name: string }[] }>(`/api/employees?name=${encodeURIComponent(name)}`)
    for (const e of list.items) employeeIds.push(e.id)
  })

  test('sorts the whole employee list on the server, not only the rows of the current page', async ({ page }) => {
    const prefix = uniq('SortEmp')
    // One more than a page of 100, so the largest name falls on page 2.
    const names = Array.from({ length: 101 }, (_, i) => `${prefix}${String(i).padStart(2, '0')}`)
    const last = `${prefix}ZZ`
    for (const name of [...names, last]) employeeIds.push((await api.createEmployee(name)).id)

    await page.goto('/employees')
    // Make the page big enough for the whole list this test creates, as it was before the default became 20.
    await page.getByRole('combobox', { name: /每页行数|Rows per page/ }).click()
    await pickOption(page, '100')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(prefix)
    // The name-ascending first page holds the 100 smallest names; the largest is on page 2.
    await expect(gridRow(page, names[0])).toBeVisible()
    await expect(gridRow(page, last)).toHaveCount(0)

    const nameHeader = page.getByRole('columnheader', { name: t('employee.field.name') })
    await nameHeader.click() // ascending
    await nameHeader.click() // descending

    // A client-side sort could only reorder the 100 rows it has, so the largest name would never appear and the
    // smallest would stay in view. The server sorts all 102, so page 1 now starts with the largest.
    await expect(gridRow(page, last)).toBeVisible()
    await expect(gridRow(page, names[0])).toHaveCount(0)
  })

  test('filter by department via the single cascader includes child departments', async ({ page }) => {
    const parent = await api.createDepartment(uniq('FDeptP'))
    const child = await api.createDepartment(uniq('FDeptC'), parent.id)
    deptIds.push(parent.id, child.id)
    const inChild = await api.createEmployee(uniq('InChild'), { main_department_id: child.id, department_ids: [child.id], primary_dept_id: child.id })
    const outside = await api.createEmployee(uniq('Outside'))
    employeeIds.push(inChild.id, outside.id)

    await page.goto('/employees')
    await expect(gridRow(page, outside.name)).toBeVisible()
    const filter = cascaderInput(page, t('common.label.department'))
    // The department filter is the shared picker, which is antd's Cascader now: a box around the input, the chosen
    // path drawn beside it, and the clear button inside the box.
    const box = selectBox(page, t('common.label.department'))
    await filter.click()
    await pickTreeNode(page, parent.name)
    // single mode: no checkbox/radio anywhere in the open panel
    await expect(page.locator('.ant-popover:not(.ant-popover-hidden), .ant-select-dropdown:not(.ant-select-dropdown-hidden)').getByRole('checkbox')).toHaveCount(0)
    await expect(box).toContainText(parent.name)
    await expect(gridRow(page, inChild.name)).toBeVisible()
    await expect(gridRow(page, outside.name)).toHaveCount(0)

    await box.getByRole('button', { name: t('common.action.clear') }).click()
    await expect(box).not.toContainText(parent.name)
    await expect(gridRow(page, outside.name)).toBeVisible()
  })
  test('at the normal 1440 x 900 window the row actions are in view without scrolling; the narrow name column shows the whole name on hover', async ({ page }) => {
    expect(page.viewportSize()).toEqual({ width: 1440, height: 900 })
    const name = uniq('WideName')
    const english = 'Alexander Montgomery-Smith'
    const employee = await api.createEmployee(name, { english_name: english, email: `${name.toLowerCase()}@example.com`, phone: '13800000000' })
    employeeIds.push(employee.id)

    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(name)
    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    await expect(page.getByRole('columnheader', { name: t('common.label.actions') })).toBeInViewport({ ratio: 1 })
    for (const action of ['edit', 'delete']) await expect(row.getByRole('button', { name: t(`common.action.${action}`), exact: true })).toBeInViewport({ ratio: 1 })
    await expect(row.locator('[data-field="employee_no"]')).toBeInViewport({ ratio: 1 })
    await expect(row.locator('[data-field="employee_no"]')).toHaveText(employee.employee_no)

    // the name column is narrow; the whole name (with the English name) is in the tooltip
    const nameCell = row.locator('[data-field="name"]')
    expect((await nameCell.boundingBox())!.width).toBeLessThanOrEqual(140)
    await nameCell.getByText(name).hover()
    await expect(page.getByRole('tooltip')).toHaveText(`${name} (${english})`)

    // the actions work where they are: the row itself opens the details drawer
    const scroller = page.locator('.ant-table-body, .ant-table-content').first()
    expect(await scroller.evaluate((el) => el.scrollLeft)).toBe(0)
    await row.locator('[data-field="display_title"]').click({ trial: true, noWaitAfter: true })
    expect(await scroller.evaluate((el) => el.scrollLeft)).toBe(0) // nothing had to be scrolled into view
    await row.locator('[data-field="display_title"]').click()
    await expect(page.getByRole('dialog', { name: t('employee.drawer.title') })).toContainText(name)
  })

  test('choosing a project while creating assigns the person to it automatically', async ({ page }) => {
    const client = await api.createClient(uniq('EClient'))
    const project = await api.createActiveProject(uniq('EProj'), client.id)
    const name = uniq('ProjEmp')

    await page.goto('/employees')
    await page.getByRole('button', { name: t('employee.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('employee.field.name'), { exact: false }).first().fill(name)
    await dialog.getByLabel(t('employee.field.project'), { exact: true }).click()
    await pickOption(page, project.name)
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(toast(page, t('employee.toast.createSuccess'))).toBeVisible()
    await page.getByRole('button', { name: t('lifecycle.onboard.finish') }).click()

    const list = await api.get<{ items: { id: number }[] }>(`/api/employees?name=${encodeURIComponent(name)}`)
    expect(list.items).toHaveLength(1)
    employeeIds.push(list.items[0].id)
    const assignments = await api.get<{ items: { allocation_pct: number; status: string }[] }>(
      `/api/allocations/assignments?employee_id=${list.items[0].id}&project_id=${project.id}`)
    expect(assignments.items).toHaveLength(1)
    expect(assignments.items[0]).toMatchObject({ allocation_pct: 100, status: 'active' })

    await api.del(`/api/projects/${project.id}`)
    await api.del(`/api/clients/${client.id}`)
  })
})

// 职场 and Base地 on the employee: the form, the list, the filters and the department member list.
test.describe('employees: workplace and Base地', () => {
  let api: Api
  const employeeIds: number[] = []
  const workplaceIds: number[] = []
  const companyIds: number[] = []
  const deptIds: number[] = []
  const positionIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    for (const id of workplaceIds) await api.del(`/api/workplaces/${id}`)
    for (const id of companyIds) await api.del(`/api/companies/${id}`)
    for (const id of deptIds) await api.del(`/api/departments/${id}`)
    for (const id of positionIds) await api.del(`/api/position-configs/${id}`)
    await api.dispose()
  })

  // The world these two tests need: a company of ours with three workplaces (one ISV, one switched off), a second
  // company with a workplace of its own, and a department. Each test builds it again: the whole journey through it
  // is longer than one test's 30s budget on a slow machine, so it is two tests, not one.
  const world = async (prefix: string) => {
    const companies = await api.companies()
    const main = companies.find((c) => c.is_wecom_synced) ?? companies[0]
    const other = await api.post<{ id: number; name: string }>('/api/companies', {
      name: uniq('WpCoB'), employee_no_prefix: prefix, employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false,
    })
    companyIds.push(other.id)
    const wpMain = await api.post<{ id: number; name: string }>('/api/workplaces', { company_id: main.id, name: uniq('WpMain') })
    const wpSecond = await api.post<{ id: number; name: string }>('/api/workplaces', { company_id: main.id, name: uniq('WpSecond'), type: 'isv' })
    const wpOff = await api.post<{ id: number; name: string }>('/api/workplaces', { company_id: main.id, name: uniq('WpOff'), is_active: false })
    const wpOther = await api.post<{ id: number; name: string }>('/api/workplaces', { company_id: other.id, name: uniq('WpOther') })
    workplaceIds.push(wpMain.id, wpSecond.id, wpOff.id, wpOther.id)
    const dept = await api.createDepartment(uniq('WpDept'))
    deptIds.push(dept.id)
    return { other, wpMain, wpSecond, wpOff, wpOther, dept, tag: uniq('WpEmp') }
  }

  test('create and edit with both fields; the list and the drawer show them', async ({ page }) => {
    const { other, wpMain, wpSecond, wpOff, wpOther, dept, tag } = await world('WB')
    const name = `${tag}A`
    const bystander = await api.createEmployee(`${tag}B`, { base_city: '上海' })
    employeeIds.push(bystander.id)
    const customCity = `E2E火星站${Date.now().toString(36)}`

    await page.goto('/employees')

    // ---- create: any active workplace (whatever the company), a Base地 typed as 其他（手填）
    await page.getByRole('button', { name: t('employee.action.add') }).click()
    let dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('employee.field.name'), { exact: false }).first().fill(name)
    await cascaderInput(dialog, t('common.label.department')).click()
    await toggleCascaderRow(page, dept.name)
    await page.keyboard.press('Escape')
    // each option: the name and its 我司/ISV tag (the name only once picked); antd draws them in the visual
    // list, whose options are titled with the plain name
    const option = (wpName: string) =>
      page.locator('.ant-select-dropdown:not(.ant-select-dropdown-hidden)').getByTitle(wpName, { exact: true })
    await selectControl(dialog, t('employee.field.workplace')).click()
    await expect(option(wpMain.name)).toHaveText(`${wpMain.name}${t('workplace.label.own')}`)
    await expect(option(wpSecond.name)).toHaveText(`${wpSecond.name}${t('workplace.label.isv')}`)
    await expect(option(wpOff.name)).toHaveCount(0) // inactive: not offered
    await expect(option(wpOther.name)).toHaveCount(1) // another company's: still allowed
    await option(wpMain.name).click()
    await expect(selectBox(dialog, t('employee.field.workplace'))).toContainText(wpMain.name)
    // 其他（手填）: a city the dictionary does not have. The box to type it into appears with that choice only.
    await pickCity(page, cityPicker(dialog, t('employee.field.baseCity')), t('common.option.other'))
    await cityText(dialog).fill(`  ${customCity}  `)
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(toast(page, t('employee.toast.createSuccess'))).toBeVisible()
    await page.getByRole('button', { name: t('lifecycle.onboard.finish') }).click()

    const created = (await api.get<{ items: { id: number; name: string; base_city?: string | null; district_code?: string | null; workplace_id?: number }[] }>(`/api/employees?name=${encodeURIComponent(name)}`)).items
    expect(created).toHaveLength(1)
    employeeIds.push(created[0].id)
    expect(created[0]).toMatchObject({ base_city: customCity, workplace_id: wpMain.id }) // trimmed
    expect(created[0].district_code ?? null).toBeNull() // a text, not a code

    // ---- the list shows both
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(tag)
    const row = gridRow(page, name)
    await expect(row.locator('[data-field="workplace"]')).toHaveText(wpMain.name)
    await expect(row.locator('[data-field="base_city"]')).toHaveText(customCity)

    // ---- edit: pick the other workplace and a city from the list
    await row.getByRole('button', { name: t('common.action.edit'), exact: true }).click()
    dialog = page.getByRole('dialog')
    await expect(selectBox(dialog, t('employee.field.workplace'))).toContainText(wpMain.name)
    await expect(cityText(dialog)).toHaveValue(customCity)
    await selectControl(dialog, t('employee.field.workplace')).click()
    await option(wpSecond.name).click()
    // 只选到省: 上海 is a municipality, so the province itself is the whole answer
    await pickCity(page, cityPicker(dialog, t('employee.field.baseCity')), '上海')
    await expect(cityBox(dialog)).toContainText('上海')
    // a code is the answer: the box for 其他（手填）is gone
    await expect(cityText(dialog)).toHaveCount(0)
    await dialog.getByRole('button', { name: t('common.action.update') }).click()
    await expect(toast(page, t('employee.toast.updateSuccess'))).toBeVisible()
    await expect(row.locator('[data-field="workplace"]')).toHaveText(wpSecond.name)
    await expect(row.locator('[data-field="base_city"]')).toHaveText('上海')
    const afterCity = await api.get<{ district_code?: string | null; base_city?: string | null }>(`/api/employees/${created[0].id}`)
    expect(afterCity).toMatchObject({ district_code: '310000' })
    expect(afterCity.base_city ?? null).toBeNull() // the code replaced the text

    // ---- a company change keeps the workplace, and every company's workplaces stay offered
    await row.getByRole('button', { name: t('common.action.edit'), exact: true }).click()
    dialog = page.getByRole('dialog')
    await selectControl(dialog, t('employee.field.company')).click()
    await pickOption(page, other.name)
    await expect(selectBox(dialog, t('employee.field.workplace'))).toContainText(wpSecond.name) // kept
    await selectControl(dialog, t('employee.field.workplace')).click()
    await expect(option(wpOther.name)).toBeVisible()
    await expect(option(wpSecond.name)).toBeVisible()
    await option(wpOther.name).click()
    await dialog.getByRole('button', { name: t('common.action.update') }).click()
    await expect(toast(page, t('employee.toast.updateSuccess'))).toBeVisible()
    await expect(row.locator('[data-field="workplace"]')).toHaveText(wpOther.name)
    const afterMove = await api.get<{ workplace_id?: number; company_id?: number }>(`/api/employees/${created[0].id}`)
    expect(afterMove).toMatchObject({ company_id: other.id, workplace_id: wpOther.id })

    // ---- the drawer shows them
    await row.locator('[data-field="display_title"]').click()
    const drawer = page.getByRole('dialog', { name: t('employee.drawer.title') })
    const field = (label: string) => drawer.getByText(label, { exact: true }).locator('xpath=following-sibling::*[1]')
    await expect(field(t('employee.field.workplace'))).toHaveText(wpOther.name)
    await expect(field(t('employee.field.baseCity'))).toHaveText('上海')
    await drawer.getByRole('button', { name: t('common.action.close') }).click()
    await expect(drawer).toBeHidden()
  })

  test('the Base地 as a district: 省 → 市 is stored as a code, and both the form and the list read it back', async ({ page }) => {
    const { dept, tag } = await world('WD')
    const name = `${tag}A`

    await page.goto('/employees')
    await page.getByRole('button', { name: t('employee.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('employee.field.name'), { exact: false }).first().fill(name)
    await cascaderInput(dialog, t('common.label.department')).click()
    await toggleCascaderRow(page, dept.name)
    await page.keyboard.press('Escape')
    // 省 → 市: the province opens its cities beside it in the same panel
    await pickCity(page, cityPicker(dialog, t('employee.field.baseCity')), '浙江', '杭州')
    await expect(cityBox(dialog)).toContainText('浙江 / 杭州')
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(toast(page, t('employee.toast.createSuccess'))).toBeVisible()
    await page.getByRole('button', { name: t('lifecycle.onboard.finish') }).click()

    const created = (await api.get<{ items: { id: number; district_code?: string | null; district_name?: string | null; base_city?: string | null }[] }>(`/api/employees?name=${encodeURIComponent(name)}`)).items
    expect(created).toHaveLength(1)
    employeeIds.push(created[0].id)
    expect(created[0].district_code).toBe('330100')
    expect(created[0].district_name).toBe('浙江 / 杭州')
    expect(created[0].base_city ?? null).toBeNull() // a code, not a text

    // the list shows the name the dictionary gives, not the code
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(tag)
    const row = gridRow(page, name)
    await expect(row.locator('[data-field="base_city"]')).toHaveText('浙江 / 杭州')

    // an edit starts from that district and can move to another city of the province
    await row.getByTestId('EditIcon').click()
    const edit = page.getByRole('dialog')
    await expect(cityBox(edit)).toContainText('浙江 / 杭州')
    await pickCity(page, cityPicker(edit, t('employee.field.baseCity')), '浙江', '绍兴')
    await edit.getByRole('button', { name: t('common.action.update') }).click()
    await expect(toast(page, t('employee.toast.updateSuccess'))).toBeVisible()
    await expect(row.locator('[data-field="base_city"]')).toHaveText('浙江 / 绍兴')
    const afterEdit = await api.get<{ district_code?: string | null; district_name?: string | null }>(`/api/employees/${created[0].id}`)
    expect(afterEdit).toMatchObject({ district_code: '330600', district_name: '浙江 / 绍兴' })
  })

  test('the filters and the department member list find people by both fields', async ({ page }) => {
    const { other, wpOther, dept, tag } = await world('WC')
    const name = `${tag}A`
    const created = await api.createEmployee(name, {
      company_id: other.id, workplace_id: wpOther.id, base_city: '上海', department_ids: [dept.id], main_department_id: dept.id,
    })
    // two people with a hand-typed 上海, and one whose Base地 is a district of 浙江
    const bystander = await api.createEmployee(`${tag}B`, { base_city: '上海' })
    const hangzhou = await api.createEmployee(`${tag}C`, { district_code: '330100' })
    employeeIds.push(created.id, bystander.id, hangzhou.id)

    // name search keeps the grid to the employees of this test; 职场 and Base地 sit behind 更多筛选
    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(tag)
    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    const pick = async (label: string, option: string) => {
      const field = selectControl(page, label)
      await openMoreFilters(page, t('common.filter.more'))
      await field.click()
      await pickOption(page, option) // picking an option closes the list; the popover stays open for the next field
    }
    await pick(t('employee.filter.workplace'), `${wpOther.name}（${other.name}）`)
    await expect(row).toBeVisible()
    await expect(gridRow(page, bystander.name)).toHaveCount(0)
    await pick(t('employee.filter.workplace'), t('common.option.all'))

    // 其他（手填）: the city texts in use, which is where 上海 is (nobody there has the district 上海)
    await openMoreFilters(page, t('common.filter.more'))
    await pickCity(page, cityPicker(moreFilters(page), t('employee.filter.baseCity')), t('common.option.other'))
    await cityText(moreFilters(page)).fill('上海')
    await expect(row).toBeVisible()
    await expect(gridRow(page, bystander.name)).toBeVisible() // both are in 上海
    await cityText(moreFilters(page)).fill('广州')
    await expect(gridRow(page, name)).toHaveCount(0)
    await expect(gridRow(page, bystander.name)).toHaveCount(0)

    // 按省含其所有市: 浙江 is the code, and 杭州 comes with it
    await cityText(moreFilters(page)).fill('')
    await pickCity(page, cityPicker(moreFilters(page), t('employee.filter.baseCity')), '浙江')
    await expect(gridRow(page, hangzhou.name)).toBeVisible()
    await expect(gridRow(page, name)).toHaveCount(0)
    await expect(gridRow(page, bystander.name)).toHaveCount(0)

    // ---- the department member list shows them
    await page.goto('/departments')
    await page.getByText(dept.name, { exact: true }).first().click()
    const member = gridRow(page, name)
    await expect(member).toContainText(wpOther.name)
    await expect(member).toContainText('上海')
  })

  // The dashboard's 本公司员工 card links to its own list: the company travels in the address, and the list opens on
  // it — somebody of another company is not in it, and the panel names the filter the address set.
  test('opens on the company the address names, for the card the dashboard linked to', async ({ page }) => {
    const companies = await api.companies()
    const main = companies.find((c) => c.is_wecom_synced) ?? companies[0]
    const other = await api.post<{ id: number; name: string }>('/api/companies', {
      name: uniq('CoFilter'), employee_no_prefix: uniq('CF').slice(-6), employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false,
    })
    companyIds.push(other.id)
    const mine = await api.createEmployee(uniq('CoMine'), { company_id: main.id })
    const theirs = await api.createEmployee(uniq('CoTheirs'), { company_id: other.id })
    employeeIds.push(mine.id, theirs.id)

    await page.goto(`/employees?company_id=${other.id}`)
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(theirs.name)
    await expect(gridRow(page, theirs.name)).toBeVisible()
    // the search is in the same list: this person belongs to another company, so the address keeps them out
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(mine.name)
    await expect(gridRow(page, mine.name)).toHaveCount(0)
    await openMoreFilters(page, t('common.filter.more'))
    await expect(selectBox(page, t('employee.filter.company'))).toContainText(other.name)
  })

  test('filters by position and by level, the level only after a position is chosen', async ({ page }) => {
    const prefix = uniq('E2EPos')
    const position = prefix
    const config = await api.post<{ id: number }>('/api/position-configs', { name: position })
    positionIds.push(config.id)
    const senior = await api.createEmployee(`${prefix}Senior`, { position, base_level: 'senior', hire_date: '2024-01-01' })
    const junior = await api.createEmployee(`${prefix}Junior`, { position, base_level: 'junior', hire_date: '2024-01-01' })
    employeeIds.push(senior.id, junior.id)

    await page.goto('/employees')
    await page.getByPlaceholder(t('employee.filter.searchName')).fill(prefix)
    const pick = async (label: string, option: string) => {
      const field = selectControl(page, label)
      await openMoreFilters(page, t('common.filter.more'))
      await field.click()
      await pickOption(page, option) // picking an option closes the list; the popover stays open for the next field
    }

    await openMoreFilters(page, t('common.filter.more'))
    await expect(selectControl(page, t('employee.filter.level'))).toBeDisabled()

    await pick(t('employee.filter.position'), position)
    await expect(gridRow(page, senior.name)).toBeVisible()
    await expect(gridRow(page, junior.name)).toBeVisible()

    await pick(t('employee.filter.level'), t('employee.baseLevel.junior'))
    await expect(gridRow(page, junior.name)).toBeVisible()
    await expect(gridRow(page, senior.name)).toHaveCount(0)

    await pick(t('employee.filter.level'), t('common.option.all'))
    await expect(gridRow(page, senior.name)).toBeVisible()
    await expect(gridRow(page, junior.name)).toBeVisible()
  })
})

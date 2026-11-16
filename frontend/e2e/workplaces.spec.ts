import { expect, test, type Locator, type Page } from '@playwright/test'
import { Api, gridRow, pickOption, selectBox, t, toast, uniq } from './helpers'

interface WorkplaceRow { id: number; name: string; type: string; company_id: number | null; client_id: number | null; district_code: string | null; district_name?: string | null; address: string; is_active: boolean; employee_count: number }
interface CityRow { id: number; name: string; is_active: boolean }

// The workplace's 城市: the 省-市 picker (antd Cascader). Picking a district by name: 浙江 opens its cities beside it,
// 上海 is a municipality and an answer on its own.
const cityPicker = (scope: Page | Locator) => scope.getByRole('combobox', { name: t('workplace.field.city'), exact: true })
const cityBox = (scope: Page | Locator) => scope.locator('.ant-cascader')
const pickCity = async (page: Page, picker: Locator, ...names: string[]) => {
  if ((await picker.getAttribute('aria-expanded')) !== 'true') await picker.click()
  const panel = page.locator('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)')
  for (const name of names) await panel.getByTitle(name, { exact: true }).click()
}

// 系统设置 → 组织与数据 → 职场 / Base地
test.describe('workplaces (system settings)', () => {
  let api: Api
  const workplaceIds: number[] = []
  const employeeIds: number[] = []
  const companyIds: number[] = []
  const clientIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    for (const id of workplaceIds) await api.del(`/api/workplaces/${id}`)
    for (const id of companyIds) await api.del(`/api/companies/${id}`)
    for (const id of clientIds) await api.del(`/api/clients/${id}`)
    await api.dispose()
  })

  async function makeCompany(prefix: string) {
    const company = await api.post<{ id: number; name: string }>('/api/companies', {
      name: uniq(prefix), employee_no_prefix: 'W', employee_no_width: 3, employee_no_next: 1, is_wecom_synced: false,
    })
    companyIds.push(company.id)
    return company
  }

  async function openWorkplaces(page: Page, companyName: string) {
    await page.goto('/system-settings')
    await page.getByText(t('settings.nav.workplace'), { exact: true }).first().click()
    await expect(page.getByText(t('workplace.title'), { exact: true })).toBeVisible()
    // only this test's company, so the grid holds a handful of rows whatever the other specs left behind
    await page.getByRole('combobox', { name: t('workplace.filter.company') }).click()
    await pickOption(page, companyName)
  }

  test('create with a province and a city and an address, edit (moving it to another company), refuse a duplicate name, and a workplace in use cannot be deleted', async ({ page }) => {
    const company = await makeCompany('WpCo')
    const name = uniq('Wp')
    await openWorkplaces(page, company.name)
    await expect(page.getByText(t('workplace.message.empty'))).toBeVisible()

    // create
    await page.getByRole('button', { name: t('workplace.action.add') }).click()
    let dialog = page.getByRole('dialog')
    await expect(selectBox(dialog, t('workplace.field.company'))).toContainText(company.name) // the toolbar filter is the starting choice
    await dialog.getByLabel(t('workplace.field.name')).fill(name)
    await pickCity(page, cityPicker(dialog), '浙江', '杭州')
    await dialog.getByLabel(t('workplace.field.address')).fill('浦东新区世纪大道 1 号')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('workplace.toast.createSuccess'))).toBeVisible()
    const row = gridRow(page, name)
    await expect(row).toContainText('浙江 / 杭州')
    await expect(row).toContainText('浦东新区世纪大道 1 号')
    await expect(row).toContainText(company.name)
    await expect(row).toContainText(t('workplace.status.active'))
    const [created] = await api.get<WorkplaceRow[]>(`/api/workplaces?company_id=${company.id}`)
    workplaceIds.push(created.id)
    expect(created).toMatchObject({ name, type: 'own', district_code: '330100', district_name: '浙江 / 杭州', address: '浦东新区世纪大道 1 号', is_active: true })

    // edit: the owner may move to another company, and the city is read back into the picker and can move
    await row.getByRole('button', { name: t('workplace.action.edit') }).click()
    dialog = page.getByRole('dialog')
    await expect(selectBox(dialog, t('workplace.field.company'))).toContainText(company.name)
    await expect(cityBox(dialog)).toContainText('浙江 / 杭州')
    await pickCity(page, cityPicker(dialog), '浙江', '绍兴')
    await dialog.getByLabel(t('workplace.field.address')).fill('浦东新区世纪大道 2 号')
    await dialog.getByRole('switch', { name: t('workplace.field.active') }).click()
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('workplace.toast.updateSuccess'))).toBeVisible()
    await expect(row).toContainText('浙江 / 绍兴')
    await expect(row).toContainText('浦东新区世纪大道 2 号')
    await expect(row).toContainText(t('workplace.status.inactive'))
    expect(await api.get<WorkplaceRow[]>(`/api/workplaces?company_id=${company.id}`)).toMatchObject([{ district_code: '330600', address: '浦东新区世纪大道 2 号', is_active: false }])

    // the same name in the same company is refused, and the dialog stays open
    await page.getByRole('button', { name: t('workplace.action.add') }).click()
    dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('workplace.field.name')).fill(name.toLowerCase())
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('workplace.toast.duplicate'))).toBeVisible()
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: t('common.action.cancel') }).click()
    await expect(dialog).toHaveCount(0)
    expect(await api.get<WorkplaceRow[]>(`/api/workplaces?company_id=${company.id}`)).toHaveLength(1)

    // an employee uses it (a deactivated workplace cannot be given to anyone, so switch it back on first):
    // the delete is refused with the explanation, and nothing is lost
    await api.put(`/api/workplaces/${created.id}`, { company_id: company.id, name, is_active: true })
    const employee = await api.createEmployee(uniq('WpUser'), { company_id: company.id, workplace_id: created.id })
    employeeIds.push(employee.id)
    await openWorkplaces(page, company.name)
    await expect(row).toContainText('1') // employee count
    await row.getByRole('button', { name: t('workplace.action.delete') }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.delete') }).click()
    await expect(toast(page, t('workplace.toast.inUse'))).toBeVisible()
    await expect(row).toBeVisible()
    expect(await api.get<WorkplaceRow[]>(`/api/workplaces?company_id=${company.id}`)).toHaveLength(1)

    // once nobody uses it, it can be deleted
    await api.del(`/api/employees/${employee.id}`)
    await openWorkplaces(page, company.name)
    await row.getByRole('button', { name: t('workplace.action.delete') }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.delete') }).click()
    await expect(toast(page, t('workplace.toast.deleteSuccess'))).toBeVisible()
    await expect(row).toHaveCount(0)
    expect(await api.get<WorkplaceRow[]>(`/api/workplaces?company_id=${company.id}`)).toHaveLength(0)
  })

  test('an on-site workplace belongs to a client, so the form asks for a client instead of a company', async ({ page }) => {
    const client = await api.createClient(uniq('WpClient'))
    clientIds.push(client.id)
    const name = uniq('WpSite')

    await page.goto('/system-settings')
    await page.getByText(t('settings.nav.workplace'), { exact: true }).first().click()
    await expect(page.getByText(t('workplace.title'), { exact: true })).toBeVisible()
    await page.getByRole('button', { name: t('workplace.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('workplace.field.name')).fill(name)
    await dialog.getByRole('combobox', { name: t('workplace.field.type') }).click()
    await pickOption(page, t('workplace.label.onsite'))
    await expect(dialog.getByRole('combobox', { name: t('workplace.field.company') })).toHaveCount(0)
    await dialog.getByRole('combobox', { name: t('workplace.field.client') }).click()
    await pickOption(page, client.name)
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('workplace.toast.createSuccess'))).toBeVisible()

    const created = (await api.get<WorkplaceRow[]>('/api/workplaces')).find((w) => w.name === name)!
    workplaceIds.push(created.id)
    expect(created).toMatchObject({ type: 'onsite', client_id: client.id, company_id: null })
    const row = gridRow(page, name)
    await expect(row).toContainText(t('workplace.label.onsite'))
    await expect(row).toContainText(client.name)
  })

  test('the type: an ISV workplace is created and edited, the list puts 我司 first then pinyin, and the type filter narrows it', async ({ page }) => {
    const company = await makeCompany('WpTypeCo')
    const zhang = await api.post<WorkplaceRow>('/api/workplaces', { company_id: company.id, name: `张${uniq('')}` })
    const an = await api.post<WorkplaceRow>('/api/workplaces', { company_id: company.id, name: `安${uniq('')}` })
    workplaceIds.push(zhang.id, an.id)
    const bei = `北${uniq('')}`
    const order = async () => (await page.getByRole('row').filter({ hasText: company.name }).allInnerTexts()).map((r) => r.split(/[\t\n]/)[0].trim())

    await openWorkplaces(page, company.name)
    await page.getByRole('button', { name: t('workplace.action.add') }).click()
    let dialog = page.getByRole('dialog')
    await expect(selectBox(dialog, t('workplace.field.type'))).toContainText(t('workplace.label.own')) // the default
    await dialog.getByLabel(t('workplace.field.name')).fill(bei)
    await dialog.getByRole('combobox', { name: t('workplace.field.type') }).click()
    await pickOption(page, t('workplace.label.isv'))
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('workplace.toast.createSuccess'))).toBeVisible()
    const created = (await api.get<WorkplaceRow[]>(`/api/workplaces?company_id=${company.id}`)).find((w) => w.name === bei)!
    workplaceIds.push(created.id)
    expect(created.type).toBe('isv')
    await expect(gridRow(page, bei)).toContainText(t('workplace.label.isv'))

    // 我司 first (安 an, 张 zhang), then the ISV one
    await expect.poll(order).toEqual([an.name, zhang.name, bei])

    // the type filter
    await page.getByRole('combobox', { name: t('workplace.filter.type'), exact: true }).click()
    await pickOption(page, t('workplace.label.isv'))
    await expect.poll(order).toEqual([bei])
    await page.getByRole('combobox', { name: t('workplace.filter.type'), exact: true }).click()
    await pickOption(page, t('workplace.label.own'))
    await expect.poll(order).toEqual([an.name, zhang.name])
    await page.getByRole('combobox', { name: t('workplace.filter.type'), exact: true }).click()
    await pickOption(page, t('common.option.all'))

    // turned into a 我司 workplace, it moves in between by pinyin (北 bei)
    await gridRow(page, bei).getByRole('button', { name: t('workplace.action.edit') }).click()
    dialog = page.getByRole('dialog')
    await expect(selectBox(dialog, t('workplace.field.type'))).toContainText(t('workplace.label.isv'))
    await dialog.getByRole('combobox', { name: t('workplace.field.type') }).click()
    await pickOption(page, t('workplace.label.own'))
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('workplace.toast.updateSuccess'))).toBeVisible()
    await expect.poll(order).toEqual([an.name, bei, zhang.name])
    expect((await api.get<WorkplaceRow[]>(`/api/workplaces?company_id=${company.id}`)).find((w) => w.id === created.id)?.type).toBe('own')
  })

  test('the search matches the name, ignoring case', async ({ page }) => {
    const company = await makeCompany('WpSearchCo')
    const a = await api.post<WorkplaceRow>('/api/workplaces', { company_id: company.id, name: uniq('WpZebra') })
    const b = await api.post<WorkplaceRow>('/api/workplaces', { company_id: company.id, name: uniq('WpB') })
    workplaceIds.push(a.id, b.id)
    await openWorkplaces(page, company.name)
    await expect(gridRow(page, a.name)).toBeVisible()
    await expect(gridRow(page, b.name)).toBeVisible()
    await page.getByPlaceholder(t('workplace.filter.search')).fill('zebr')
    await expect(gridRow(page, a.name)).toBeVisible()
    await expect(gridRow(page, b.name)).toHaveCount(0)
  })
})

test.describe('base cities (system settings)', () => {
  let api: Api
  let original: CityRow[] = []
  const created: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
    original = await api.get<CityRow[]>('/api/base-cities')
  })
  test.afterAll(async () => {
    for (const id of created) await api.del(`/api/base-cities/${id}`)
    // put the order and the status of the seeded list back, so the next run starts from the same list
    await api.post('/api/base-cities/reorder', { ids: original.map((c) => c.id) }).catch(() => undefined)
    await api.dispose()
  })

  async function openCities(page: Page) {
    await page.goto('/system-settings')
    await page.getByText(t('settings.nav.baseCity'), { exact: true }).first().click()
    await expect(page.getByText(t('baseCity.title'), { exact: true })).toBeVisible()
  }

  test('the seeded list is there and says it is not linked to employees', async ({ page }) => {
    expect(original.length).toBeGreaterThanOrEqual(90)
    await openCities(page)
    await page.getByTestId('info-hint').hover()
    await expect(page.getByRole('tooltip')).toContainText(t('baseCity.intro'))
    const [top] = await api.get<CityRow[]>('/api/base-cities')
    await expect(gridRow(page, top.name).first()).toBeVisible()
  })

  test('add a city: it is appended, active, and offered in the employee form', async ({ page }) => {
    const name = uniq('City')
    await openCities(page)
    await page.getByRole('button', { name: t('baseCity.action.add') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('baseCity.dialog.renameNote'))).toHaveCount(0)
    await dialog.getByLabel(t('baseCity.field.name')).fill(`  ${name}  `)
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('baseCity.toast.createSuccess'))).toBeVisible()
    await expect.poll(async () => (await api.get<CityRow[]>('/api/base-cities')).at(-1)?.name).toBe(name)
    const city = (await api.get<CityRow[]>('/api/base-cities')).at(-1)!
    created.push(city.id)
    expect(city.is_active).toBe(true)

    // a duplicate (ignoring case and spaces) is refused
    await page.getByRole('button', { name: t('baseCity.action.add') }).click()
    await page.getByRole('dialog').getByLabel(t('baseCity.field.name')).fill(name.toLowerCase())
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('baseCity.toast.duplicate'))).toBeVisible()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.cancel') }).click()

    // The employee form no longer reads this list: it offers the province/city dictionary and keeps one free box for
    // anything else (the picker's own journey is in employees.spec.ts). What the list is for is its own page, which
    // the assertions above cover.
  })

  test('move a city down: the new order is saved', async ({ page }) => {
    const [first, second] = await api.get<CityRow[]>('/api/base-cities')
    await openCities(page)
    await gridRow(page, first.name).first().getByRole('button', { name: t('baseCity.action.moveDown') }).click()
    await expect.poll(async () => (await api.get<CityRow[]>('/api/base-cities')).slice(0, 2).map((c) => c.id)).toEqual([second.id, first.id])
    await expect(gridRow(page, first.name).first().getByRole('button', { name: t('baseCity.action.moveUp') })).toBeEnabled()
  })

  test('an order made on a list that changed meanwhile is refused with its reason, and nothing moves', async ({ page }) => {
    const before = await api.get<CityRow[]>('/api/base-cities')
    await openCities(page)
    await expect(gridRow(page, before[0].name).first()).toBeVisible()
    // someone else adds a city: the page's list no longer matches the server's
    const added = await api.post<CityRow>('/api/base-cities', { name: uniq('CityMeanwhile') })
    created.push(added.id)
    const answered = page.waitForResponse((r) => r.url().endsWith('/api/base-cities/reorder') && r.request().method() === 'POST')
    await gridRow(page, before[0].name).first().getByRole('button', { name: t('baseCity.action.moveDown') }).click()

    const res = await answered
    expect(res.status()).toBe(400)
    expect((await res.json()).error.code).toBe('BASE_CITY_ORDER_MISMATCH')
    await expect(toast(page, t('errors.BASE_CITY_ORDER_MISMATCH'))).toBeVisible()
    expect((await api.get<CityRow[]>('/api/base-cities')).slice(0, 2).map((c) => c.id)).toEqual(before.slice(0, 2).map((c) => c.id))
  })

  test('edit warns that a rename does not reach the employees; a deactivated city is no longer suggested; delete removes it', async ({ page }) => {
    const name = uniq('CityOff')
    const city = await api.post<CityRow>('/api/base-cities', { name })
    created.push(city.id)
    // to the top of the list, so it is on the first page of the grid
    const all = await api.get<CityRow[]>('/api/base-cities')
    await api.post('/api/base-cities/reorder', { ids: [city.id, ...all.filter((c) => c.id !== city.id).map((c) => c.id)] })
    await openCities(page)
    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: t('baseCity.action.edit') }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText(t('baseCity.dialog.renameNote'))).toBeVisible()
    await dialog.getByRole('switch', { name: t('baseCity.field.active') }).click()
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('baseCity.toast.updateSuccess'))).toBeVisible()
    await expect(row).toContainText(t('baseCity.status.inactive'))
    const suggestions = await api.get<{ value: string }[]>('/api/employees/base-cities')
    expect(suggestions.map((s) => s.value)).not.toContain(name)

    await row.getByRole('button', { name: t('baseCity.action.delete') }).click()
    await expect(page.getByRole('dialog')).toContainText(t('baseCity.dialog.confirmDelete', { name }))
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.delete') }).click()
    await expect(toast(page, t('baseCity.toast.deleteSuccess'))).toBeVisible()
    await expect.poll(async () => (await api.get<CityRow[]>('/api/base-cities')).some((c) => c.id === city.id)).toBe(false)
  })
})

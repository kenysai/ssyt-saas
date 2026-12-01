import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { companyApi, type Company } from '@/modules/company/api'
import { departmentApi } from '@/modules/organization/api'
import { positionConfigApi } from '@/modules/position_config/api'
import { projectApi } from '@/modules/project/api'
import { techStackConfigApi } from '@/modules/tech_stack_config/api'
import { workplaceApi, type Workplace } from '@/modules/workplace/api'
import { allocationApi } from '@/modules/allocation/api'
import { assetApi } from '@/modules/asset/api'
import { settlementApi } from '@/modules/settlement/api'
import { districtApi, type District } from '@/modules/district/api'
import { exportToExcel } from '@/utils/importFile'
import { employeeApi, type Employee } from '../api'
import { EmployeeListPage } from './EmployeeListPage'

// The export writes a real workbook: only the file writer is replaced, so that a test can read back the cells it
// was handed (everything else of the module stays as it is).
vi.mock('@/utils/importFile', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/utils/importFile')>()),
  exportToExcel: vi.fn(),
}))

const ok = <T,>(data: T) => ({ success: true as const, data })

const companies = [
  { id: 1, name: '我司', is_wecom_synced: true },
  { id: 2, name: '子公司', is_wecom_synced: false },
] as Company[]

const wp = (id: number, company_id: number | null, name: string, extra: Partial<Workplace> = {}) =>
  ({ id, company_id, company_name: company_id === 1 ? '我司' : '子公司', client_id: null, client_name: '', name, type: 'own', is_active: true, ...extra }) as Workplace
const workplaces = [
  wp(10, 1, '陆家嘴'),
  wp(11, 1, '北京办公室', { is_active: false }),
  wp(12, 2, '杭州办公室'),
  // it sits in 绍兴: picking it answers the Base地 of somebody who has not answered it yet
  wp(13, 1, '广州办公室', { district_code: '330600' }),
]

const emp = (id: number, name: string, extra: Partial<Employee> = {}) =>
  ({ id, name, employee_no: `E${id}`, base_level: 'senior', status: 'active', is_project_resource: true, company_id: 1, company: { id: 1, name: '江苏盛世云图数字科技有限公司', display_name: '盛世云图' }, departments: [], ...extra }) as Employee
const zhang = emp(1, '张三', {
  district_code: '330100', district_name: '浙江 / 杭州', workplace_id: 10, workplace: { id: 10, name: '陆家嘴' }, hire_date: '2024-03-15T00:00:00Z',
})
const li = emp(2, '李四')
// a city nobody put in the dictionary: it stays a text
const wang = emp(3, '王五', {
  base_city: '北京', district_code: null, workplace_id: 11, workplace: { id: 11, name: '北京办公室' },
})

// The 省-市 dictionary as the API answers it: provinces and the cities under them, a municipality being a leaf.
const districts: District[] = [
  { code: '110000', en_name: 'Beijing', name: '北京', level: 1, parent_code: null },
  { code: '310000', en_name: 'Shanghai', name: '上海', level: 1, parent_code: null },
  { code: '330000', en_name: 'Zhejiang', name: '浙江', level: 1, parent_code: null },
  { code: '330100', en_name: 'Hangzhou', name: '杭州', level: 2, parent_code: '330000' },
  { code: '330600', name: '绍兴', level: 2, parent_code: '330000' },
]

const mockDistrict = () => vi.spyOn(districtApi, 'list').mockResolvedValue(ok(districts))

// jsdom has no layout; give the grid a size so it renders its rows.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['employee:view', 'employee:create', 'employee:edit'], user: null })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = (workplaceList: Workplace[] = workplaces, departments: unknown[] = [], positions: string[] = [], rows: Employee[] = [zhang, li, wang], route = '/') => {
  const list = vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: rows, total: rows.length, page: 1, pageSize: 20 }))
  mockDistrict()
  vi.spyOn(employeeApi, 'get').mockImplementation(async (id: number) => ok(rows.find((e) => e.id === id)!))
  vi.spyOn(companyApi, 'list').mockResolvedValue(ok(companies))
  vi.spyOn(workplaceApi, 'list').mockResolvedValue(ok(workplaceList))
  vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments }) as never)
  vi.spyOn(positionConfigApi, 'getActive').mockResolvedValue(ok(positions.map((name, i) => ({ id: i + 1, name, category: 'tech', sort_order: i, is_active: true, created_at: '', updated_at: '' }))) as never)
  vi.spyOn(techStackConfigApi, 'listActive').mockResolvedValue(ok([]) as never)
  vi.spyOn(projectApi, 'options').mockResolvedValue(ok([]) as never)
  renderWithProviders(<EmployeeListPage />, { route })
  return list
}

const rowOf = async (name: string) => (await screen.findByText(name)).closest('tr') as HTMLElement
// A field's <label for> points at its control, so a labelled select is found by its name.
const selectOf = (scope: HTMLElement | typeof screen, label: string) =>
  ('getByText' in scope ? scope : within(scope)).getByRole('combobox', { name: label })
// antd keeps the choice in the box around the combobox input, whose own value is always empty.
const selectBox = (select: HTMLElement) => select.closest('.ant-select') as HTMLElement
// Opens the select around `input` and returns its dropdown. A closed dropdown stays mounted, so the
// open one is followed through the input's own aria-controls.
const openSelect = async (input: HTMLElement) => {
  // The clickable part is the select around the combobox input; a second click on an open one closes it.
  if (input.getAttribute('aria-controls') === null) {
    await userEvent.click(input.closest('.ant-select') as HTMLElement)
  }
  return waitFor(() => {
    const listId = input.getAttribute('aria-controls')
    const dropdown = listId ? document.getElementById(listId)?.closest('.ant-select-dropdown') : null
    if (!dropdown) throw new Error('the select did not open')
    return dropdown as HTMLElement
  })
}
// The clickable options live in the visual list (the a11y listbox only carries the options around the
// active one), and each one is titled with its plain label.
const choose = async (select: HTMLElement, option: string) => {
  const dropdown = await openSelect(select)
  await userEvent.click(within(dropdown).getByTitle(option))
}
const optionNames = async (select: HTMLElement) => {
  const dropdown = await openSelect(select)
  // Leave the list open: Escape would close a dialog holding it, and the next interaction closes it anyway.
  return Array.from(dropdown.querySelectorAll('.ant-select-item-option-content')).map((node) => node.textContent)
}
// antd exposes a select's label through aria-label on its search input, and the clickable
// options live in the visual list (the a11y listbox only carries the names).
const filterSelect = (label: string) => screen.getByRole('combobox', { name: label })
const openFilterSelect = (label: string) => openSelect(filterSelect(label))
const chooseFilter = async (label: string, option: string) => {
  const dropdown = await openFilterSelect(label)
  await userEvent.click(within(dropdown).getByTitle(option))
}
const filterOptions = async (label: string) => {
  const dropdown = await openFilterSelect(label)
  // Leave the list open: Escape would close the 更多筛选 panel along with it, and the next
  // interaction closes it anyway.
  return Array.from(dropdown.querySelectorAll('.ant-select-item-option-content')).map((node) => node.textContent)
}
const viewSwitch = (name: string) => within(screen.getByRole('radiogroup')).getByText(name)
// The department filter is the cascading picker: its trigger is the box the department's aria-label names, and the
// columns of the tree open from it.
const deptFilter = () => screen.getByLabelText('部门')
// The open tree. antd draws it as a menu of rows, one menu per level.
const openDeptFilter = async () => {
  await userEvent.click(deptFilter())
  return screen.findByRole('menu')
}

// The Base地 control, wherever it is drawn: the 省-市 picker, and the box 其他（手填）appears in. The two are named
// apart on purpose (Base地 / 其他城市), so neither is ever mistaken for the other.
const cityOf = (scope: HTMLElement | typeof screen, label: string) =>
  ('getByText' in scope ? scope : within(scope)).getByRole('combobox', { name: label })
// The box 其他（手填）opens, named apart from the picker it belongs to.
const cityText = (dialog: HTMLElement) => within(dialog).getByRole('textbox', { name: '其他城市' })
// What the picker shows: the chosen name lives in the box around its input.
const cityBox = (picker: HTMLElement) => picker.closest('.ant-cascader') as HTMLElement
// The open panel of the 省-市 picker: a portal, so it is found on the document.
const cityPanel = () => document.querySelector('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)') as HTMLElement
// Picking a district by name: 浙江 is a province (its cities open beside it), 绍兴 a city.
const pickCity = async (picker: HTMLElement, ...names: string[]) => {
  if (picker.getAttribute('aria-expanded') !== 'true') await userEvent.click(picker)
  for (const name of names) await userEvent.click(await within(cityPanel()).findByTitle(name))
}
// Emptying the picker: the clear button of the box around its input.
const clearCity = (picker: HTMLElement) => userEvent.click(picker.closest('.ant-select')!.querySelector('.ant-select-clear') as HTMLElement)

const openAdd = async () => {
  await screen.findByText('张三')
  await userEvent.click(screen.getByRole('button', { name: '添加员工' }))
  return screen.findByRole('dialog')
}
const openEdit = async (name: string) => {
  const row = await rowOf(name)
  await userEvent.click(within(row).getByTestId('EditIcon').closest('button')!)
  const dialog = await screen.findByRole('dialog')
  await waitFor(() => expect(within(dialog).getByLabelText(/^姓名/)).toHaveValue(name))
  return dialog
}
const save = (dialog: HTMLElement) => userEvent.click(within(dialog).getByRole('button', { name: /^(创建|更新)$/ }))

describe('EmployeeListPage: tech stack and direction in the list', () => {
  it('shows the stacks and the direction they add up to, and a dash when there are none', async () => {
    show(workplaces, [], [], [
      emp(1, '前端甲', { tech_stack: ['React', 'TypeScript', 'MySQL'] }),
      emp(2, '全栈乙', { tech_stack: ['Java', 'React'] }),
      emp(3, '后端丙', { tech_stack: ['Go'] }),
      emp(4, '无栈丁'),
    ])
    const front = await rowOf('前端甲')
    expect(within(front).getByText('前端')).toBeInTheDocument()
    // MySQL sits beside React without making a frontend developer 全栈
    expect(within(front).getByText('React')).toBeInTheDocument()
    expect(within(front).getByText('MySQL')).toBeInTheDocument()
    expect(within(await rowOf('全栈乙')).getByText('全栈')).toBeInTheDocument()
    expect(within(await rowOf('后端丙')).getByText('后端')).toBeInTheDocument()
    expect(within(await rowOf('无栈丁')).getAllByText('-').length).toBeGreaterThanOrEqual(2)
  })

  it('keeps the row short: three stacks and a count for the rest', async () => {
    show(workplaces, [], [], [emp(1, '多栈甲', { tech_stack: ['Java', 'Go', 'React', 'MySQL', 'Redis'] })])
    const row = await rowOf('多栈甲')
    expect(within(row).getByText('+2')).toBeInTheDocument()
  })
})

describe('EmployeeListPage: workplace and Base地 in the list', () => {
  it('shows the Base地 (a district as 省 / 市, a typed city as it was typed) and the workplace, "-" when empty', async () => {
    show()
    const row = await rowOf('张三')
    expect(within(row).getByText('浙江 / 杭州')).toBeInTheDocument()
    expect(within(row).getByText('陆家嘴')).toBeInTheDocument()
    const typed = await rowOf('王五')
    expect(within(typed).getByText('北京')).toBeInTheDocument()
    const none = await rowOf('李四')
    expect(within(none).getAllByText('-').length).toBeGreaterThanOrEqual(2)
  })

  it('filters by workplace and by district on the server, a province taking in the cities under it', async () => {
    const list = show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await chooseFilter('职场', '陆家嘴（我司）')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ workplace_id: 10 })))
    // 浙江 is a province: the code is what the server gets, and it answers with 杭州 and 绍兴 alike
    await pickCity(filterSelect('Base地'), '浙江')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ workplace_id: 10, district_code: '330000' })))
    expect(list.mock.calls.at(-1)![0]).not.toHaveProperty('no_base_city')
    // a city is the exact code
    await pickCity(filterSelect('Base地'), '浙江', '绍兴')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ district_code: '330600' })))
  })

  it('filters by a city typed as 其他（手填）, which is a text and not a code', async () => {
    const list = show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    const panel = document.querySelector('.ant-popover:not(.ant-popover-hidden)') as HTMLElement
    await pickCity(filterSelect('Base地'), '其他（手填）')
    await userEvent.type(within(panel).getByRole('textbox', { name: '其他城市' }), '绍兴')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ base_city: '绍兴' })))
    expect(list.mock.calls.at(-1)![0]).not.toHaveProperty('district_code')
  })

  it('offers the district dictionary behind 其他（手填）, and 无数据 in a filter', async () => {
    show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await userEvent.click(filterSelect('Base地'))
    const panel = cityPanel()
    expect(await within(panel).findByTitle('浙江')).toBeInTheDocument()
    expect(Array.from(panel.querySelectorAll('.ant-cascader-menu-item-content')).map((node) => node.textContent))
      .toEqual(['其他（手填）', '无数据', '北京', '上海', '浙江'])
  })

  it('filters by employees without a workplace and without a Base地, and by project', async () => {
    const list = show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))

    expect(await filterOptions('职场')).toEqual(['全部', '陆家嘴（我司）', '北京办公室（我司）', '杭州办公室（子公司）', '广州办公室（我司）', '无数据'])
    await chooseFilter('职场', '无数据')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ workplace_id: -1 })))

    // 无数据 on Base地 is a flag, not a city: a city could be called anything.
    await pickCity(filterSelect('Base地'), '无数据')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ workplace_id: -1, no_base_city: true })))
    const none = list.mock.calls.at(-1)![0] ?? {}
    expect(none.base_city).toBeUndefined()
    expect(none.district_code).toBeUndefined()

    // Back to a real city: the flag goes away.
    await pickCity(filterSelect('Base地'), '浙江', '绍兴')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ district_code: '330600' })))
    expect(list.mock.calls.at(-1)![0]).not.toHaveProperty('no_base_city')
  })

  it('lists every workplace in the filter, whatever its company, and keeps the workplace when the company changes', async () => {
    const list = show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    expect(await filterOptions('职场')).toEqual(['全部', '陆家嘴（我司）', '北京办公室（我司）', '杭州办公室（子公司）', '广州办公室（我司）', '无数据'])
    await chooseFilter('职场', '陆家嘴（我司）')
    await chooseFilter('公司', '子公司')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ company_id: 2, workplace_id: 10 })))
    // The company sits in the same panel now, so choosing one leaves the panel open.
    expect(screen.getByRole('button', { name: '更多筛选' })).toHaveAttribute('aria-expanded', 'true')
    expect(await filterOptions('职场')).toEqual(['全部', '陆家嘴（我司）', '北京办公室（我司）', '杭州办公室（子公司）', '广州办公室（我司）', '无数据'])
  })

  it('keeps the company and the project in 更多筛选, so the row itself stays short', async () => {
    show()
    await screen.findByText('张三')
    // the panel mounts only once opened: away from it, neither is reachable at all
    expect(screen.queryByRole('combobox', { name: '公司' })).toBeNull()
    expect(screen.queryByRole('combobox', { name: '项目' })).toBeNull()
    // a filter that stays in the row was not dragged in with them
    expect(deptFilter()).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    expect(await screen.findByRole('combobox', { name: '公司' })).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: '项目' })).toBeInTheDocument()
  })

  it('counts a chosen company or project in the badge, so a filter behind the panel still shows', async () => {
    const list = show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await chooseFilter('公司', '子公司')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ company_id: 2 })))
    expect(document.querySelector('.ant-badge-count')).toHaveTextContent('1')
  })

  it('starts on the company the address names, for the dashboard card it was opened from', async () => {
    const list = show(workplaces, [], [], [zhang, li, wang], '/employees?company_id=2')
    await screen.findByText('张三')
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ company_id: 2 }))
    // the reader owns the filters from then on: the panel opens on the company and it shows in the badge
    expect(document.querySelector('.ant-badge-count')).toHaveTextContent('1')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    expect(selectBox(await screen.findByRole('combobox', { name: '公司' }))).toHaveTextContent('子公司')
  })

  it('filters by project and supports "无数据" (-1) on both project and department filters', async () => {
    const list = vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [zhang, li, wang], total: 3, page: 1, pageSize: 20 }))
    mockDistrict()
    vi.spyOn(employeeApi, 'get').mockImplementation(async (id: number) => ok([zhang, li, wang].find((e) => e.id === id)!))
    vi.spyOn(companyApi, 'list').mockResolvedValue(ok(companies))
    vi.spyOn(workplaceApi, 'list').mockResolvedValue(ok(workplaces))
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [{ id: 1, name: '研发中心', order_index: 0, created_at: '', updated_at: '' }] }) as never)
    vi.spyOn(positionConfigApi, 'getActive').mockResolvedValue(ok([]) as never)
    vi.spyOn(techStackConfigApi, 'listActive').mockResolvedValue(ok([]) as never)
    vi.spyOn(projectApi, 'options').mockResolvedValue(ok([{ id: 50, name: '项目A', status: 'in_progress' }]) as never)
    renderWithProviders(<EmployeeListPage />)
    await screen.findByText('张三')

    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    expect(await filterOptions('项目')).toEqual(['全部', '项目A', '无数据'])
    await chooseFilter('项目', '项目A')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ project_id: 50 })))

    await chooseFilter('项目', '无数据')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ project_id: -1 })))

    // 部门 stays in the row itself, so close the panel before reaching for it.
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))

    // Department filter "无数据": the cascading picker offers it at the foot of the tree
    const panel = await openDeptFilter()
    await userEvent.click(within(panel).getByText('无数据'))
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ department_id: -1 })))
  })

  it('filters by position, and the level follows the chosen position and can be 全部', async () => {
    const list = show(workplaces, [], ['研发工程师', '产品经理'])
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))

    expect(filterSelect('岗位层级')).toBeDisabled()

    await chooseFilter('岗位', '研发工程师')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ position: '研发工程师' })))
    expect(filterSelect('岗位层级')).not.toBeDisabled()
    expect(await filterOptions('岗位层级')).toEqual(['全部', '实习', '初级', '中级', '高级', '资深', '专家'])

    await chooseFilter('岗位层级', '中级')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ position: '研发工程师', base_level: 'mid' })))

    await chooseFilter('岗位层级', '全部')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ position: '研发工程师', base_level: '' })))

    // A new position starts from 全部 again.
    await chooseFilter('岗位层级', '高级')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ base_level: 'senior' })))
    await chooseFilter('岗位', '产品经理')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ position: '产品经理', base_level: '' })))
  })
})

describe('EmployeeListPage: workplace and Base地 in the form', () => {
  it('offers every active workplace whatever the company, and keeps the choice when the company changes', async () => {
    show()
    const dialog = await openAdd()
    expect(selectBox(selectOf(dialog, '公司'))).toHaveTextContent('我司')
    const workplace = selectOf(dialog, '职场')
    expect(await optionNames(workplace)).toEqual(['不设置', '陆家嘴我司', '杭州办公室我司', '广州办公室我司']) // name and type tag
    await choose(workplace, '广州办公室')
    expect(selectBox(workplace)).toHaveTextContent('广州办公室')

    await choose(selectOf(dialog, '公司'), '子公司')
    expect(selectBox(selectOf(dialog, '职场'))).toHaveTextContent('广州办公室')
    expect(await optionNames(selectOf(dialog, '职场'))).toEqual(['不设置', '陆家嘴我司', '杭州办公室我司', '广州办公室我司'])
  })

  it('shows each workplace by its name with a 我司/ISV tag, in the order of the server, and only the name once picked', async () => {
    show([wp(10, 1, '陆家嘴'), wp(13, 1, '广州办公室'), wp(14, 1, '阿里驻场', { type: 'isv' })])
    const dialog = await openAdd()
    const workplace = selectOf(dialog, '职场')
    const dropdown = await openSelect(workplace)
    const options = Array.from(dropdown.querySelectorAll('.ant-select-item-option'))
    expect(options.map((o) => o.textContent)).toEqual(['不设置', '陆家嘴我司', '广州办公室我司', '阿里驻场ISV'])
    expect(within(options[3] as HTMLElement).getByText('ISV')).toHaveClass('ant-tag')
    await userEvent.click(within(dropdown).getByTitle('阿里驻场'))
    expect(selectBox(workplace)).toHaveTextContent(/^阿里驻场$/)
  })

  it('says so when there is no active workplace', async () => {
    show([])
    const dialog = await openAdd()
    expect(await within(dialog).findByText(/还没有可选的职场/)).toBeInTheDocument()
  })

  it('offers the province-and-city dictionary, and stops at the province for a municipality', async () => {
    show()
    const dialog = await openAdd()
    // nothing picked: the picker alone, and no box to type into until 其他（手填）is chosen
    const picker = cityOf(dialog, 'Base地')
    expect(within(dialog).queryByRole('textbox', { name: '其他城市' })).not.toBeInTheDocument()
    await userEvent.click(picker)
    const panel = cityPanel()
    expect(await within(panel).findByTitle('浙江')).toBeInTheDocument()
    expect(Array.from(panel.querySelectorAll('.ant-cascader-menu-item-content')).map((node) => node.textContent))
      .toEqual(['其他（手填）', '北京', '上海', '浙江'])
    // 浙江 is a province with cities under it; 上海 has none, so the province itself is the answer
    await userEvent.click(within(panel).getByTitle('上海'))
    expect(cityBox(picker)).toHaveTextContent('上海')
    expect(within(dialog).queryByRole('textbox', { name: '其他城市' })).not.toBeInTheDocument()
  })

  it('takes a city that is not in the dictionary as 其他（手填）', async () => {
    show()
    const dialog = await openAdd()
    await pickCity(cityOf(dialog, 'Base地'), '其他（手填）')
    // 其他（手填） is the no-code side: the picker holds no district of its own, the box below is where the answer
    // goes (and it is already there before anything is picked, which is where a typed city belongs)
    const text = cityText(dialog)
    await userEvent.type(text, '成都')
    expect(text).toHaveValue('成都')
    expect(cityBox(cityOf(dialog, 'Base地'))).not.toHaveTextContent('浙江')
  })

  it('starts an edit from the district the employee already has', async () => {
    show()
    const dialog = await openEdit('张三')
    const picker = cityOf(dialog, 'Base地')
    expect(cityBox(picker)).toHaveTextContent('浙江 / 杭州')
    await pickCity(picker, '浙江', '绍兴')
    await waitFor(() => expect(cityBox(picker)).toHaveTextContent('浙江 / 绍兴'))
  })

  it('creates with the district picked from 省 → 市, sending its code and no text', async () => {
    show()
    const create = vi.spyOn(employeeApi, 'create').mockResolvedValue(ok(li))
    const dialog = await openAdd()
    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '赵六')
    await pickCity(cityOf(dialog, 'Base地'), '浙江', '杭州')
    await save(dialog)
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ name: '赵六', district_code: '330100' })))
    expect(create.mock.calls[0][0]).not.toHaveProperty('base_city')
  })

  it('creates with the workplace and the trimmed city typed as 其他（手填）', async () => {
    show()
    const create = vi.spyOn(employeeApi, 'create').mockResolvedValue(ok(li))
    const dialog = await openAdd()
    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '赵六')
    await choose(selectOf(dialog, '职场'), '广州办公室')
    // the workplace filled the Base地 with its own city; 其他（手填）is where the reader puts theirs instead
    await pickCity(cityOf(dialog, 'Base地'), '其他（手填）')
    await userEvent.type(cityText(dialog), '  成都 ')
    await save(dialog)
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ name: '赵六', company_id: 1, workplace_id: 13, base_city: '成都' })))
    expect(create.mock.calls[0][0]).not.toHaveProperty('district_code')
  })

  it('fills an empty Base地 from the workplace that is picked, and leaves one the reader chose alone', async () => {
    show()
    const create = vi.spyOn(employeeApi, 'create').mockResolvedValue(ok(li))
    const dialog = await openAdd()
    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '赵六')
    // 广州办公室 sits in 绍兴: picking it answers the Base地 nobody has answered yet
    await choose(selectOf(dialog, '职场'), '广州办公室')
    expect(cityBox(cityOf(dialog, 'Base地'))).toHaveTextContent('浙江 / 绍兴')
    // what the reader picks comes first, also when another workplace is chosen afterwards
    await pickCity(cityOf(dialog, 'Base地'), '浙江', '杭州')
    await choose(selectOf(dialog, '职场'), '不设置')
    await choose(selectOf(dialog, '职场'), '广州办公室')
    expect(cityBox(cityOf(dialog, 'Base地'))).toHaveTextContent('浙江 / 杭州')
    await save(dialog)
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ workplace_id: 13, district_code: '330100' })))
  })

  it('fills an empty Base地 when the workplace is changed on an edit', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(li))
    // 李四 has neither a Base地 nor a workplace
    const dialog = await openEdit('李四')
    await choose(selectOf(dialog, '职场'), '广州办公室')
    expect(cityBox(cityOf(dialog, 'Base地'))).toHaveTextContent('浙江 / 绍兴')
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(2, expect.objectContaining({ workplace_id: 13, district_code: '330600' })))
  })

  it('creates without either when none is given (nothing sent)', async () => {
    show()
    const create = vi.spyOn(employeeApi, 'create').mockResolvedValue(ok(li))
    const dialog = await openAdd()
    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '赵六')
    await save(dialog)
    await waitFor(() => expect(create).toHaveBeenCalled())
    const body = create.mock.calls[0][0]
    expect(body.workplace_id).toBeUndefined()
    expect(body.base_city).toBeUndefined()
    expect(body.district_code).toBeUndefined()
  })

  it('marks a new employee as internal when the box is unchecked', async () => {
    show()
    const create = vi.spyOn(employeeApi, 'create').mockResolvedValue(ok(li))
    const dialog = await openAdd()
    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '内部人员')
    await userEvent.click(within(dialog).getByRole('checkbox', { name: '项目人员' }))
    await save(dialog)
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ name: '内部人员', is_project_resource: false })))
  })

  it('loads the internal flag on an edit without tagging the name', async () => {
    show()
    const internal = emp(4, '内部员工', { is_project_resource: false })
    vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [internal], total: 1, page: 1, pageSize: 20 }))
    vi.spyOn(employeeApi, 'get').mockResolvedValue(ok(internal))
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    const row = await rowOf('内部员工')
    expect(within(row).queryByText('内部')).not.toBeInTheDocument()
    expect(within(row).queryByText('非项目人员')).not.toBeInTheDocument()
    const dialog = await openEdit('内部员工')
    expect(within(dialog).getByText('工号 E4 · 在职')).toBeInTheDocument()
    expect(within(dialog).getByText(/非项目人员/)).toBeInTheDocument()
    expect(within(dialog).getByRole('checkbox', { name: '项目人员' })).not.toBeChecked()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(internal))
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(4, expect.objectContaining({ is_project_resource: false })))
  })

  it('starts an edit with what the employee has, and an untouched save sends the same values back', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(zhang))
    const dialog = await openEdit('张三')
    expect(selectBox(selectOf(dialog, '职场'))).toHaveTextContent('陆家嘴')
    expect(cityBox(cityOf(dialog, 'Base地'))).toHaveTextContent('浙江 / 杭州')
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ company_id: 1, workplace_id: 10, district_code: '330100' })))
    // one answer: a code is sent, the text side is left to the server to clear
    expect(update.mock.calls[0][1]).not.toHaveProperty('base_city')
  })

  it('keeps an inactive workplace the employee already has, marked as inactive', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(wang))
    const dialog = await openEdit('王五')
    expect(selectBox(selectOf(dialog, '职场'))).toHaveTextContent('北京办公室（已停用）')
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(3, expect.objectContaining({ workplace_id: 11 })))
  })

  it('keeps a workplace the employee has that has been deleted since (it is no longer in the list)', async () => {
    show()
    const gone = emp(4, '孙七', { workplace_id: 99, workplace: { id: 99, name: '已撤销职场' } })
    vi.spyOn(employeeApi, 'get').mockResolvedValue(ok(gone))
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(gone))
    vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [gone], total: 1, page: 1, pageSize: 20 }))
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    const dialog = await openEdit('孙七')
    expect(selectBox(selectOf(dialog, '职场'))).toHaveTextContent('已撤销职场（已停用）')
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(4, expect.objectContaining({ workplace_id: 99 })))
  })

  it('trims a city typed as 其他（手填） on an edit, and sends no code', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(zhang))
    const dialog = await openEdit('张三')
    // the employee is in a district; typing a city moves them to 其他（手填）
    await pickCity(cityOf(dialog, 'Base地'), '其他（手填）')
    await userEvent.type(cityText(dialog), '  深圳 ')
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ base_city: '深圳' })))
    expect(update.mock.calls[0][1]).not.toHaveProperty('district_code')
  })

  it('clears the workplace with 0 and the Base地 with the empty pair (always sent on an edit)', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(zhang))
    const dialog = await openEdit('张三')
    await choose(selectOf(dialog, '职场'), '不设置')
    await clearCity(cityOf(dialog, 'Base地'))
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ workplace_id: 0, district_code: null, base_city: '' })))
  })

  it('keeps the workplace when the company is changed in an edit', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(zhang))
    const dialog = await openEdit('张三')
    await choose(selectOf(dialog, '公司'), '子公司')
    expect(selectBox(selectOf(dialog, '职场'))).toHaveTextContent('陆家嘴')
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ company_id: 2, workplace_id: 10, district_code: '330100' })))
  })

  it('a batch writes the Base地 the way an edit does: the code, or the typed city', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(zhang))
    await userEvent.click(within(await rowOf('张三')).getByRole('checkbox'))
    await userEvent.click(screen.getByRole('button', { name: '批量调整属性' }))
    const dialog = await screen.findByRole('dialog', { name: '批量调整员工属性' })
    // 部门 is ticked to begin with and wants a department; the Base地 is what this batch is about
    await userEvent.click(within(dialog).getByRole('checkbox', { name: '调整所属部门' }))
    await userEvent.click(within(dialog).getByRole('checkbox', { name: '调整 Base 地' }))
    await pickCity(cityOf(dialog, 'Base地'), '浙江', '绍兴')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ district_code: '330600' })))
    expect(update.mock.calls[0][1]).not.toHaveProperty('base_city')
  })

  it('keeps the workplace when the same company is chosen again', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(zhang))
    const dialog = await openEdit('张三')
    await choose(selectOf(dialog, '公司'), '我司')
    expect(selectBox(selectOf(dialog, '职场'))).toHaveTextContent('陆家嘴')
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ workplace_id: 10 })))
  })
})

describe('EmployeeListPage: the narrow name column', () => {
  it('shows the whole name with the English name in a tooltip', async () => {
    const long = emp(5, '欧阳娜娜', { english_name: 'Nana Ouyang' })
    show()
    vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [long, li], total: 2, page: 1, pageSize: 20 }))
    const refreshBtn = screen.getByRole('button', { name: '刷新' })
    await userEvent.click(refreshBtn)
    refreshBtn.blur()
    await userEvent.unhover(refreshBtn)
    // antd hides a tooltip after a short leave delay, so the refresh one is still up for a moment.
    await waitFor(() => expect(screen.queryByRole('tooltip')).not.toBeInTheDocument())
    const row = await rowOf('欧阳娜娜')
    expect(within(row).getByText('(Nana Ouyang)', { exact: false })).toBeInTheDocument()
    await userEvent.hover(within(row).getByText('欧阳娜娜', { exact: false }))
    expect(await screen.findByRole('tooltip')).toHaveTextContent('欧阳娜娜 (Nana Ouyang)')
    await userEvent.unhover(within(row).getByText('欧阳娜娜', { exact: false }))
    await userEvent.hover(within(await rowOf('李四')).getByText('李四'))
    await waitFor(() => expect(screen.getByRole('tooltip')).toHaveTextContent(/^李四$/))
  })
})

describe('EmployeeListPage: details drawer', () => {
  it('shows the workplace, Base地, company display_name and hire_date in the table and drawer', async () => {
    show()
    const row = await rowOf('张三')
    expect(within(row).getByText('盛世云图')).toBeInTheDocument()
    expect(within(row).getByText('2024-03-15')).toBeInTheDocument()
    await userEvent.click(within(row).getByText('张三'))
    const drawer = await screen.findByRole('dialog', { name: '员工详情' })
    expect(within(drawer).getByText('公司').parentElement).toHaveTextContent('公司盛世云图')
    expect(within(drawer).getByText('Base地').parentElement).toHaveTextContent('Base地浙江 / 杭州')
    expect(within(drawer).getByText('职场').parentElement).toHaveTextContent('职场陆家嘴')
    expect(within(drawer).getByText('入职日期').parentElement).toHaveTextContent('入职日期2024-03-15')
  })
})

describe('EmployeeListPage: import', () => {
  const upload = async (csv: string) => {
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '导入' }))
    await screen.findByRole('dialog')
    const file = new File([csv], 'employees.csv', { type: 'text/csv' })
    if (typeof file.arrayBuffer !== 'function') {
      const bytes = new TextEncoder().encode(csv)
      Object.defineProperty(file, 'arrayBuffer', { value: async () => bytes.buffer })
    }
    await userEvent.upload(document.getElementById('import-dialog-file-input') as HTMLInputElement, file)
  }

  it('reads Base地 and 职场 from the file (English or Chinese header) and shows them in the preview', async () => {
    show()
    await upload('name,employee_no,base_city,workplace\n王小明,E100,成都,天府软件园\n李小红,E101,,\n')
    const dialog = await screen.findByRole('dialog')
    const preview = await within(dialog).findByText('王小明')
    const row = preview.closest('tr') as HTMLElement
    expect(within(row).getByText('成都')).toBeInTheDocument()
    expect(within(row).getByText('天府软件园')).toBeInTheDocument()
    const empty = within(dialog).getByText('李小红').closest('tr') as HTMLElement
    expect(within(empty).getAllByText('-').length).toBeGreaterThanOrEqual(2)
  })

  it('names each editable preview cell after its column and the row it edits', async () => {
    show()
    await upload('姓名,工号,等级,入职日期\n王小明,E100,高级,2024-01-15\n')
    const dialog = await screen.findByRole('dialog')
    const row = (await within(dialog).findByText('王小明')).closest('tr') as HTMLElement

    expect(within(row).getByLabelText('工号（王小明 行）')).toHaveValue('E100')
    expect(within(row).getByLabelText('入职日期（王小明 行）')).toHaveValue('2024-01-15')
    expect(within(row).getByRole('combobox', { name: '员工等级（王小明 行）' })).toBeInTheDocument()
    expect(within(row).getByRole('combobox', { name: '部门（留空不修改）（王小明 行）' })).toBeInTheDocument()
  })

  it('keeps the department optional: a blank cell reads 留空 and is sent without departments', async () => {
    show()
    const imp = vi.spyOn(employeeApi, 'import').mockResolvedValue(ok({ total: 1, created: 0, updated: 1, skipped: 0, errors: 0, rows: [] }))
    await upload('姓名,工号,等级\n王小明,E100,高级\n')
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByText('部门（留空不修改）')).toBeInTheDocument()
    const row = within(dialog).getByText('王小明').closest('tr') as HTMLElement
    expect(within(row).getByText('留空')).toBeInTheDocument()
    expect(within(dialog).queryByText('部分行存在问题（橙/红框），请在表格中直接填写后再提交')).not.toBeInTheDocument()
    await userEvent.click(await screen.findByRole('button', { name: '导入 1 条' }))
    await waitFor(() => expect(imp).toHaveBeenCalled())
    expect(imp.mock.calls[0][0][0]).toMatchObject({ name: '王小明', employee_no: 'E100', base_level: 'senior', department_ids: [] })
  })

  it('sends the two columns with the rows (also from the Chinese headers 姓名/Base地/职场)', async () => {
    show()
    const imp = vi.spyOn(employeeApi, 'import').mockResolvedValue(ok({ total: 1, created: 1, updated: 0, skipped: 0, errors: 0, rows: [] }))
    await upload('姓名,工号,Base地,职场\n王小明,E100,成都,天府软件园\n')
    await userEvent.click(await screen.findByRole('button', { name: '导入 1 条' }))
    await waitFor(() => expect(imp).toHaveBeenCalled())
    expect(imp.mock.calls[0][0][0]).toMatchObject({ name: '王小明', employee_no: 'E100', base_city: '成都', workplace: '天府软件园' })
  })

  it('turns department names and paths (the WeCom 部门 column) into IDs, and sends no client-only field', async () => {
    show(workplaces, [
      { id: 1, name: '数字盛世', children: [{ id: 2, name: 'BU5', children: [] }] },
      { id: 3, name: '子公司', children: [] },
    ])
    const imp = vi.spyOn(employeeApi, 'import').mockResolvedValue(ok({ total: 1, created: 1, updated: 0, skipped: 0, errors: 0, rows: [] }))
    await upload('姓名,工号,部门\n王小明,E100,数字盛世/BU5\n')
    await userEvent.click(await screen.findByRole('button', { name: '导入 1 条' }))
    await waitFor(() => expect(imp).toHaveBeenCalled())
    expect(imp.mock.calls[0][0][0]).toMatchObject({ name: '王小明', employee_no: 'E100', department_ids: [2] })
    expect(imp.mock.calls[0][0][0]).not.toHaveProperty('department_unmatched')
  })

  it('warns about a 部门 name it cannot place, and the warning goes away once the department is picked', async () => {
    show(workplaces, [{ id: 3, name: '子公司', children: [] }])
    await upload('姓名,工号,部门\n王小明,E100,江苏盛世云图数字科技有限公司/BU5\n')
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByText(/找不到唯一对应的部门/)).toBeInTheDocument()
    const row = within(dialog).getByText('王小明').closest('tr') as HTMLElement
    const department = within(row).getAllByRole('combobox').at(-1)!
    const dropdown = await openSelect(department)
    await userEvent.click(within(dropdown).getByTitle('子公司'))
    await waitFor(() => expect(within(dialog).queryByText(/找不到唯一对应的部门/)).not.toBeInTheDocument())
  })
})

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

describe('EmployeeListPage: why a save failed', () => {
  it('says the employee number is taken when the server answers 409', async () => {
    show()
    vi.spyOn(employeeApi, 'create').mockRejectedValue(httpError(409, { code: 'EMPLOYEE_NO_TAKEN', message: '工号已存在' }))
    const dialog = await openAdd()
    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '赵六')
    await save(dialog)
    expect(await screen.findByText('工号已存在')).toBeInTheDocument()
    expect(screen.queryByText(i18n.t('employee.toast.createError'))).not.toBeInTheDocument()
  })

  it('names the field a 400 points at', async () => {
    show()
    vi.spyOn(employeeApi, 'update').mockRejectedValue(httpError(400, { code: 'EMPLOYEE_BASE_CITY_TOO_LONG', message: 'Base地不能超过 50 个字符', details: { field: 'base_city', max: 50 } }))
    const dialog = await openEdit('张三')
    await save(dialog)
    expect(await screen.findByText('Base地不能超过 50 个字符')).toBeInTheDocument()
  })

  it('keeps its own words when the server cannot be reached', async () => {
    show()
    vi.spyOn(employeeApi, 'create').mockRejectedValue(new Error('Network Error'))
    const dialog = await openAdd()
    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '赵六')
    await save(dialog)
    expect(await screen.findByText(i18n.t('employee.toast.createError'))).toBeInTheDocument()
  })
})

// employee:view-sensitive (birth date, address, emergency contact) and employee:view-salary (the pay) are two
// permissions: the recruiter onboards with the first and reads no payroll with the second.
describe('EmployeeListPage: the personal fields and the pay', () => {
  const withPersonal = { ...zhang, birth_date: '1990-05-01T00:00:00Z', emergency_contact: '张三丰' }

  const openDetails = async (goToHr = true) => {
    vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [withPersonal, li, wang], total: 3, page: 1, pageSize: 20 }))
    mockDistrict()
    vi.spyOn(employeeApi, 'get').mockResolvedValue(ok(withPersonal))
    vi.spyOn(employeeApi, 'getAuditLogs').mockResolvedValue(ok({ items: [], total: 0 }))
    const hrProfile = vi.spyOn(employeeApi, 'listSalaryRecords').mockResolvedValue(ok([{ id: 1, employee_id: 1, kind: 'onboarding', salary: 25000, salary_frequency: 'monthly', effective_date: '2025-01-01', reason: '', created_by: 'admin', created_at: '2025-01-01T00:00:00Z', status: 'current' }]))
    vi.spyOn(companyApi, 'list').mockResolvedValue(ok(companies))
    vi.spyOn(workplaceApi, 'list').mockResolvedValue(ok(workplaces))
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)
    vi.spyOn(positionConfigApi, 'getActive').mockResolvedValue(ok([]) as never)
    vi.spyOn(techStackConfigApi, 'listActive').mockResolvedValue(ok([]) as never)
    vi.spyOn(projectApi, 'options').mockResolvedValue(ok([]) as never)
    renderWithProviders(<EmployeeListPage />)
    const row = await rowOf('张三')
    await userEvent.click(within(row).getByText('张三'))
    const drawer = await screen.findByRole('dialog', { name: '员工详情' })
    if (goToHr) await userEvent.click(within(drawer).getByRole('tab', { name: '人事' }))
    return { drawer, hrProfile }
  }

  it('shows the birth date but no pay to the recruiter', async () => {
    useAuthStore.setState({ permissions: ['employee:view', 'employee:view-sensitive'], user: null })
    const { drawer, hrProfile } = await openDetails()
    expect(await within(drawer).findByText('出生日期')).toBeInTheDocument()
    expect(within(drawer).getByText('张三丰')).toBeInTheDocument()
    expect(within(drawer).queryByText('当前薪资')).not.toBeInTheDocument()
    expect(hrProfile).not.toHaveBeenCalled()
  })

  it('shows the pay to whoever may read it, next to the personal fields', async () => {
    useAuthStore.setState({ permissions: ['employee:view', 'employee:view-sensitive', 'employee:view-salary'], user: null })
    const { drawer, hrProfile } = await openDetails()
    expect(await within(drawer).findByText('当前薪资')).toBeInTheDocument()
    expect((await within(drawer).findAllByText(/25,000/)).length).toBeGreaterThan(0)
    expect(within(drawer).getByText('出生日期')).toBeInTheDocument()
    expect(hrProfile).toHaveBeenCalledWith(1)
  })

  it('has no HR tab for someone with none of the three HR permissions', async () => {
    useAuthStore.setState({ permissions: ['employee:view'], user: null })
    const { drawer } = await openDetails(false)
    expect(within(drawer).getByRole('tab', { name: '概览' })).toBeInTheDocument()
    expect(within(drawer).getByRole('tab', { name: '项目与资产' })).toBeInTheDocument()
    expect(within(drawer).getByRole('tab', { name: '变更记录' })).toBeInTheDocument()
    expect(within(drawer).queryByRole('tab', { name: '人事' })).not.toBeInTheDocument()
  })

  it('opens on the overview and loads the pay only once the HR tab is opened', async () => {
    useAuthStore.setState({ permissions: ['employee:view', 'employee:view-salary'], user: null })
    const { drawer, hrProfile } = await openDetails(false)
    expect(within(drawer).getByText('基本信息')).toBeInTheDocument()
    expect(within(drawer).queryByText('当前薪资')).not.toBeInTheDocument()
    expect(hrProfile).not.toHaveBeenCalled()
    await userEvent.click(within(drawer).getByRole('tab', { name: '人事' }))
    expect(await within(drawer).findByText('当前薪资')).toBeInTheDocument()
    expect(within(drawer).queryByText('基本信息')).not.toBeInTheDocument()
    await userEvent.click(within(drawer).getByRole('tab', { name: '概览' }))
    expect(within(drawer).getByText('基本信息')).toBeInTheDocument()
  })
})

describe('EmployeeListPage: projects in the list', () => {
  const busy = emp(4, '赵六', {
    projects: [
      { id: 7, name: '甲项目', code: 'P-7', assignment_id: 70, allocation_pct: 60, join_date: '2024-01-01' },
      { id: 8, name: '乙项目', assignment_id: 80, allocation_pct: 40, join_date: '2024-02-01' },
    ],
    email: 'zhao@example.com',
    phone: '13800000000',
  })
  const idle = emp(5, '钱七')

  const showProjects = () => {
    vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [busy, idle], total: 2, page: 1, pageSize: 20 }))
    mockDistrict()
    vi.spyOn(companyApi, 'list').mockResolvedValue(ok(companies))
    vi.spyOn(workplaceApi, 'list').mockResolvedValue(ok([]))
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)
    vi.spyOn(positionConfigApi, 'getActive').mockResolvedValue(ok([]) as never)
    vi.spyOn(techStackConfigApi, 'listActive').mockResolvedValue(ok([]) as never)
    vi.spyOn(projectApi, 'options').mockResolvedValue(ok([]) as never)
    renderWithProviders(<EmployeeListPage />)
  }

  it('shows each running project with its share, "-" when there is none, and no email or phone column', async () => {
    showProjects()
    const row = await rowOf('赵六')
    expect(within(row).getByText('甲项目 60%')).toBeInTheDocument()
    expect(within(row).getByText('乙项目 40%')).toBeInTheDocument()
    expect(within(row).queryByText('zhao@example.com')).not.toBeInTheDocument()
    expect(within(row).queryByText('13800000000')).not.toBeInTheDocument()
    expect(screen.queryByRole('columnheader', { name: '邮箱' })).not.toBeInTheDocument()
    expect(screen.queryByRole('columnheader', { name: '手机' })).not.toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: '项目' })).toBeInTheDocument()
    expect(within(await rowOf('钱七')).getAllByText('-').length).toBeGreaterThanOrEqual(1)
  })

  it('offers joining a project and leaving each one the person is on', async () => {
    showProjects()
    const row = await rowOf('赵六')
    await userEvent.click(within(row).getByRole('button', { name: '项目操作' }))
    expect(await screen.findByRole('menuitem', { name: '加入项目' })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: '转出 / 退出：甲项目' })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: '转出 / 退出：乙项目' })).toBeInTheDocument()
  })

  it('only offers joining for a person with no project', async () => {
    showProjects()
    const row = await rowOf('钱七')
    await userEvent.click(within(row).getByRole('button', { name: '项目操作' }))
    expect(await screen.findByRole('menuitem', { name: '加入项目' })).toBeInTheDocument()
    expect(screen.getAllByRole('menuitem')).toHaveLength(1)
  })

  it('hides the project actions from someone who cannot edit', async () => {
    useAuthStore.setState({ permissions: ['employee:view'], user: null })
    showProjects()
    const row = await rowOf('赵六')
    expect(within(row).queryByRole('button', { name: '项目操作' })).not.toBeInTheDocument()
  })
})

// Resigning is one request: the server ends the assignments and returns the assets in the same transaction, so the
// page never leaves an employee half offboarded when one of several calls fails.
describe('EmployeeListPage: resign', () => {
  const assignment = { id: 70, employee_id: 1, project_id: 7, project: { id: 7, name: '甲项目' }, role: '开发', allocation_pct: 60, status: 'active' }
  const laptop = { id: 9, name: '笔记本', asset_no: 'A-9', asset_type: 'laptop', status: 'assigned', assigned_to: 1 }

  const openResign = async () => {
    show()
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [assignment], total: 1, page: 1, page_size: 100 }) as never)
    vi.spyOn(assetApi, 'list').mockResolvedValue(ok({ items: [laptop], total: 1, page: 1, page_size: 200 }) as never)
    const leave = vi.spyOn(allocationApi, 'leaveProject')
    const unassign = vi.spyOn(assetApi, 'unassign')
    await userEvent.click(within(await rowOf('张三')).getByRole('button', { name: '办理离职' }))
    const dialog = await screen.findByRole('dialog', { name: /张三/ })
    expect(await within(dialog).findByText('甲项目 (开发)')).toBeInTheDocument()
    expect(await within(dialog).findByText('笔记本 (A-9)')).toBeInTheDocument()
    return { dialog, leave, unassign }
  }

  it('sends one resign request and reports what the server ended and returned', async () => {
    const { dialog, leave, unassign } = await openResign()
    const resign = vi.spyOn(employeeApi, 'resign').mockResolvedValue(ok({ ...zhang, status: 'resigned', ended_assignments: 1, returned_assets: 1 }) as never)
    expect(within(dialog).queryByRole('checkbox', { name: /投入|分配/ })).not.toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: '确认办理离职' }))
    await waitFor(() => expect(resign).toHaveBeenCalledTimes(1))
    expect(resign).toHaveBeenCalledWith(1, expect.objectContaining({ return_assets: true }))
    expect(leave).not.toHaveBeenCalled()
    expect(unassign).not.toHaveBeenCalled()
    expect(await screen.findByText(i18n.t('lifecycle.resign.success', { name: '张三', allocCount: 1, assetCount: 1 }))).toBeInTheDocument()
  })

  it('keeps the assets when the return box is cleared', async () => {
    const { dialog } = await openResign()
    const resign = vi.spyOn(employeeApi, 'resign').mockResolvedValue(ok({ ...zhang, status: 'resigned', ended_assignments: 1, returned_assets: 0 }) as never)
    await userEvent.click(within(dialog).getByRole('checkbox', { name: i18n.t('lifecycle.resign.autoReturnAssets') }))
    await userEvent.click(within(dialog).getByRole('button', { name: '确认办理离职' }))
    await waitFor(() => expect(resign).toHaveBeenCalledWith(1, expect.objectContaining({ return_assets: false })))
  })

  it('lists the plans and suspended assignments the resignation will also end', async () => {
    // the server ends every assignment that has not left, so a plan the dialog hid would be dropped unseen
    const planned = { ...assignment, id: 71, project: { id: 8, name: '乙项目' }, role: '顾问', allocation_pct: 40, status: 'planned', join_date: '2026-12-01' }
    const suspended = { ...assignment, id: 72, project: { id: 9, name: '丙项目' }, role: '开发', allocation_pct: 0, status: 'suspended' }
    const ended = { ...assignment, id: 73, project: { id: 10, name: '丁项目' }, status: 'left' }
    show()
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [assignment, planned, suspended, ended], total: 4, page: 1, page_size: 100 }) as never)
    vi.spyOn(assetApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 200 }) as never)
    await userEvent.click(within(await rowOf('张三')).getByRole('button', { name: '办理离职' }))
    const dialog = await screen.findByRole('dialog', { name: /张三/ })

    expect(await within(dialog).findByText('乙项目 (顾问)')).toBeInTheDocument()
    expect(within(dialog).getByText('计划入场')).toBeInTheDocument()
    expect(within(dialog).getByText('丙项目 (开发)')).toBeInTheDocument()
    expect(within(dialog).getByText('暂停')).toBeInTheDocument()
    // one that already left is not something the resignation ends
    expect(within(dialog).queryByText('丁项目 (开发)')).not.toBeInTheDocument()
    expect(within(dialog).getByText(i18n.t('lifecycle.resign.sectionAllocations', { count: 3 }))).toBeInTheDocument()
  })

  it('shows why the server refused and keeps the dialog open', async () => {
    const { dialog } = await openResign()
    const message = '该员工有 1 项投入在离职日期之后才开始，请先在项目中移除'
    vi.spyOn(employeeApi, 'resign').mockRejectedValue(httpError(409, { code: 'EMPLOYEE_RESIGN_FUTURE_ASSIGNMENT', message, details: { count: 1 } }))
    await userEvent.click(within(dialog).getByRole('button', { name: '确认办理离职' }))
    expect(await screen.findByText(message)).toBeInTheDocument()
    expect(dialog).toBeInTheDocument()
  })
})

describe('EmployeeListPage: the history tab', () => {
  const history = {
    postings: [
      { department_id: 2, department_name: '研发中心', is_primary: true, from: '2024-03-15', to: '2025-01-01' },
      { department_id: 3, department_name: '产品中心', is_primary: true, from: '2025-01-01', to: null },
    ],
    assignments: [
      { id: 5, project_id: 6, project_name: '示例项目', status: 'active', percentage: 80, join_date: '2024-04-01', leave_date: null, planned_leave: null },
    ],
  }

  const openHistory = async () => {
    show()
    const timeline = vi.spyOn(employeeApi, 'timeline').mockResolvedValue(ok(history))
    const row = await rowOf('张三')
    await userEvent.click(within(row).getByText('张三'))
    const drawer = await screen.findByRole('dialog', { name: '员工详情' })
    return { drawer, timeline }
  }

  it('reads the record only when the tab is opened, and shows both halves of it', async () => {
    const { drawer, timeline } = await openHistory()
    expect(timeline).not.toHaveBeenCalled()
    await userEvent.click(within(drawer).getByRole('tab', { name: '任职与投入' }))
    const postings = await within(drawer).findByTestId('employee-timeline-postings')
    expect(within(postings).getAllByRole('listitem')).toHaveLength(2)
    expect(within(postings).getByText('2025-01-01 — 至今')).toBeInTheDocument()
    const stays = within(drawer).getByTestId('employee-timeline-assignments')
    expect(within(stays).getByText('示例项目')).toBeInTheDocument()
    expect(timeline).toHaveBeenCalledWith(1)
  })
})

describe('EmployeeListPage: the day a department change applies from', () => {
  it('offers the day on an edit only, and sends it with the departments', async () => {
    show()
    const add = await openAdd()
    expect(within(add).queryByLabelText('生效日期')).not.toBeInTheDocument()
    await userEvent.keyboard('{Escape}')

    const update = vi.spyOn(employeeApi, 'update').mockResolvedValue(ok(zhang))
    const dialog = await openEdit('张三')
    const field = within(dialog).getByLabelText('生效日期')
    expect(field).toHaveValue(new Date().toISOString().slice(0, 10))
    // the hint under the field is a sentence, not a key whose namespace is wrong
    expect(within(dialog).getByText('部门调整的生效日：不能晚于今天；早于第一条任职记录时按第一条记录算。')).toBeInTheDocument()
    fireEvent.change(field, { target: { value: '2024-09-01' } })
    await save(dialog)
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ effective_date: '2024-09-01' })))
  })

  it('says where a change dated inside a closed month is settled', async () => {
    useAuthStore.setState({ permissions: ['employee:view', 'employee:edit', 'settlement:view'], user: null })
    show()
    const closed = vi.spyOn(settlementApi, 'closedThrough').mockResolvedValue(ok({ closed_through: '2026-09' }) as never)
    const dialog = await openEdit('张三')
    const field = within(dialog).getByLabelText('生效日期')

    // a draft month settles as usual, so the plain hint stays
    fireEvent.change(field, { target: { value: '2026-10-15' } })
    expect(within(dialog).getByText('部门调整的生效日：不能晚于今天；早于第一条任职记录时按第一条记录算。')).toBeInTheDocument()

    // the closed month itself and anything before it: the difference waits for the next close
    fireEvent.change(field, { target: { value: '2026-09-30' } })
    expect(await within(dialog).findByText('2026-09 已关账：这次变更照常记录，差额将计入下月结算调整。')).toBeInTheDocument()
    fireEvent.change(field, { target: { value: '2026-08-01' } })
    expect(within(dialog).getByText('2026-09 已关账：这次变更照常记录，差额将计入下月结算调整。')).toBeInTheDocument()
    expect(closed).toHaveBeenCalledTimes(1)
  })

  it('does not ask the settlement anything for someone who cannot read it', async () => {
    show()
    const closed = vi.spyOn(settlementApi, 'closedThrough')
    const dialog = await openEdit('张三')
    expect(within(dialog).getByLabelText('生效日期')).toHaveValue(new Date().toISOString().slice(0, 10))
    expect(within(dialog).getByText('部门调整的生效日：不能晚于今天；早于第一条任职记录时按第一条记录算。')).toBeInTheDocument()
    expect(closed).not.toHaveBeenCalled()
  })
})

// The stored status is not the answer a manager wants: a resignation dated in the future is already
// status='resigned' while the person is still here, and someone hired next month is active but not here yet.
describe('EmployeeListPage: the employment views', () => {
  const staying = emp(1, '张三', { hire_date: '2015-01-01T00:00:00Z' })
  const left = emp(2, '李四', { status: 'resigned', hire_date: '2015-01-01T00:00:00Z', resign_date: '2020-01-01T00:00:00Z' })
  const leaving = emp(3, '王五', { status: 'resigned', hire_date: '2015-01-01T00:00:00Z', resign_date: '2099-12-31T00:00:00Z' })

  it('opens on the people employed today and asks for that view, not for a status', async () => {
    const list = show(workplaces, [], [], [staying, leaving])
    await screen.findByText('张三')
    expect(list.mock.calls[0][0]).toEqual(expect.objectContaining({ employment: 'current' }))
    expect(list.mock.calls[0][0]).not.toHaveProperty('status')
    expect(within(await rowOf('张三')).getByText('在职')).toBeInTheDocument()
    expect(within(await rowOf('王五')).getByText('待离职')).toBeInTheDocument()
  })

  it('reads former staff newest resignation first, with the date, the tenure and their last department', async () => {
    const list = show(workplaces, [], [], [staying, left, leaving])
    await screen.findByText('张三')
    await userEvent.click(viewSwitch('已离职'))

    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({
      employment: 'left', sort: 'resign_date', order: 'desc',
    })))
    // A sortable header's accessible name also carries its sort button, so match on the title text.
    const header = (title: string) => screen.getAllByRole('columnheader').find((h) => h.textContent === title)
    expect(header('离职日期')).toBeTruthy()
    expect(header('司龄')).toBeTruthy()
    expect(header('末属部门')).toBeTruthy()

    const row = await rowOf('李四')
    expect(within(row).getByText('2020-01-01')).toBeInTheDocument()
    expect(within(row).getByText('5年')).toBeInTheDocument()
    expect(within(row).getByText('已离职')).toBeInTheDocument()
    // nobody to assign or resign, and nothing to batch
    expect(within(row).queryByRole('button', { name: '项目操作' })).not.toBeInTheDocument()
    expect(within(row).queryByRole('button', { name: '办理离职' })).not.toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
  })

  it('narrows the current view to the people leaving soon, and forgets the flag when the view changes', async () => {
    const list = show(workplaces, [], [], [staying, leaving])
    await screen.findByText('张三')
    await userEvent.click(screen.getByLabelText('仅看待离职'))
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ employment: 'upcoming' })))

    await userEvent.click(viewSwitch('全部'))
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ employment: 'all' })))
    expect(list.mock.calls.at(-1)![0]).not.toHaveProperty('upcomingOnly')
    expect(screen.queryByLabelText('仅看待离职')).not.toBeInTheDocument()
  })

  it('exports what the open view shows, under its own name', async () => {
    const list = show(workplaces, [], [], [staying, left])
    await screen.findByText('张三')
    await userEvent.click(viewSwitch('已离职'))
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ employment: 'left' })))
    list.mockClear()
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    // the export re-reads with the same view, without the page it shows now
    await waitFor(() => expect(list).toHaveBeenCalledWith(expect.objectContaining({ employment: 'left', page: 1, page_size: 1000 })))
  })

  it('writes the dictionary name of the Base地 into the file, and the city that was typed when there is none', async () => {
    show(workplaces, [], [], [zhang, li, wang])
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    const written = vi.mocked(exportToExcel)
    await waitFor(() => expect(written).toHaveBeenCalled())
    const [, columns, rows] = written.mock.calls.at(-1) as [string, { header: string; value: (r: Employee) => unknown }[], Employee[]]
    const baseCity = columns.find((c) => c.header === 'Base地')
    expect(baseCity).toBeDefined()
    // 张三 picked 浙江 / 杭州 from the dictionary, 王五 typed 北京, 李四 has nothing
    expect(rows.map((r) => baseCity!.value(r))).toEqual(['浙江 / 杭州', '', '北京'])
  })
})

// The strip wraps on a narrow window, and a control that arrives on a line of its own still has to say what it is:
// a placeholder or a bare funnel icon no longer carries that, so the words sit inside the control itself.
describe('EmployeeListPage: the filters name themselves', () => {
  it('writes the name inside every control of the row, not beside it', async () => {
    show()
    await screen.findByText('张三')
    // the search box names itself as its placeholder
    expect(screen.getByPlaceholderText('搜索姓名')).toBeInTheDocument()
    // the department picker draws its name in the box and reads it out the same way
    expect(within(deptFilter().parentElement as HTMLElement).getByText('部门')).toBeInTheDocument()
    expect(deptFilter()).toHaveAccessibleName('部门')
    // the view switch names itself through its options, and no label stands beside it
    for (const name of ['在职', '已离职', '全部']) expect(viewSwitch(name)).toBeInTheDocument()
    expect(screen.queryByText('姓名/工号')).not.toBeInTheDocument()
    // the panel button says what it opens rather than showing a funnel on its own
    expect(screen.getByRole('button', { name: '更多筛选' })).toHaveTextContent('筛选')
  })

  it('names each dropdown in the 更多筛选 panel', async () => {
    show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    for (const name of ['公司', '项目', '岗位', '岗位层级', '职场', '性别', 'Base地']) {
      expect(await screen.findByRole('combobox', { name })).toBeInTheDocument()
      // the name is on screen too, not just the accessible name
      expect(screen.getAllByText(name).length).toBeGreaterThan(0)
    }
  })
})

// Every check the page used to make at submit now lives in the form, so its message is written under the field it
// belongs to and nothing is sent while it stands.
describe('EmployeeListPage: what the forms refuse', () => {
  it('writes under the name what a new employee is missing, and sends nothing', async () => {
    show()
    const create = vi.spyOn(employeeApi, 'create')
    const dialog = await openAdd()
    await save(dialog)
    expect(await within(dialog).findByText('请填写必填字段')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()

    await userEvent.type(within(dialog).getByLabelText(/^姓名/), '赵六')
    await save(dialog)
    await waitFor(() => expect(create).toHaveBeenCalled())
  })

  it('writes under the day what a resignation is missing, and sends nothing', async () => {
    show()
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(assetApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 200 }) as never)
    const resign = vi.spyOn(employeeApi, 'resign')
    await userEvent.click(within(await rowOf('张三')).getByRole('button', { name: '办理离职' }))
    const dialog = await screen.findByRole('dialog', { name: /张三/ })
    fireEvent.change(within(dialog).getByLabelText(/^离职日期/), { target: { value: '' } })
    await userEvent.click(within(dialog).getByRole('button', { name: '确认办理离职' }))
    expect(await within(dialog).findByText('请选择离职日期')).toBeInTheDocument()
    expect(resign).not.toHaveBeenCalled()
  })

  it('writes what a batch is missing under the box that asks for it, and sends nothing', async () => {
    show()
    const update = vi.spyOn(employeeApi, 'update')
    await userEvent.click(within(await rowOf('张三')).getByRole('checkbox'))
    await userEvent.click(screen.getByRole('button', { name: '批量调整属性' }))
    const dialog = await screen.findByRole('dialog', { name: '批量调整员工属性' })

    // nothing ticked: the first box carries the message for the whole question
    await userEvent.click(within(dialog).getByRole('checkbox', { name: '调整所属部门' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await within(dialog).findByText('请至少勾选一项要调整的属性')).toBeInTheDocument()

    // a department batch with no department: the picker carries its own
    await userEvent.click(within(dialog).getByRole('checkbox', { name: '调整所属部门' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await within(dialog).findByText('请选择至少一个所属部门')).toBeInTheDocument()
    expect(update).not.toHaveBeenCalled()
  })

  it('hands over the return box even for someone with no asset to hand back', async () => {
    show()
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(assetApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 200 }) as never)
    const resign = vi.spyOn(employeeApi, 'resign').mockResolvedValue(ok({ ...zhang, status: 'resigned', ended_assignments: 0, returned_assets: 0 }) as never)
    await userEvent.click(within(await rowOf('张三')).getByRole('button', { name: '办理离职' }))
    const dialog = await screen.findByRole('dialog', { name: /张三/ })
    // the box is not drawn for an empty list: the day and the default answer still reach the server
    expect(within(dialog).queryByRole('checkbox', { name: /归还/ })).not.toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: '确认办理离职' }))
    await waitFor(() => expect(resign).toHaveBeenCalledWith(1, expect.objectContaining({ return_assets: true })))
  })
})

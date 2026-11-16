import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { companyApi, type Company } from '@/modules/company/api'
import { clientApi, type Client } from '@/modules/project/api'
import { districtApi, type District } from '@/modules/district/api'
import { workplaceApi, type Workplace } from '../api'
import { WorkplaceSettings } from './WorkplaceSettings'

const companies = [{ id: 1, name: '我司' }, { id: 2, name: '子公司' }] as Company[]
const clients = [{ id: 7, name: '滴滴' }, { id: 8, name: '蚂蚁' }] as Client[]
const hq = {
  id: 10, company_id: 1, company_name: '我司', client_id: null, client_name: '', name: '上海总部', type: 'own', district_code: '310000', district_name: '上海', address: '浦东新区世纪大道 1 号',
  is_active: true, employee_count: 3,
} as Workplace
const annex = {
  id: 11, company_id: 2, company_name: '子公司', client_id: null, client_name: '', name: '杭州办公室', type: 'isv', district_code: null, district_name: null, address: '',
  is_active: false, employee_count: 0,
} as Workplace
const site = {
  id: 12, company_id: null, company_name: '', client_id: 7, client_name: '滴滴', name: '杭州驻场', type: 'onsite', district_code: null, district_name: null, address: '',
  is_active: true, employee_count: 0,
} as Workplace

// The 省-市 dictionary as 城市 fields read it: a province with a city under it, and a municipality, which is a leaf.
const districts: District[] = [
  { code: '310000', name: '上海', level: 1, parent_code: null },
  { code: '330000', name: '浙江', level: 1, parent_code: null },
  { code: '330100', name: '杭州', level: 2, parent_code: '330000' },
]

const ok = <T,>(data: T) => ({ success: true as const, data })
const httpError = (status: number) => Promise.reject({ response: { status, data: { error: { message: 'server words' } } } })

// jsdom has no layout; give the grid a size so it renders its rows.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1200)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1200)
  useAuthStore.setState({ permissions: ['config:edit'], user: null })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = (list: Workplace[] = [hq, annex]) => {
  vi.spyOn(companyApi, 'list').mockResolvedValue(ok(companies))
  vi.spyOn(clientApi, 'list').mockResolvedValue(ok({ items: clients, total: clients.length, page: 1, pageSize: 1000 }))
  vi.spyOn(districtApi, 'list').mockResolvedValue(ok(districts))
  const listSpy = vi.spyOn(workplaceApi, 'list').mockResolvedValue(ok(list))
  renderWithProviders(<WorkplaceSettings />)
  return listSpy
}
const rowOf = async (text: string) => (await screen.findByText(text)).closest('tr') as HTMLElement

// antd keeps a hidden copy of the options in the combobox's own listbox and the clickable ones in the popup, which is
// found through the combobox's `aria-controls` (a closed popup stays in the page).
const openList = async (scope: HTMLElement, name: string | RegExp) => {
  const input = within(scope).getByRole('combobox', { name })
  if (input.getAttribute('aria-expanded') !== 'true') await userEvent.click(input)
  return waitFor(() => {
    const listId = input.getAttribute('aria-controls')
    const dropdown = listId ? document.getElementById(listId)?.closest('.ant-select-dropdown') : null
    if (!dropdown || dropdown.classList.contains('ant-select-dropdown-hidden')) throw new Error(`the list of ${name} is not open`)
    return dropdown as HTMLElement
  })
}
const optionsOf = async (scope: HTMLElement, name: string | RegExp) =>
  Array.from((await openList(scope, name)).querySelectorAll('.ant-select-item-option-content')).map((node) => node.textContent)
const pick = async (scope: HTMLElement, label: string, option: string) => {
  const list = await openList(scope, new RegExp(label))
  await userEvent.click(within(list).getByText(option, { selector: '.ant-select-item-option-content' }))
}

// The 城市 control: the 省-市 picker (antd Cascader), whose choice lives in the box around its input, and the panel it
// opens (a portal, so it is found on the document).
const cityOf = (scope: HTMLElement, label: string) => within(scope).getByRole('combobox', { name: label })
const cityBox = (picker: HTMLElement) => picker.closest('.ant-cascader') as HTMLElement
const pickCity = async (picker: HTMLElement, ...names: string[]) => {
  if (picker.getAttribute('aria-expanded') !== 'true') await userEvent.click(picker)
  const panel = document.querySelector('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)') as HTMLElement
  for (const name of names) await userEvent.click(await within(panel).findByTitle(name))
}
const clearCity = (picker: HTMLElement) => userEvent.click(picker.closest('.ant-select')!.querySelector('.ant-select-clear') as HTMLElement)

describe('WorkplaceSettings', () => {
  it('lists the workplaces with type, company, city, address and status, "-" for what is empty', async () => {
    show()
    const row = await rowOf('上海总部')
    expect(within(row).getAllByText('我司')).toHaveLength(2) // the type 我司 and the company named 我司
    expect(within(row).getByText('上海')).toBeInTheDocument() // the dictionary city of the workplace
    expect(within(row).getByText('浦东新区世纪大道 1 号')).toBeInTheDocument()
    expect(within(row).getByText('启用')).toBeInTheDocument()
    const other = await rowOf('杭州办公室')
    expect(within(other).getByText('ISV')).toBeInTheDocument()
    expect(within(other).getByText('停用')).toBeInTheDocument()
    // neither a city nor an address was filled in, and each of the two says so
    expect(within(other).getAllByText('-')).toHaveLength(2)
  })

  it('shows the client instead of the company for an on-site workplace', async () => {
    show([site])
    const row = await rowOf('杭州驻场')
    expect(within(row).getByText('驻场')).toBeInTheDocument()
    expect(within(row).getByText('滴滴')).toBeInTheDocument()
  })

  it('narrows the list by company and by the search text on the server', async () => {
    const list = show()
    await screen.findByText('上海总部')
    await userEvent.click(screen.getByRole('combobox', { name: '公司' }))
    await userEvent.click(await screen.findByText('子公司', { selector: '.ant-select-item-option-content' }))
    await waitFor(() => expect(list).toHaveBeenLastCalledWith({ company_id: 2, q: undefined }))
    await userEvent.type(screen.getByPlaceholderText('搜索名称'), '杭')
    await waitFor(() => expect(list).toHaveBeenLastCalledWith({ company_id: 2, q: '杭' }))
  })

  it('keeps the order of the server (我司 first, then pinyin) and narrows the list by type', async () => {
    const own2 = { ...hq, id: 12, name: '北京办公室' }
    const list = show([hq, own2, annex])
    await screen.findByText('上海总部')
    const names = () => screen.getAllByRole('row').slice(1).map((r) => within(r).queryByText(/上海总部|北京办公室|杭州办公室/)?.textContent)
    expect(names()).toEqual(['上海总部', '北京办公室', '杭州办公室'])
    await userEvent.click(screen.getByRole('combobox', { name: '类型' }))
    expect(await optionsOf(document.body, '类型')).toEqual(['全部', '我司', 'ISV', '驻场'])
    await userEvent.click(within(await openList(document.body, '类型')).getByText('ISV', { selector: '.ant-select-item-option-content' }))
    await waitFor(() => expect(screen.queryByText('上海总部')).not.toBeInTheDocument())
    expect(screen.getByText('杭州办公室')).toBeInTheDocument()
    expect(screen.queryByText('北京办公室')).not.toBeInTheDocument()
    await pick(document.body, '类型', '我司')
    await waitFor(() => expect(screen.queryByText('杭州办公室')).not.toBeInTheDocument())
    expect(names()).toEqual(['上海总部', '北京办公室'])
    expect(list).toHaveBeenCalledTimes(1) // the whole list is already here, the type filter needs no request
  })

  it('creates a workplace with the company, trimmed name and address, of type 我司 unless chosen otherwise; there is no alias or order to fill in', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create').mockResolvedValue(ok(hq))
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    await pick(dialog, '所属公司', '子公司')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '  深圳中心  ')
    expect(within(dialog).queryByLabelText(/别名/)).not.toBeInTheDocument()
    expect(within(dialog).queryByLabelText(/排序/)).not.toBeInTheDocument()
    expect(within(dialog).getByRole('combobox', { name: /职场类型/ }).closest('.ant-select')).toHaveTextContent('我司')
    await userEvent.type(within(dialog).getByLabelText('职场地址'), '南山区科技园')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith({
      company_id: 2, name: '深圳中心', type: 'own', address: '南山区科技园', offer_salary_structure: '', offer_social_insurance_note: '', is_active: true,
    }))
  })

  it('creates a workplace with a province and a city from the dictionary, next to its detailed address', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create').mockResolvedValue(ok(hq))
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    // nothing picked yet: the workplace has no city of its own to show
    expect(cityBox(cityOf(dialog, '城市'))).toHaveTextContent('选择或输入城市')
    await pickCity(cityOf(dialog, '城市'), '浙江', '杭州')
    expect(cityBox(cityOf(dialog, '城市'))).toHaveTextContent('浙江 / 杭州')
    await pick(dialog, '所属公司', '我司')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '杭州研发中心')
    await userEvent.type(within(dialog).getByLabelText('职场地址'), '西湖区文三路 1 号')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({
      name: '杭州研发中心', district_code: '330100', address: '西湖区文三路 1 号',
    })))
  })

  it('creates an ISV workplace', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create').mockResolvedValue(ok(annex))
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    await pick(dialog, '所属公司', '我司')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '客户现场')
    await pick(dialog, '职场类型', 'ISV')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ name: '客户现场', type: 'isv' })))
  })

  it('creates an on-site workplace under a client, with no company', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create').mockResolvedValue(ok(site))
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '杭州 Didi 驻场')
    await pick(dialog, '职场类型', '驻场')
    // an on-site workplace belongs to a client, so the company field gives way to the client one
    expect(within(dialog).queryByRole('combobox', { name: /所属公司/ })).not.toBeInTheDocument()
    await pick(dialog, '所属客户', '滴滴')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ name: '杭州 Didi 驻场', type: 'onsite', client_id: 7 })))
    expect(create.mock.calls[0][0]).toMatchObject({ company_id: undefined })
  })

  it('asks for the client instead of the company when the type is 驻场', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create')
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '驻场点')
    await pick(dialog, '职场类型', '驻场')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请选择所属客户')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('asks for the company and the name before anything is sent', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create')
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请选择所属公司')).toBeInTheDocument()
    await pick(dialog, '所属公司', '我司')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请填写职场名称')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('edits a workplace, moving it to another company when HR does', async () => {
    show()
    const update = vi.spyOn(workplaceApi, 'update').mockResolvedValue(ok(hq))
    const row = await rowOf('上海总部')
    await userEvent.click(within(row).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('combobox', { name: /所属公司/ }).closest('.ant-select')).toHaveTextContent('我司')
    expect(within(dialog).getByLabelText(/职场名称/)).toHaveValue('上海总部')
    expect(within(dialog).getByRole('combobox', { name: /职场类型/ }).closest('.ant-select')).toHaveTextContent('我司')
    // the city the workplace already has is read back into the picker
    expect(cityBox(cityOf(dialog, '城市'))).toHaveTextContent('上海')
    await pick(dialog, '所属公司', '子公司')
    await userEvent.clear(within(dialog).getByLabelText('职场地址'))
    await userEvent.click(within(dialog).getByRole('switch', { name: '启用' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(10, {
      company_id: 2, client_id: undefined, name: '上海总部', type: 'own', district_code: '310000', address: '', offer_salary_structure: '', offer_social_insurance_note: '', is_active: false,
    }))
  })

  it('reads the city back on an edit, moves it to another province, and an edit always says what the city is now', async () => {
    show()
    const update = vi.spyOn(workplaceApi, 'update').mockResolvedValue(ok(hq))
    await userEvent.click(within(await rowOf('上海总部')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    await pickCity(cityOf(dialog, '城市'), '浙江', '杭州')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(10, expect.objectContaining({ district_code: '330100' })))

    // taken away again, the edit asks for it to be cleared with an empty code
    await userEvent.click(within(await rowOf('上海总部')).getByRole('button', { name: '编辑' }))
    const second = await screen.findByRole('dialog')
    clearCity(cityOf(second, '城市'))
    await waitFor(() => expect(cityBox(cityOf(second, '城市'))).not.toHaveTextContent('上海'))
    await userEvent.click(within(second).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenLastCalledWith(10, expect.objectContaining({ district_code: '' })))
  })

  it('starts a new workplace with no city, and a create that picked none sends none', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create').mockResolvedValue(ok(annex))
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    expect(cityBox(cityOf(dialog, '城市'))).toHaveTextContent('选择或输入城市')
    await pick(dialog, '所属公司', '我司')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '新点')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0][0]).not.toHaveProperty('district_code')
  })

  it('shows the client when editing an on-site workplace', async () => {
    show([site])
    const update = vi.spyOn(workplaceApi, 'update').mockResolvedValue(ok(site))
    await userEvent.click(within(await rowOf('杭州驻场')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('combobox', { name: /所属客户/ }).closest('.ant-select')).toHaveTextContent('滴滴')
    await pick(dialog, '所属客户', '蚂蚁')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(12, expect.objectContaining({ client_id: 8, company_id: undefined })))
  })

  it('edits the type of an ISV workplace to 我司', async () => {
    show()
    const update = vi.spyOn(workplaceApi, 'update').mockResolvedValue(ok(annex))
    const row = await rowOf('杭州办公室')
    await userEvent.click(within(row).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('combobox', { name: /职场类型/ }).closest('.ant-select')).toHaveTextContent('ISV')
    await pick(dialog, '职场类型', '我司')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(11, expect.objectContaining({ type: 'own' })))
  })

  it('says so when the name is already taken (409)', async () => {
    show([])
    vi.spyOn(workplaceApi, 'create').mockImplementation(() => httpError(409))
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    await pick(dialog, '所属公司', '我司')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '上海总部')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('已有同名职场')).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('deletes after a confirmation that names the workplace and gives the deactivate advice', async () => {
    show()
    const del = vi.spyOn(workplaceApi, 'delete').mockResolvedValue(ok(null))
    const row = await rowOf('杭州办公室')
    await userEvent.click(within(row).getByRole('button', { name: '删除' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/确定删除职场“杭州办公室”吗？/)).toBeInTheDocument()
    expect(within(dialog).getByText(/请改为停用/)).toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(del).toHaveBeenCalledWith(11))
  })

  it('explains that a workplace still in use cannot be deleted (409)', async () => {
    show()
    vi.spyOn(workplaceApi, 'delete').mockImplementation(() => httpError(409))
    const row = await rowOf('上海总部')
    await userEvent.click(within(row).getByRole('button', { name: '删除' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
    expect(await screen.findByText('仍有员工在使用这个职场，不能删除，请改为停用')).toBeInTheDocument()
    expect(screen.queryByText('server words')).not.toBeInTheDocument()
  })

  it('shows no add, edit or delete without config:edit', async () => {
    useAuthStore.setState({ permissions: ['employee:view'], user: null })
    show()
    const row = await rowOf('上海总部')
    expect(within(row).queryByRole('button', { name: '编辑' })).not.toBeInTheDocument()
    expect(within(row).queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '新建职场' })).not.toBeInTheDocument()
  })

  it('shows the empty state', async () => {
    show([])
    expect(await screen.findByText('暂无职场')).toBeInTheDocument()
  })
  it('keeps the offer defaults of a workplace: shown when editing, changed and sent with the rest', async () => {
    show([{ ...hq, offer_salary_structure: '基本工资60%+绩效40%', offer_social_insurance_note: '入职当月缴纳' }])
    const update = vi.spyOn(workplaceApi, 'update').mockResolvedValue(ok(hq))
    await userEvent.click(within(await rowOf('上海总部')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('Offer 默认值')).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Offer 默认薪资结构')).toHaveValue('基本工资60%+绩效40%')
    expect(within(dialog).getByLabelText('Offer 默认社保公积金说明')).toHaveValue('入职当月缴纳')
    await userEvent.clear(within(dialog).getByLabelText('Offer 默认薪资结构'))
    await userEvent.type(within(dialog).getByLabelText('Offer 默认薪资结构'), ' 固定工资 ')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(10, expect.objectContaining({
      offer_salary_structure: '固定工资', offer_social_insurance_note: '入职当月缴纳',
    })))
  })

  it('starts a new workplace with empty offer defaults', async () => {
    show([])
    const create = vi.spyOn(workplaceApi, 'create').mockResolvedValue(ok(annex))
    await userEvent.click(await screen.findByRole('button', { name: '新建职场' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByLabelText('Offer 默认薪资结构')).toHaveValue('')
    await pick(dialog, '所属公司', '我司')
    await userEvent.type(within(dialog).getByLabelText(/职场名称/), '新点')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ offer_salary_structure: '', offer_social_insurance_note: '' })))
  })
})

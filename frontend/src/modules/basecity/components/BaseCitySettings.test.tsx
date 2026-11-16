import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { districtApi, type District } from '@/modules/district/api'
import { baseCityApi, type BaseCity } from '../api'
import { BaseCitySettings } from './BaseCitySettings'

const city = (id: number, name: string, extra: Partial<BaseCity> = {}) =>
  ({ id, district_code: `3301${String(id).padStart(2, '0')}`, name, sort_order: id * 10, is_active: true, employee_count: 0, ...extra }) as BaseCity
const cities = [city(1, '北京', { employee_count: 4 }), city(2, '上海'), city(3, '深圳', { is_active: false })]
// a row an older install kept as free text: it points at nothing in the dictionary
const legacy = city(4, '某小城', { district_code: null })

// The 省-市 dictionary as the picker reads it: a province with a city under it, and a municipality, which is a leaf.
const districts: District[] = [
  { code: '310000', name: '上海', level: 1, parent_code: null },
  { code: '330000', name: '浙江', level: 1, parent_code: null },
  { code: '330100', name: '杭州', level: 2, parent_code: '330000' },
]

const ok = <T,>(data: T) => ({ success: true as const, data })
const httpError = (status: number, error: { code?: string; message?: string }) => Promise.reject({ response: { status, data: { error } } })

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

const show = (list: BaseCity[] = cities) => {
  vi.spyOn(baseCityApi, 'list').mockResolvedValue(ok(list))
  vi.spyOn(districtApi, 'list').mockResolvedValue(ok(districts))
  renderWithProviders(<BaseCitySettings />)
}
const rowOf = async (text: string) => (await screen.findByText(text)).closest('tr') as HTMLElement

// The 城市 picker of the dialog (antd Cascader) and the panel it opens (a portal, so it is found on the document).
const cityPicker = (dialog: HTMLElement) => within(dialog).getByRole('combobox', { name: '城市名称' })
const pickCity = async (picker: HTMLElement, ...names: string[]) => {
  if (picker.getAttribute('aria-expanded') !== 'true') await userEvent.click(picker)
  const panel = document.querySelector('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)') as HTMLElement
  for (const name of names) await userEvent.click(await within(panel).findByTitle(name))
}

describe('BaseCitySettings', () => {
  it('lists the cities in order with status and how many employees use each, and says where the cities come from', async () => {
    show()
    const first = await rowOf('北京')
    expect(within(first).getByText('1')).toBeInTheDocument()
    expect(within(first).getByText('启用')).toBeInTheDocument()
    expect(within(first).getByText('4')).toBeInTheDocument()
    expect(within(await rowOf('深圳')).getByText('停用')).toBeInTheDocument()
    await userEvent.hover(screen.getByTestId('info-hint'))
    expect(await screen.findByText(/城市来自城市字典/)).toBeInTheDocument()
  })

  it('moves a city down by sending every id in the new order', async () => {
    show()
    const reorder = vi.spyOn(baseCityApi, 'reorder').mockResolvedValue(ok(cities))
    await userEvent.click(within(await rowOf('北京')).getByRole('button', { name: '下移' }))
    await waitFor(() => expect(reorder).toHaveBeenCalledWith([2, 1, 3]))
  })

  it('moves a city up, and cannot move the first up or the last down', async () => {
    show()
    const reorder = vi.spyOn(baseCityApi, 'reorder').mockResolvedValue(ok(cities))
    const first = await rowOf('北京')
    expect(within(first).getByRole('button', { name: '上移' })).toBeDisabled()
    expect(within(await rowOf('深圳')).getByRole('button', { name: '下移' })).toBeDisabled()
    await userEvent.click(within(await rowOf('深圳')).getByRole('button', { name: '上移' }))
    await waitFor(() => expect(reorder).toHaveBeenCalledWith([1, 3, 2]))
  })

  it('tells the user when the order could not be saved and the answer gives no reason', async () => {
    show()
    vi.spyOn(baseCityApi, 'reorder').mockRejectedValue(new Error('Network Error'))
    await userEvent.click(within(await rowOf('北京')).getByRole('button', { name: '下移' }))
    expect(await screen.findByText('调整顺序失败，请刷新后重试')).toBeInTheDocument()
  })

  it('says the list changed meanwhile when the server refuses the order (BASE_CITY_ORDER_MISMATCH)', async () => {
    show()
    vi.spyOn(baseCityApi, 'reorder').mockRejectedValue({
      response: { status: 400, data: { success: false, error: { code: 'BASE_CITY_ORDER_MISMATCH', message: 'server words' } } },
    })
    await userEvent.click(within(await rowOf('北京')).getByRole('button', { name: '下移' }))
    expect(await screen.findByText('排序列表与当前城市不一致，请刷新后重试')).toBeInTheDocument()
  })

  it('adds a city picked from the dictionary; it starts active and is appended (no sort_order sent)', async () => {
    show()
    const create = vi.spyOn(baseCityApi, 'create').mockResolvedValue(ok(city(9, '杭州')))
    await userEvent.click(await screen.findByRole('button', { name: '添加城市' }))
    const dialog = await screen.findByRole('dialog')
    // the city is a place in the dictionary: there is no box for a name, and none for 其他（手填） either
    expect(within(dialog).queryByLabelText('其他城市')).not.toBeInTheDocument()
    await pickCity(cityPicker(dialog), '浙江', '杭州')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith({ district_code: '330100', is_active: true }))
  })

  it('asks for a city before anything is sent', async () => {
    show()
    const create = vi.spyOn(baseCityApi, 'create')
    await userEvent.click(await screen.findByRole('button', { name: '添加城市' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请选择城市')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('says what the code says when the city is already in the list (BASE_CITY_DISTRICT_TAKEN) and keeps the dialog open', async () => {
    show()
    vi.spyOn(baseCityApi, 'create').mockImplementation(() => httpError(400, { code: 'BASE_CITY_DISTRICT_TAKEN', message: 'server words' }))
    await userEvent.click(await screen.findByRole('button', { name: '添加城市' }))
    const dialog = await screen.findByRole('dialog')
    await pickCity(cityPicker(dialog), '浙江', '杭州')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('这个城市已经在常用列表里')).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('edits a city: the name is the dictionary\'s own and only the switch is sent', async () => {
    show()
    const update = vi.spyOn(baseCityApi, 'update').mockResolvedValue(ok(cities[0]))
    await userEvent.click(within(await rowOf('北京')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    // the name is read, not typed: the dictionary is where a city is renamed
    const name = within(dialog).getByLabelText('城市名称')
    expect(name).toHaveValue('北京')
    expect(name).toBeDisabled()
    expect(within(dialog).queryByText(/改名/)).not.toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('switch', { name: '启用' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, { is_active: false }))
  })

  it('marks a row the dictionary does not hold and offers it nothing but deletion', async () => {
    show([...cities, legacy])
    const row = await rowOf('某小城')
    expect(within(row).getByText('不在字典中')).toBeInTheDocument()
    for (const name of ['编辑', '上移', '下移']) expect(within(row).queryByRole('button', { name })).not.toBeInTheDocument()
    const del = vi.spyOn(baseCityApi, 'delete').mockResolvedValue(ok(null))
    await userEvent.click(within(row).getByRole('button', { name: '删除' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(del).toHaveBeenCalledWith(4))
  })

  it('deletes after a confirmation that says employees are not affected', async () => {
    show()
    const del = vi.spyOn(baseCityApi, 'delete').mockResolvedValue(ok(null))
    await userEvent.click(within(await rowOf('上海')).getByRole('button', { name: '删除' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/确定从清单中删除“上海”吗？已填写该城市的员工不受影响。/)).toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(del).toHaveBeenCalledWith(2))
  })

  it('shows no add, edit, delete or move buttons without config:edit', async () => {
    useAuthStore.setState({ permissions: ['employee:view'], user: null })
    show()
    const row = await rowOf('北京')
    for (const name of ['编辑', '删除', '上移', '下移']) expect(within(row).queryByRole('button', { name })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '添加城市' })).not.toBeInTheDocument()
  })

  it('paginates a long list instead of showing every row', async () => {
    show(Array.from({ length: 120 }, (_, i) => city(i + 1, `城市${i + 1}`)))
    expect(await screen.findByText('共 120 条')).toBeInTheDocument()
    expect(screen.getByText('城市20')).toBeInTheDocument()
    expect(screen.queryByText('城市21')).not.toBeInTheDocument()
  })

  it('shows the empty state', async () => {
    show([])
    expect(await screen.findByText('暂无城市')).toBeInTheDocument()
  })
})

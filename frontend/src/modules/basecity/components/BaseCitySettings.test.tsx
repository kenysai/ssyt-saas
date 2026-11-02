import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { baseCityApi, type BaseCity } from '../api'
import { BaseCitySettings } from './BaseCitySettings'

const city = (id: number, name: string, extra: Partial<BaseCity> = {}) =>
  ({ id, name, sort_order: id * 10, is_active: true, employee_count: 0, ...extra }) as BaseCity
const cities = [city(1, '北京', { employee_count: 4 }), city(2, '上海'), city(3, '深圳', { is_active: false })]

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

const show = (list: BaseCity[] = cities) => {
  vi.spyOn(baseCityApi, 'list').mockResolvedValue(ok(list))
  renderWithProviders(<BaseCitySettings />)
}
const rowOf = async (text: string) => (await screen.findByText(text)).closest('[role="row"]') as HTMLElement

describe('BaseCitySettings', () => {
  it('lists the cities in order with status and how many employees use each, and says the list is not linked to employees', async () => {
    show()
    const first = await rowOf('北京')
    expect(within(first).getByText('1')).toBeInTheDocument()
    expect(within(first).getByText('启用')).toBeInTheDocument()
    expect(within(first).getByText('4')).toBeInTheDocument()
    expect(within(await rowOf('深圳')).getByText('停用')).toBeInTheDocument()
    await userEvent.hover(screen.getByTestId('info-hint'))
    expect(await screen.findByText(/不与这份清单绑定/)).toBeInTheDocument()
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

  it('adds a city with a trimmed name; it starts active and is appended (no sort_order sent)', async () => {
    show()
    const create = vi.spyOn(baseCityApi, 'create').mockResolvedValue(ok(city(9, '成都')))
    await userEvent.click(await screen.findByRole('button', { name: '添加城市' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/城市名称/), '  成都 ')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith({ name: '成都', is_active: true }))
  })

  it('asks for the name before anything is sent', async () => {
    show()
    const create = vi.spyOn(baseCityApi, 'create')
    await userEvent.click(await screen.findByRole('button', { name: '添加城市' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请填写城市名称')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('says so when the city is already in the list (409) and keeps the dialog open', async () => {
    show()
    vi.spyOn(baseCityApi, 'create').mockImplementation(() => httpError(409))
    await userEvent.click(await screen.findByRole('button', { name: '添加城市' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/城市名称/), '北京')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('清单里已有这个城市')).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('edits a city and warns that a rename does not reach the employees; deactivating sends is_active false', async () => {
    show()
    const update = vi.spyOn(baseCityApi, 'update').mockResolvedValue(ok(cities[0]))
    await userEvent.click(within(await rowOf('北京')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/改名不会同步到已填写该城市的员工/)).toBeInTheDocument()
    await userEvent.clear(within(dialog).getByLabelText(/城市名称/))
    await userEvent.type(within(dialog).getByLabelText(/城市名称/), '北京市')
    await userEvent.click(within(dialog).getByRole('switch', { name: '启用' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, { name: '北京市', is_active: false }))
  })

  it('does not show the rename warning when adding', async () => {
    show()
    await userEvent.click(await screen.findByRole('button', { name: '添加城市' }))
    expect(within(await screen.findByRole('dialog')).queryByText(/改名不会同步/)).not.toBeInTheDocument()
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

  it('paginates a long list instead of cutting it off at the grid\'s 100 rows', async () => {
    show(Array.from({ length: 120 }, (_, i) => city(i + 1, `城市${i + 1}`)))
    expect(await screen.findByText(/1–100 of 120/)).toBeInTheDocument()
    expect(screen.getByText('城市100')).toBeInTheDocument()
    expect(screen.queryByText('城市101')).not.toBeInTheDocument()
  })

  it('shows the empty state', async () => {
    show([])
    expect(await screen.findByText('暂无城市')).toBeInTheDocument()
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { settlementApi, type RateCard } from '../api'
import { RateCardSettings } from './RateCardSettings'

const card = (id: number, level: string, rate: number, from: string, extra: Partial<RateCard> = {}) =>
  ({ id, base_level: level, monthly_rate: rate, valid_from: from, created_by: 'u-fin', created_by_name: '财务小张', created_at: '2026-08-02T09:30:00Z', ...extra }) as RateCard

// what the API answers: level ascending, the newest date of each level first
const cards = [
  card(3, 'mid', 35000, '2026-07-01'),
  card(1, 'mid', 30000, '2026-01-01'),
  card(2, 'junior', 20000, '2026-01-01'),
]

const ok = <T,>(data: T) => ({ success: true as const, data })
const httpError = (status: number, message: string) => Promise.reject({ response: { status, data: { error: { message } } } })

// jsdom has no layout; give the grid a size so it renders its rows.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1200)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1200)
  useAuthStore.setState({ permissions: ['settlement:manage'], user: null })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = (list: RateCard[] = cards) => {
  vi.spyOn(settlementApi, 'listRates').mockResolvedValue(ok(list))
  renderWithProviders(<RateCardSettings />)
}
const rowOf = async (text: string) => (await screen.findByText(text)).closest('tr') as HTMLElement

describe('RateCardSettings', () => {
  it('shows every price with its date and who entered it, and marks the one each level uses now', async () => {
    show()
    const current = await rowOf('35,000')
    expect(within(current).getByText('2026-07-01')).toBeInTheDocument()
    expect(within(current).getByText('财务小张')).toBeInTheDocument()
    // only the newest row of a level is the price in effect
    expect(within(current).getByText('当前')).toBeInTheDocument()
    expect(within(await rowOf('30,000')).queryByText('当前')).not.toBeInTheDocument()
    // each level has its own current price
    expect(within(await rowOf('20,000')).getByText('当前')).toBeInTheDocument()
  })

  it('says the table is empty until finance enters the first price', async () => {
    show([])
    expect(await screen.findByText(/还没有单价/)).toBeInTheDocument()
  })

  it('adds a price with the level, the amount and the date it starts on', async () => {
    show()
    const create = vi.spyOn(settlementApi, 'createRate').mockResolvedValue(ok(card(4, 'senior', 40000, '2026-08-01')))

    await userEvent.click(await screen.findByRole('button', { name: /新增单价/ }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByLabelText('职级'))
    // the items that take the click are the visible ones; the role="option" nodes are a hidden copy for screen readers
    await userEvent.click(await screen.findByText('高级', { selector: '.ant-select-item-option-content' }))
    await userEvent.type(within(dialog).getByLabelText(/单价/), '40000')
    const date = within(dialog).getByLabelText(/生效日期/) as HTMLInputElement
    await userEvent.clear(date)
    await userEvent.type(date, '2026-08-01')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))

    await waitFor(() => expect(create).toHaveBeenCalledWith({ base_level: 'senior', monthly_rate: 40000, valid_from: '2026-08-01' }))
  })

  it('refuses an amount that is not positive before calling the API', async () => {
    show()
    const create = vi.spyOn(settlementApi, 'createRate')
    await userEvent.click(await screen.findByRole('button', { name: /新增单价/ }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请填写大于 0 的单价')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('refuses a price that does not say which day it starts on', async () => {
    show()
    const create = vi.spyOn(settlementApi, 'createRate')
    await userEvent.click(await screen.findByRole('button', { name: /新增单价/ }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/单价/), '36000')
    await userEvent.clear(within(dialog).getByLabelText(/生效日期/))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请选择生效日期')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  // The API refuses a price that would start in the past; its message says which date to use, so it is shown as is.
  it('shows why a backdated price was refused', async () => {
    show()
    vi.spyOn(settlementApi, 'createRate').mockImplementation(() => httpError(409, '只能追加比 2026-07-01 更晚生效的单价'))

    await userEvent.click(await screen.findByRole('button', { name: /新增单价/ }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/单价/), '36000')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))

    expect(await screen.findByText('只能追加比 2026-07-01 更晚生效的单价')).toBeInTheDocument()
  })

  it('lets a reader without settlement:manage see the prices but not add one', async () => {
    useAuthStore.setState({ permissions: ['settlement:view'], user: null })
    show()
    expect(await screen.findByText('35,000')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /新增单价/ })).not.toBeInTheDocument()
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitReportApi } from '../api'
import { apiError, monthly, ok, signal, type Spy } from '../testData'
import { monthOf, todayBeijing } from '../utils'
import { MonthlyTab } from './MonthlyTab'

let spy: Spy
let history: Spy
beforeEach(() => {
  spy = vi.spyOn(recruitReportApi, 'monthly').mockResolvedValue(ok(monthly()))
  history = vi.spyOn(recruitReportApi, 'insightHistory').mockResolvedValue(ok({ period: 'monthly', start: '2026-06-01', end: '2026-06-30', items: [] }))
})
afterEach(() => vi.restoreAllMocks())

describe('MonthlyTab', () => {
  it('asks for this month in Beijing and shows the resumes that came in, the people who started, and how many of the resumes went to the pool', async () => {
    renderWithProviders(<MonthlyTab />)
    const card = await screen.findByTestId('kpi-month-new')
    expect(spy).toHaveBeenCalledWith(monthOf(todayBeijing()), false)
    expect(within(card).getByText('80')).toBeInTheDocument()
    expect(within(card).getByText('其中入储备库 10')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-month-onboarded')).getByText('9')).toBeInTheDocument()
  })

  it('words the salary and experience buckets from their codes', async () => {
    renderWithProviders(<MonthlyTab />)
    const salary = await screen.findByTestId('salary-distribution')
    expect(within(salary).getByText('<15K')).toBeInTheDocument()
    expect(within(salary).getByText('15-25K')).toBeInTheDocument()
    expect(within(salary).getByText('≥35K')).toBeInTheDocument()
    const exp = screen.getByTestId('experience-distribution')
    expect(within(exp).getByText('8 年+')).toBeInTheDocument()
  })

  it('shows the hiring cycle of each job with its project team, and the project teams', async () => {
    renderWithProviders(<MonthlyTab />)
    const cycle = await screen.findByTestId('cycle-by-job')
    expect(within(cycle).getByText('Java 工程师（蚂蚁组）')).toBeInTheDocument()
    expect(within(cycle).getByText('21.5 天')).toBeInTheDocument()
    expect(screen.getByTestId('team-performance')).toBeInTheDocument()
  })

  it('asks for the month chosen, and for this month again with the button', async () => {
    renderWithProviders(<MonthlyTab />)
    await screen.findByTestId('kpi-month-new')
    await userEvent.click(screen.getByRole('combobox', { name: '月' }))
    await userEvent.click(await screen.findByText('2 月', { selector: '.ant-select-item-option-content' }))
    await waitFor(() => expect(spy.mock.lastCall?.[0]).toMatch(/^\d{4}-02$/))
    await userEvent.click(screen.getByRole('button', { name: '本月' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(monthOf(todayBeijing()), false))
  })

  it('offers the insight for the whole month: its first day to its last', async () => {
    renderWithProviders(<MonthlyTab />)
    await screen.findByTestId('kpi-month-new')
    await userEvent.click(screen.getByRole('combobox', { name: '月' }))
    await userEvent.click(await screen.findByText('2 月', { selector: '.ant-select-item-option-content' }))
    const year = +monthOf(todayBeijing()).slice(0, 4)
    const last = new Date(Date.UTC(year, 2, 0)).getUTCDate() // days of February
    await waitFor(() => expect(history).toHaveBeenLastCalledWith({ period: 'monthly', start: `${year}-02-01`, end: `${year}-02-${last}`, lang: 'zh' }))
  })

  it('shows the signals of the month, in words', async () => {
    spy.mockResolvedValue(ok(monthly({ signals: [signal('INTAKE_DROP', 5, 18, 0, 0)] })))
    renderWithProviders(<MonthlyTab />)
    expect(await screen.findByText(/简历入库量明显偏少：本期 5 份/)).toBeInTheDocument()
  })

  it('says the load failed, with a retry', async () => {
    spy.mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR'))
    renderWithProviders(<MonthlyTab />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByTestId('kpi-month-new')).toBeInTheDocument()
  })

  it('exports the month shown', async () => {
    const exp = vi.spyOn(recruitReportApi, 'export').mockResolvedValue(new Blob(['x']))
    Object.assign(window.URL, { createObjectURL: vi.fn(() => 'blob:x'), revokeObjectURL: vi.fn() })
    renderWithProviders(<MonthlyTab />)
    await screen.findByTestId('kpi-month-new')
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    await waitFor(() => expect(exp).toHaveBeenCalledWith('monthly', 'xlsx', { month: monthOf(todayBeijing()) }))
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitReportApi } from '../api'
import { apiError, ok, signal, weekly, type Spy } from '../testData'
import { mondayOf, todayBeijing } from '../utils'
import { WeeklyTab } from './WeeklyTab'

let spy: Spy
let history: Spy
beforeEach(() => {
  spy = vi.spyOn(recruitReportApi, 'weekly').mockResolvedValue(ok(weekly()))
  history = vi.spyOn(recruitReportApi, 'insightHistory').mockResolvedValue(ok({ period: 'weekly', start: '2026-06-01', end: '2026-06-07', items: [] }))
})
afterEach(() => vi.restoreAllMocks())

describe('WeeklyTab', () => {
  it('asks for the week of today, by its Monday, and shows the week, the resumes, the pool share and the interviews by round', async () => {
    renderWithProviders(<WeeklyTab />)
    expect(await screen.findByText('2026-06-01 → 2026-06-07')).toBeInTheDocument()
    expect(spy).toHaveBeenCalledWith(mondayOf(todayBeijing()), false)
    expect(screen.getByText('30 份')).toBeInTheDocument()
    expect(screen.getByText(/其中入储备库/)).toBeInTheDocument()
    expect(screen.getByText(/第 1 轮/).parentElement).toHaveTextContent('9')
  })

  it('takes any day of a week to be that week: a Wednesday asks for the Monday before it', async () => {
    renderWithProviders(<WeeklyTab />)
    await screen.findByText('2026-06-01 → 2026-06-07')
    fireEvent.change(screen.getByLabelText('周（取该周一）'), { target: { value: '2026-06-10' } }) // a Wednesday
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith('2026-06-08', false))
    fireEvent.change(screen.getByLabelText('周（取该周一）'), { target: { value: '2026-06-14' } }) // a Sunday: still that week
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith('2026-06-08', false))
  })

  it('goes back to this week with the button', async () => {
    renderWithProviders(<WeeklyTab />)
    await screen.findByText('2026-06-01 → 2026-06-07')
    fireEvent.change(screen.getByLabelText('周（取该周一）'), { target: { value: '2026-01-07' } })
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith('2026-01-05', false))
    await userEvent.click(screen.getByRole('button', { name: '本周' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(mondayOf(todayBeijing()), false))
  })

  it('shows the funnel of the week, the seven days, the teams and the signals in words', async () => {
    renderWithProviders(<WeeklyTab />)
    expect(await screen.findByText('本周招聘漏斗')).toBeInTheDocument()
    expect(screen.getByTestId('trend-bars')).toBeInTheDocument()
    expect(screen.getByTestId('team-performance')).toBeInTheDocument()
    expect(within(screen.getByTestId('signal-list')).getByText(/面试通过率明显偏低：本期 55.0%/)).toBeInTheDocument()
  })

  it('says nothing unusual was found when there are no signals', async () => {
    spy.mockResolvedValue(ok(weekly({ signals: [] })))
    renderWithProviders(<WeeklyTab />)
    expect(await screen.findByText(/本期没有需要特别留意的异常信号/)).toBeInTheDocument()
  })

  it('opens the list behind a funnel figure with the dates of the week the server named', async () => {
    const onOpenFunnel = vi.fn()
    renderWithProviders(<WeeklyTab onOpenFunnel={onOpenFunnel} />)
    await userEvent.click(await screen.findByRole('button', { name: '✓ 6 人走到这一步' }))
    expect(onOpenFunnel).toHaveBeenCalledWith('offer', false, { date_from: '2026-06-01', date_to: '2026-06-07' })
  })

  it('carries the AI insight banner for the Monday-to-Sunday of the week picked', async () => {
    renderWithProviders(<WeeklyTab />)
    fireEvent.change(screen.getByLabelText('周（取该周一）'), { target: { value: '2026-06-10' } })
    await waitFor(() => expect(history).toHaveBeenLastCalledWith({ period: 'weekly', start: '2026-06-08', end: '2026-06-14', lang: 'zh' }))
    expect(screen.getByTestId('insight-banner')).toBeInTheDocument()
  })

  it('says the load failed, with a retry, and keeps the insight banner', async () => {
    spy.mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR'))
    renderWithProviders(<WeeklyTab />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    expect(screen.getByTestId('insight-banner')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('本周招聘漏斗')).toBeInTheDocument()
  })

  it('exports the Monday of the week shown', async () => {
    const exp = vi.spyOn(recruitReportApi, 'export').mockResolvedValue(new Blob(['x']))
    Object.assign(window.URL, { createObjectURL: vi.fn(() => 'blob:x'), revokeObjectURL: vi.fn() })
    spy.mockResolvedValue(ok(weekly({ signals: [signal('NO_SHOW_HIGH', 15, 3)] })))
    renderWithProviders(<WeeklyTab />)
    await screen.findByText('本周招聘漏斗')
    fireEvent.change(screen.getByLabelText('周（取该周一）'), { target: { value: '2026-06-10' } })
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    await waitFor(() => expect(exp).toHaveBeenCalledWith('weekly', 'xlsx', { week_start: '2026-06-08' }))
  })
})

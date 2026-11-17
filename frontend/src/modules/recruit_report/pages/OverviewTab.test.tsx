import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitReportApi } from '../api'
import { apiError, funnelOf, ok, overview, type Spy } from '../testData'
import { OverviewTab } from './OverviewTab'

let spy: Spy
beforeEach(() => { spy = vi.spyOn(recruitReportApi, 'overview').mockResolvedValue(ok(overview())) })
afterEach(() => vi.restoreAllMocks())

describe('OverviewTab', () => {
  it('shows the seven figures as the server counted them', async () => {
    renderWithProviders(<OverviewTab />)
    const figure = async (id: string, label: string, value: string) => {
      const card = await screen.findByTestId(id)
      expect(within(card).getByText(label)).toBeInTheDocument()
      expect(within(card).getByText(value)).toBeInTheDocument()
    }
    await figure('kpi-open-jobs', '在招职位', '4')
    await figure('kpi-recent-resumes', '近 30 天简历', '18')
    await figure('kpi-pending-slots', '待面试场次', '5')
    await figure('kpi-interviewing', '面试中候选人', '7')
    await figure('kpi-onboarded', '累计入职', '12')
    await figure('kpi-offers-awaiting', '待答复的 Offer', '3')
    await figure('kpi-onboarding', '待入职', '3')
    // the note itself is the link into the page that holds those people: no separate "查看" beside it
    expect(screen.getByRole('link', { name: '已逾期 1 · 7 天内 2 · 日期待确认 0' })).toHaveAttribute('href', '/hr/onboarding')
  })

  it('puts the four steps of the pipeline on the first line and the three outcomes on the second, in one grid', async () => {
    renderWithProviders(<OverviewTab />)
    const grid = await screen.findByTestId('kpi-grid')
    const cards = Array.from(grid.children).map((c) => c.getAttribute('data-testid'))
    expect(cards).toEqual([
      'kpi-open-jobs',
      'kpi-recent-resumes',
      'kpi-pending-slots',
      'kpi-interviewing',
      'kpi-onboarded',
      'kpi-offers-awaiting',
      'kpi-onboarding',
    ])
  })

  it('shows the funnel with the loss of each level, the status of the candidates, and the project teams ranked', async () => {
    renderWithProviders(<OverviewTab />)
    expect(await screen.findByText('✗ 50 人未进入面试（41.7%）')).toBeInTheDocument()
    expect(screen.getByText('✗ 45 人面试后未到录用（64.3%）')).toBeInTheDocument()
    const status = screen.getByTestId('status-distribution')
    expect(within(status).getByText('待审')).toBeInTheDocument()
    expect(within(status).getByText('10')).toBeInTheDocument()
    const teams = screen.getByTestId('team-performance')
    expect(within(teams).getByText('蚂蚁组')).toBeInTheDocument()
    expect(within(teams).getByText('15.0%')).toBeInTheDocument()
  })

  it('says there is nothing to show in the funnel when nobody entered', async () => {
    spy.mockResolvedValue(ok(overview({ funnel: funnelOf([0, 0, 0, 0]), team_performance: [] })))
    renderWithProviders(<OverviewTab />)
    expect(await screen.findByText('暂无数据', { selector: 'p' })).toBeInTheDocument()
    expect(screen.queryByTestId('funnel-bars')).not.toBeInTheDocument()
  })

  it('asks for the whole time by default, and for the dates once they are chosen, saying they limit only the funnel and the teams', async () => {
    renderWithProviders(<OverviewTab />)
    await screen.findByTestId('kpi-open-jobs')
    expect(spy).toHaveBeenLastCalledWith({ date_from: '', date_to: '' }, false)
    fireEvent.change(screen.getByLabelText('开始日期'), { target: { value: '2026-06-01' } })
    fireEvent.change(screen.getByLabelText('结束日期'), { target: { value: '2026-06-30' } })
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ date_from: '2026-06-01', date_to: '2026-06-30' }, false))
    expect(await screen.findByText(/日期范围只限定漏斗和项目组效能/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清除日期' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ date_from: '', date_to: '' }, false))
  })

  it('does not ask the server for a range that ends before it starts, and says why', async () => {
    renderWithProviders(<OverviewTab />)
    await screen.findByTestId('kpi-open-jobs')
    fireEvent.change(screen.getByLabelText('开始日期'), { target: { value: '2026-06-30' } })
    fireEvent.change(screen.getByLabelText('结束日期'), { target: { value: '2026-06-01' } })
    expect(await screen.findByText('开始日期不能晚于结束日期')).toBeInTheDocument()
    expect(spy.mock.calls.some(([r]) => (r as { date_to: string }).date_to === '2026-06-01')).toBe(false)
  })

  it('does not ask for a range of more than 366 days', async () => {
    renderWithProviders(<OverviewTab />)
    await screen.findByTestId('kpi-open-jobs')
    fireEvent.change(screen.getByLabelText('开始日期'), { target: { value: '2025-01-01' } })
    fireEvent.change(screen.getByLabelText('结束日期'), { target: { value: '2026-06-30' } })
    expect(await screen.findByText('日期范围不能超过 366 天')).toBeInTheDocument()
    expect(spy.mock.calls.some(([r]) => (r as { date_to: string }).date_to === '2026-06-30')).toBe(false)
  })

  it('asks the server to compute again, not to read its cache, when it is refreshed', async () => {
    renderWithProviders(<OverviewTab />)
    await screen.findByTestId('kpi-open-jobs')
    expect(spy.mock.calls.every((c) => c[1] === false)).toBe(true)
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ date_from: '', date_to: '' }, true))
  })

  it('says the load failed, with a retry, when the call fails or the answer is not what was promised', async () => {
    spy.mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR'))
    renderWithProviders(<OverviewTab />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    expect(screen.queryByTestId('kpi-open-jobs')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByTestId('kpi-open-jobs')).toBeInTheDocument()
  })

  it('says the load failed for an envelope that says it failed', async () => {
    spy.mockResolvedValue({ success: false, error: { code: 'X' } } as never)
    renderWithProviders(<OverviewTab />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
  })

  it('opens the list behind a funnel figure with the dates of the window', async () => {
    const onOpenFunnel = vi.fn()
    renderWithProviders(<OverviewTab onOpenFunnel={onOpenFunnel} />)
    fireEvent.change(await screen.findByLabelText('开始日期'), { target: { value: '2026-06-01' } })
    fireEvent.change(screen.getByLabelText('结束日期'), { target: { value: '2026-06-30' } })
    await userEvent.click(await screen.findByRole('button', { name: '✗ 50 人未进入面试（41.7%）' }))
    expect(onOpenFunnel).toHaveBeenCalledWith('interview', true, { date_from: '2026-06-01', date_to: '2026-06-30' })
  })

  it('downloads the figures in the format chosen', async () => {
    const exp = vi.spyOn(recruitReportApi, 'export').mockResolvedValue(new Blob(['x']))
    const url = vi.fn(() => 'blob:x')
    Object.assign(window.URL, { createObjectURL: url, revokeObjectURL: vi.fn() })
    renderWithProviders(<OverviewTab />)
    await screen.findByTestId('kpi-open-jobs')
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    await waitFor(() => expect(exp).toHaveBeenCalledWith('overview', 'xlsx', { date_from: '', date_to: '' }))
    expect(await screen.findByText('已导出')).toBeInTheDocument()
  })
})

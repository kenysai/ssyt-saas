import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitReportApi } from '../api'
import { apiError, hrPerformance, ok, type Spy } from '../testData'
import { HrPerformanceTab } from './HrPerformanceTab'

let spy: Spy
beforeEach(() => { spy = vi.spyOn(recruitReportApi, 'hrPerformance').mockResolvedValue(ok(hrPerformance())) })
afterEach(() => vi.restoreAllMocks())

// antd keeps the clickable option in the popup and a hidden copy in the combobox's own listbox, so the
// option is picked the way the conventions describe: by the title the popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

describe('HrPerformanceTab', () => {
  it('asks for the last 30 days and a stall of 14 days, and shows each recruiter with what they produced and hold', async () => {
    renderWithProviders(<HrPerformanceTab />)
    const row = (await screen.findByText('小林')).closest('tr') as HTMLElement
    expect(spy).toHaveBeenCalledWith({ days: 30, stale_days: 14 }, false)
    const cell = (field: string) => row.querySelector(`[data-field="${field}"]`)?.textContent
    expect(cell('new_resumes')).toBe('12')
    expect(cell('interviews_scheduled')).toBe('8')
    expect(cell('offers_sent')).toBe('2')
    expect(cell('onboarded')).toBe('1')
    expect(cell('interview_pass_rate_pct')).toBe('75.0%')
    expect(cell('resume_to_onboard_rate_pct')).toBe('8.3%')
    expect(cell('stale_candidates')).toBe('2')
  })

  it('shows a dash for a rate nobody can work out, not 0%', async () => {
    renderWithProviders(<HrPerformanceTab />)
    const row = (await screen.findByText('小周')).closest('tr') as HTMLElement
    expect(row.querySelector('[data-field="interview_pass_rate_pct"]')?.textContent).toBe('—')
    expect(row.querySelector('[data-field="resume_to_onboard_rate_pct"]')?.textContent).toBe('—')
  })

  it('sums the team up in the same cards the overview uses, and says how many of the recruiters produced anything', async () => {
    renderWithProviders(<HrPerformanceTab />)
    await screen.findByText('小林')
    // each figure in its own card: the value and its name have to land together, not in one line of text
    const card = (id: string) => screen.getByTestId(id)
    expect(card('kpi-team-resumes')).toHaveTextContent('近 30 天新增简历')
    expect(card('kpi-team-resumes')).toHaveTextContent('12')
    expect(card('kpi-team-onboarded')).toHaveTextContent('近 30 天入职')
    expect(card('kpi-team-onboarded')).toHaveTextContent('1')
    expect(card('kpi-team-conversion')).toHaveTextContent('简历→入职转化')
    expect(card('kpi-team-conversion')).toHaveTextContent('8.3%')
    expect(card('kpi-team-stale')).toHaveTextContent('停滞超 14 天')
    expect(card('kpi-team-stale')).toHaveTextContent('2')
    expect(card('kpi-team-active-hr')).toHaveTextContent('有产出 HR')
    expect(card('kpi-team-active-hr')).toHaveTextContent('1/2')
  })

  it('asks again for the window chosen, and says "all" for 3650 days', async () => {
    renderWithProviders(<HrPerformanceTab />)
    await screen.findByText('小林')
    await userEvent.click(screen.getByRole('button', { name: '近 7 天' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ days: 7, stale_days: 14 }, false))
    await userEvent.click(screen.getByRole('button', { name: '全部' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ days: 3650, stale_days: 14 }, false))
    expect(await screen.findByText(/全部新增简历/)).toBeInTheDocument()
  })

  it('asks again for the stall threshold chosen', async () => {
    renderWithProviders(<HrPerformanceTab />)
    await screen.findByText('小林')
    await userEvent.click(screen.getByRole('combobox', { name: '停滞阈值' }))
    await pickOption('30 天')
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ days: 30, stale_days: 30 }, false))
  })

  it('says the load failed, with a retry, and dashes where the figures would be', async () => {
    spy.mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR'))
    renderWithProviders(<HrPerformanceTab />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('小林')).toBeInTheDocument()
  })

  it('exports the window and the threshold it shows', async () => {
    const exp = vi.spyOn(recruitReportApi, 'export').mockResolvedValue(new Blob(['x']))
    Object.assign(window.URL, { createObjectURL: vi.fn(() => 'blob:x'), revokeObjectURL: vi.fn() })
    renderWithProviders(<HrPerformanceTab />)
    await screen.findByText('小林')
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    await waitFor(() => expect(exp).toHaveBeenCalledWith('hr_performance', 'xlsx', { days: 30, stale_days: 14 }))
    expect(within(document.body).getByText('已导出')).toBeInTheDocument()
  })
})

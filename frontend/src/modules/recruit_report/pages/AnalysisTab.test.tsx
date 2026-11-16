import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { teamApi } from '@/modules/recruit/api'
import { recruitReportApi, type InterviewAnalysis, type JobAnalysis, type OfferAnalysis, type SourceAnalysis, type TimeToHire } from '../api'
import { apiError, funnelOf, ok, type Spy } from '../testData'
import { addDays, monthStart, presetRange, todayBeijing } from '../utils'
import { AnalysisTab } from './AnalysisTab'

const stats = (n: number, avg: number) => ({ n, avg_days: avg, median_days: avg - 1, p90_days: avg + 5 })
const timeToHire: TimeToHire = {
  group_by: 'none', total: stats(6, 20),
  segments: [
    { key: 'intake_to_interview', ...stats(6, 3) }, { key: 'interview_to_offer', ...stats(5, 9) },
    { key: 'offer_to_accept', ...stats(5, 2) }, { key: 'accept_to_onboard', ...stats(0, 0) },
  ],
  groups: [{ key: '5', label: 'Java 工程师', total: stats(4, 18), segments: [] }],
}
const interviewCounts = { pass: 6, fail: 2, no_show: 1, hold: 1, pending: 3, pass_rate_pct: 75, no_show_rate_pct: 11.1 }
const interviews: InterviewAnalysis = {
  group_by: 'round', totals: interviewCounts,
  groups: [{ key: '1', label: '1', ...interviewCounts }, { key: '4', label: '4', ...interviewCounts, pass_rate_pct: null }],
}
const offers: OfferAnalysis = {
  group_by: 'none', totals: { sent: 9, accepted: 5, declined: 2, withdrawn: 1, awaiting: 1, acceptance_rate_pct: 71.4 },
  decision_days: { n: 7, median: 2.5 },
  decline_reasons: [{ reason: '薪资差距', count: 2 }, { reason: '', count: 1 }],
  reject_reasons: [{ reason: '技能不匹配', count: 4 }], groups: [],
}
const sources: SourceAnalysis = {
  pool_intake: 4,
  rows: [
    { source: 'Boss', kind: 'named', intake: 10, interview: 6, offer: 2, onboarded: 1, rate_pct: 10 },
    { source: '', kind: 'unfilled', intake: 3, interview: 0, offer: 0, onboarded: 0, rate_pct: 0 },
    { source: '', kind: 'other', intake: 2, interview: 1, offer: 0, onboarded: 0, rate_pct: null },
  ],
}
const jobs: JobAnalysis = {
  stale_days: 14,
  rows: [{
    job_id: 5, title: 'Java 工程师', project_team_id: 1, project_team: '蚂蚁组', status: '招聘中', headcount: 2, onboarded: 1, fill_pct: 50, open_days: 30,
    last_activity_at: '2026-06-01T08:00:00Z', status_counts: [{ status: '待审', count: 3 }, { status: '面试中', count: 1 }], funnel: funnelOf([4, 2, 1, 1]), stale_count: 2,
    flags: ['STALLED', 'REVIEW_BACKLOG'], attention_score: 3,
  }],
}

let spies: Record<string, Spy>
beforeEach(() => {
  spies = {
    timeToHire: vi.spyOn(recruitReportApi, 'timeToHire').mockResolvedValue(ok(timeToHire)),
    interviews: vi.spyOn(recruitReportApi, 'interviews').mockResolvedValue(ok(interviews)),
    offers: vi.spyOn(recruitReportApi, 'offers').mockResolvedValue(ok(offers)),
    sources: vi.spyOn(recruitReportApi, 'sources').mockResolvedValue(ok(sources)),
    jobs: vi.spyOn(recruitReportApi, 'jobs').mockResolvedValue(ok(jobs)),
  }
  vi.spyOn(teamApi, 'list').mockResolvedValue(ok([{ id: 1, name: '蚂蚁组' }]))
})
afterEach(() => vi.restoreAllMocks())

const last30 = () => ({ date_from: presetRange('last30', todayBeijing()).from, date_to: todayBeijing() })

describe('AnalysisTab', () => {
  it('asks all five blocks for the last 30 days, each on its own', async () => {
    renderWithProviders(<AnalysisTab />)
    await screen.findByTestId('segments-table')
    await screen.findByTestId('job-rows')
    expect(spies.timeToHire).toHaveBeenCalledWith({ ...last30(), group_by: 'none' }, false)
    expect(spies.interviews).toHaveBeenCalledWith({ ...last30(), group_by: 'round' }, false)
    expect(spies.offers).toHaveBeenCalledWith({ ...last30(), group_by: 'none' }, false)
    expect(spies.sources).toHaveBeenCalledWith(last30(), false)
    expect(spies.jobs).toHaveBeenCalledWith({ ...last30(), status: '招聘中', stale_days: 14 }, false)
    await userEvent.hover(screen.getByTestId('info-hint'))
    expect(await screen.findByText(/分析页签是在原有报表之外增加的/)).toBeInTheDocument()
  })

  it('shows the hiring cycle by stretch, with the sample behind each, and a dash for a stretch nobody went through', async () => {
    renderWithProviders(<AnalysisTab />)
    const table = await screen.findByTestId('segments-table')
    const rowOf = (text: string) => within(table).getByText(text).closest('tr') as HTMLElement
    expect(rowOf('入库 → 首次面试').querySelector('[data-field="avg_days"]')?.textContent).toBe('3.0')
    expect(rowOf('入库 → 首次面试').querySelector('[data-field="n"]')?.textContent).toBe('6')
    expect(rowOf('接受 → 入职').querySelector('[data-field="avg_days"]')?.textContent).toBe('—')
  })

  it('shows the interviews by round, "4 or more" for the last, with a dash for a rate without people', async () => {
    renderWithProviders(<AnalysisTab />)
    const table = await screen.findByTestId('interview-groups')
    expect(within(table).getByText('第 1 轮')).toBeInTheDocument()
    expect(within(table).getByText('4 轮及以上')).toBeInTheDocument()
    const four = within(table).getByText('4 轮及以上').closest('tr') as HTMLElement
    expect(four.querySelector('[data-field="pass_rate_pct"]')?.textContent).toBe('—')
  })

  it('shows the offers with their rate and answer time, and the reasons, "not filled" for a blank one', async () => {
    renderWithProviders(<AnalysisTab />)
    const block = await screen.findByTestId('block-offers')
    await within(block).findByTestId('decline-reasons')
    expect(within(block).getByText(/71.4%/)).toBeInTheDocument()
    expect(within(block).getByText('2.5 天（7 人）')).toBeInTheDocument()
    const decline = within(block).getByTestId('decline-reasons')
    expect(within(decline).getByText('未填写')).toBeInTheDocument()
    expect(within(block).getByTestId('reject-reasons')).toHaveTextContent('4')
  })

  it('names the channels, "not filled" and "other channels" in words, and says how many went straight to the pool', async () => {
    renderWithProviders(<AnalysisTab />)
    const table = await screen.findByTestId('source-rows')
    expect(within(table).getByText('Boss')).toBeInTheDocument()
    expect(within(table).getByText('未填写')).toBeInTheDocument()
    expect(within(table).getByText('其他渠道')).toBeInTheDocument()
    expect(screen.getByText(/直接入储备库的简历/).textContent).toContain('4')
  })

  it('lists every reason the rules give for each job, and what is in hand', async () => {
    renderWithProviders(<AnalysisTab />)
    const table = await screen.findByTestId('job-rows')
    expect(within(table).getByText('在手候选人停滞较多')).toBeInTheDocument()
    expect(within(table).getByText('待审积压')).toBeInTheDocument()
    expect(within(table).getByText(/待审 3 · 面试中 1/)).toBeInTheDocument()
  })

  it('asks again for the window of a preset, all blocks at once', async () => {
    renderWithProviders(<AnalysisTab />)
    await screen.findByTestId('job-rows')
    await userEvent.click(screen.getByRole('button', { name: '近 7 天' }))
    const want = { date_from: addDays(todayBeijing(), -6), date_to: todayBeijing() }
    await waitFor(() => expect(spies.sources).toHaveBeenLastCalledWith(want, false))
    await waitFor(() => expect(spies.offers).toHaveBeenLastCalledWith({ ...want, group_by: 'none' }, false))
  })

  it('takes the last month as the first to the last day of the month before this one', async () => {
    renderWithProviders(<AnalysisTab />)
    await screen.findByTestId('job-rows')
    await userEvent.click(screen.getByRole('button', { name: '上月' }))
    const prev = presetRange('lastMonth', todayBeijing())
    await waitFor(() => expect(spies.sources).toHaveBeenLastCalledWith({ date_from: prev.from, date_to: prev.to }, false))
  })

  it('takes this month as its first day to today', async () => {
    renderWithProviders(<AnalysisTab />)
    await screen.findByTestId('job-rows')
    await userEvent.click(screen.getByRole('button', { name: '本月' }))
    await waitFor(() => expect(spies.sources).toHaveBeenLastCalledWith({ date_from: monthStart(todayBeijing().slice(0, 7)), date_to: todayBeijing() }, false))
  })

  it('shows which preset the window is exactly', async () => {
    renderWithProviders(<AnalysisTab />)
    await screen.findByTestId('job-rows')
    expect(screen.getByRole('button', { name: '近 30 天', pressed: true })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('开始日期'), { target: { value: addDays(todayBeijing(), -10) } })
    await waitFor(() => expect(screen.getByRole('button', { name: '近 30 天', pressed: false })).toBeInTheDocument())
  })

  it('asks for nothing, and says why, when the window is longer than the server allows', async () => {
    renderWithProviders(<AnalysisTab />)
    await screen.findByTestId('job-rows')
    fireEvent.change(screen.getByLabelText('开始日期'), { target: { value: '2024-01-01' } })
    expect(await screen.findByText('日期范围不能超过 366 天')).toBeInTheDocument()
    expect(spies.sources.mock.calls.some(([r]) => (r as { date_from: string }).date_from === '2024-01-01')).toBe(false)
    expect(screen.queryByTestId('block-offers')).not.toBeInTheDocument()
  })

  it('asks for the grouping a block is switched to, and only that block', async () => {
    renderWithProviders(<AnalysisTab />)
    const block = await screen.findByTestId('block-time-to-hire')
    await screen.findByTestId('segments-table')
    const interviewCalls = spies.interviews.mock.calls.length
    await userEvent.click(within(block).getByRole('combobox', { name: '分组' }))
    // antd draws the options twice: a hidden list for screen readers (role=option) and the items that take the click.
    await userEvent.click(await screen.findByTitle('按职位'))
    await waitFor(() => expect(spies.timeToHire).toHaveBeenLastCalledWith({ ...last30(), group_by: 'job' }, false))
    expect(await within(block).findByTestId('groups-table')).toHaveTextContent('Java 工程师')
    expect(spies.interviews.mock.calls.length).toBe(interviewCalls)
  })

  it('narrows the jobs by status, project team and stall threshold', async () => {
    renderWithProviders(<AnalysisTab />)
    const block = await screen.findByTestId('block-jobs')
    await within(block).findByTestId('job-rows')
    await userEvent.click(within(block).getByRole('combobox', { name: '职位状态' }))
    await userEvent.click(await screen.findByTitle('已结束'))
    await waitFor(() => expect(spies.jobs).toHaveBeenLastCalledWith(expect.objectContaining({ status: '已结束' }), false))
    await userEvent.click(within(block).getByRole('combobox', { name: '项目组' }))
    // the jobs table also gives this team's cells that title: the dropdown is the one drawn last
    await userEvent.click((await screen.findAllByTitle('蚂蚁组')).at(-1)!)
    await waitFor(() => expect(spies.jobs).toHaveBeenLastCalledWith(expect.objectContaining({ status: '已结束', project_team_id: 1 }), false))
  })

  it('lets one block fail without taking the others with it, and retries them all', async () => {
    spies.offers.mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR'))
    renderWithProviders(<AnalysisTab />)
    const failing = await screen.findByTestId('block-offers')
    expect(await within(failing).findByText(/加载失败/)).toBeInTheDocument()
    expect(await screen.findByTestId('segments-table')).toBeInTheDocument()
    expect(await screen.findByTestId('job-rows')).toBeInTheDocument()
    await userEvent.click(within(failing).getByRole('button', { name: '重试' }))
    expect(await within(failing).findByTestId('decline-reasons')).toBeInTheDocument()
  })

  it('exports one block with its own window and grouping', async () => {
    const exp = vi.spyOn(recruitReportApi, 'export').mockResolvedValue(new Blob(['x']))
    Object.assign(window.URL, { createObjectURL: vi.fn(() => 'blob:x'), revokeObjectURL: vi.fn() })
    renderWithProviders(<AnalysisTab />)
    const block = await screen.findByTestId('block-interviews')
    await within(block).findByTestId('interview-groups')
    await userEvent.click(within(block).getByRole('button', { name: '导出' }))
    await waitFor(() => expect(exp).toHaveBeenCalledWith('interviews', 'xlsx', { ...last30(), group_by: 'round' }))
  })
})

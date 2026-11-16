import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { recruitReportApi } from '../api'
import { apiError, daily, hrPerformance, monthly, ok, overview, weekly } from '../testData'
import { RecruitReportPage } from './RecruitReportPage'
import { visibleTabs } from './tabs'

const as = (permissions: string[]) => useAuthStore.setState({ permissions, user: { user_id: 'u', name: 'u', roles: [] } })

beforeEach(() => {
  as(['recruit:report', 'recruit:view'])
  vi.spyOn(recruitReportApi, 'overview').mockResolvedValue(ok(overview()))
  vi.spyOn(recruitReportApi, 'hrPerformance').mockResolvedValue(ok(hrPerformance()))
  vi.spyOn(recruitReportApi, 'daily').mockResolvedValue(ok(daily()))
  vi.spyOn(recruitReportApi, 'weekly').mockResolvedValue(ok(weekly()))
  vi.spyOn(recruitReportApi, 'monthly').mockResolvedValue(ok(monthly()))
  vi.spyOn(recruitReportApi, 'insightHistory').mockRejectedValue(apiError(403, 'REPORT_RECRUIT_INSIGHT_SCOPE'))
  vi.spyOn(recruitReportApi, 'funnelCandidates').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 20 }))
})
afterEach(() => vi.restoreAllMocks())

describe('visibleTabs', () => {
  it('keeps the efficiency tab for who holds recruit:report-hr', () => {
    expect(visibleTabs(true)).toEqual(['overview', 'team', 'daily', 'weekly', 'monthly', 'analysis'])
    expect(visibleTabs(false)).toEqual(['overview', 'daily', 'weekly', 'monthly', 'analysis'])
    expect(visibleTabs(false, false)).toEqual(['overview', 'weekly', 'monthly', 'analysis'])
  })
})

describe('RecruitReportPage', () => {
  it('tells a user without recruit:report that they have no access, and asks the server for nothing', () => {
    as(['recruit:view'])
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview' })
    expect(screen.getByText('无访问权限')).toBeInTheDocument()
    expect(screen.queryByRole('tablist')).not.toBeInTheDocument()
    expect(recruitReportApi.overview).not.toHaveBeenCalled()
  })

  it('opens on the overview and offers the tabs, without the efficiency tab to who may not see it', async () => {
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview' })
    // antd names the tab strip's wrapper and draws the tablist inside it
    const tabs = within(screen.getByLabelText('招聘报表页签')).getByRole('tablist')
    expect(within(tabs).getAllByRole('tab').map((x) => x.textContent)).toEqual(['概览', '日报', '周报', '月报', '分析'])
    expect(within(tabs).getByRole('tab', { name: '概览', selected: true })).toBeInTheDocument()
    expect(await screen.findByTestId('kpi-open-jobs')).toBeInTheDocument()
  })

  it('shows the efficiency tab to who holds recruit:report-hr', () => {
    as(['recruit:report', 'recruit:report-hr', 'recruit:view'])
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview' })
    expect(screen.getByRole('tab', { name: '团队人效' })).toBeInTheDocument()
  })

  it('opens the tab the address names, so a link to a week report opens it', async () => {
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview?tab=weekly' })
    expect(screen.getByRole('tab', { name: '周报', selected: true })).toBeInTheDocument()
    expect(await screen.findByText('本周招聘漏斗')).toBeInTheDocument()
  })

  it('falls back to the overview for a tab it does not have, such as the efficiency tab of a user who may not see it', async () => {
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview?tab=team' })
    expect(screen.getByRole('tab', { name: '概览', selected: true })).toBeInTheDocument()
    expect(recruitReportApi.hrPerformance).not.toHaveBeenCalled()
    expect(await screen.findByTestId('kpi-open-jobs')).toBeInTheDocument()
  })

  it('switches from tab to tab', async () => {
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview' })
    await userEvent.click(screen.getByRole('tab', { name: '日报' }))
    expect(await screen.findByText('当天新简历')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('tab', { name: '月报' }))
    expect(await screen.findByText('期望薪资分布')).toBeInTheDocument()
  })

  it('opens the list behind a funnel figure for who may view candidates', async () => {
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview' })
    await userEvent.click((await screen.findAllByRole('button', { name: /✓ \d+ 人走到这一步/ }))[0])
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    expect(recruitReportApi.funnelCandidates).toHaveBeenCalledWith(expect.objectContaining({ stage: 'interview', loss: false }))
  })

  it('shows the funnel figures as plain text, not as links, to who may not view candidates (the list has contact details)', async () => {
    as(['recruit:report'])
    renderWithProviders(<RecruitReportPage />, { route: '/hr/overview' })
    expect(await screen.findByText('✓ 70 人走到这一步')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /人走到这一步/ })).not.toBeInTheDocument()
  })
})

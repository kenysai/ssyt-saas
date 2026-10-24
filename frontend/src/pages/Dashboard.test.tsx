import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { reportApi, type DashboardData } from '@/modules/report/api'
import { recruitReportApi } from '@/modules/recruit_report/api'
import { Dashboard } from './Dashboard'

// jsdom has no layout for the charts; what they draw is not what is tested here.
vi.mock('@/modules/report/components/charts/TrendLineChart', () => ({ TrendLineChart: () => <div>人数趋势图</div> }))
vi.mock('@/modules/report/components/charts/CategoryBarChart', () => ({ CategoryBarChart: () => <div>条形图</div> }))

const dashboard = (over: Partial<DashboardData['stats']> = {}): DashboardData => ({
  stats: { total_employees: 50, active_employees: 42, total_projects: 12, active_projects: 7, total_clients: 5, open_positions: 3, pending_approvals: 0, allocation_issues: 4, ...over },
  allocation_summary: [],
  project_status_distribution: [],
  recruitment_pipeline: [],
})
const overview = (kpi: Partial<{ overdue: number; within7: number; offers: number; slots: number }> = {}) => ({
  success: true as const,
  data: {
    kpi: {
      open_jobs: 3, recent_resumes_30d: 0, pending_interview_slots: kpi.slots ?? 0, interviewing_candidates: 0, total_onboarded: 0,
      offers_awaiting_decision: kpi.offers ?? 0, onboarding: { overdue: kpi.overdue ?? 0, within7: kpi.within7 ?? 0, no_date: 0, total: 0 },
    },
    funnel: [], status_distribution: [], team_performance: [],
  },
})

function setup(menus: string[], permissions: string[] = [], roles: string[] = ['hr']) {
  useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: '小王', roles }, menus, permissions })
  return renderWithProviders(
    <Routes>
      <Route path="/" element={<Dashboard />} />
      <Route path="/allocation" element={<div>分配页</div>} />
      <Route path="/hr/onboarding" element={<div>入职页</div>} />
      <Route path="/employees" element={<div>员工页</div>} />
    </Routes>,
  )
}

beforeEach(() => {
  vi.spyOn(reportApi, 'dashboard').mockResolvedValue(dashboard())
  vi.spyOn(reportApi, 'monthlyTrend').mockResolvedValue({ data: [{ month: '2026-09', value: 40 }, { month: '2026-10', value: 42 }] })
  vi.spyOn(recruitReportApi, 'overview').mockResolvedValue(overview({ overdue: 2, within7: 1, offers: 3, slots: 5 }) as never)
})
afterEach(() => vi.restoreAllMocks())

describe('Dashboard', () => {
  it('greets the user by name', async () => {
    setup(['menu:employees'])
    expect(await screen.findByText('你好，小王')).toBeInTheDocument()
  })

  it('lists what needs action, with its count, and opens the page that handles it', async () => {
    setup(['menu:allocation', 'menu:hr'], ['recruit:report'])
    const list = (await screen.findByText('需要处理')).closest('.MuiCard-root') as HTMLElement
    expect(within(list).getByText('分配异常的员工（总分配率不是 100%）')).toBeInTheDocument()
    expect(within(list).getByText('已逾期未入职的候选人')).toBeInTheDocument()
    expect(within(list).getByText('等待候选人答复的 Offer')).toBeInTheDocument()
    await userEvent.click(within(list).getByText('已逾期未入职的候选人'))
    expect(await screen.findByText('入职页')).toBeInTheDocument()
  })

  it('leaves out an item with nothing to do, and says so when there is none', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({ allocation_issues: 0 }))
    vi.mocked(recruitReportApi.overview).mockResolvedValue(overview() as never)
    setup(['menu:allocation', 'menu:hr'], ['recruit:report'])
    expect(await screen.findByText('目前没有需要处理的事项')).toBeInTheDocument()
    expect(screen.queryByText('已逾期未入职的候选人')).not.toBeInTheDocument()
  })

  it('shows the headline figure with its change against last month, and opens its page', async () => {
    setup(['menu:employees'])
    const card = await screen.findByRole('button', { name: '在职员工' })
    expect(within(card).getByText('42')).toBeInTheDocument()
    expect(within(card).getByText('较上月 +2')).toBeInTheDocument()
    await userEvent.click(card)
    expect(await screen.findByText('员工页')).toBeInTheDocument()
  })

  it('shows only the blocks of the modules the user has a menu for', async () => {
    setup(['menu:employees'])
    await screen.findByRole('button', { name: '在职员工' })
    expect(screen.queryByRole('button', { name: '活跃项目' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '招聘职位' })).not.toBeInTheDocument()
    expect(screen.queryByText('需要处理')).not.toBeInTheDocument()
    expect(recruitReportApi.overview).not.toHaveBeenCalled() // and does not ask for what it will not show
  })

  it('does not ask for the recruitment figures without the report permission', async () => {
    setup(['menu:hr'], [])
    await screen.findByRole('button', { name: '招聘职位' })
    expect(recruitReportApi.overview).not.toHaveBeenCalled()
  })

  it('says there is nothing to show to someone with the dashboard menu only', async () => {
    setup([], [], ['finance'])
    expect(await screen.findByText(/目前没有可显示的内容/)).toBeInTheDocument()
  })
})

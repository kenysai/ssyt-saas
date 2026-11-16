import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes, useLocation } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { reportApi, type DashboardData } from '@/modules/report/api'
import { recruitReportApi } from '@/modules/recruit_report/api'
import { Dashboard } from './Dashboard'

// jsdom has no layout for the charts; the data they are handed is what is tested here.
vi.mock('@/modules/report/components/charts/TrendLineChart', () => ({ TrendLineChart: () => <div>人数趋势图</div> }))
vi.mock('@/modules/report/components/charts/CategoryBarChart', () => ({
  CategoryBarChart: ({ data }: { data: { name: string; value: number }[] }) => (
    <div>条形图{data.map((d) => `${d.name}=${d.value}`).join(',')}</div>
  ),
}))
vi.mock('@/modules/report/components/charts/DonutChart', () => ({
  DonutChart: ({ data, centerCaption }: { data: { name: string; value: number }[]; centerCaption: string }) => (
    <div>环形图{data.map((d) => `${d.name}=${d.value}`).join(',')}（中心:{centerCaption}）</div>
  ),
}))
vi.mock('@/modules/report/components/charts/chartHeight', () => ({
  // the height only decides the drawn size in a real browser; that the cards of a row end together, and the two
  // rings with them, is what the browser check measures
  CHART_HEIGHT: 340,
  stackedBarHeight: () => 340,
}))
vi.mock('@/modules/report/components/charts/StackedBarChart', () => ({
  StackedBarChart: ({ categories, series }: { categories: string[]; series: { label: string; values: number[] }[] }) => (
    <div>
      堆叠图{categories.join(',')}
      {series.map((s) => `${s.label}:${s.values.join('/')}`)}
    </div>
  ),
}))

const dashboard = (over: Partial<DashboardData['stats']> = {}, extra: Partial<DashboardData> = {}): DashboardData => ({
  scoped: false,
  stats: {
    total_employees: 50, active_employees: 42, total_projects: 12, active_projects: 7, total_clients: 5, open_positions: 3, pending_approvals: 0,
    allocation_issues: 4, allocation_over: 2, allocation_idle: 1, allocation_under: 1,
    own_company_id: 3, own_company_name: '盛世云图', own_company_employees: 30, ...over,
  },
  attention: {
    projects_ending_30d: 2, assets_borrow_overdue: 1, projects_missing_end_date: 0,
    ending_projects: [{ id: 1, name: '蚂蚁钱包', estimated_end_date: '2026-11-10' }, { id: 2, name: '滴滴金融', estimated_end_date: '2026-11-20' }],
  },
  position_structure: [], level_structure: [], unit_structure: [], client_share: [],
  recruitment_pipeline: [],
  ...extra,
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

// Shows where a link went, with its query, so that the filter in the address can be seen.
function Landed({ name }: { name: string }) {
  const { search } = useLocation()
  return <div>{name}{decodeURIComponent(search)}</div>
}

function setup(menus: string[], permissions: string[] = [], roles: string[] = ['hr']) {
  useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: '小王', roles }, menus, permissions })
  return renderWithProviders(
    <Routes>
      <Route path="/" element={<Dashboard />} />
      <Route path="/allocation" element={<Landed name="分配页" />} />
      <Route path="/hr/onboarding" element={<Landed name="入职页" />} />
      <Route path="/hr/candidates" element={<Landed name="候选人页" />} />
      <Route path="/employees" element={<Landed name="员工页" />} />
      <Route path="/assets/list" element={<Landed name="资产页" />} />
      <Route path="/projects" element={<Landed name="项目页" />} />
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

  it('puts a pill on every kind of thing to do, and opens the page that handles it', async () => {
    setup(['menu:allocation', 'menu:hr'], ['recruit:report'])
    const list = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    for (const label of ['超配的员工（总分配率高于 100%）', '空闲的员工（没有分配项目）', '分配不满的员工（低于 100%）']) {
      expect(within(list).getByTitle(label)).toBeInTheDocument()
    }
    expect(await within(list).findByTitle('等待候选人答复的 Offer')).toBeInTheDocument()
    await userEvent.click(within(list).getByTitle('已逾期未入职的候选人'))
    expect(await screen.findByText('入职页?risk=overdue')).toBeInTheDocument()
  })

  it('opens each kind of allocation issue on the people it counts', async () => {
    setup(['menu:allocation'])
    const list = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    expect(within(list).getByTitle('超配的员工（总分配率高于 100%）')).toHaveTextContent('2')
    await userEvent.click(within(list).getByTitle('空闲的员工（没有分配项目）'))
    expect(await screen.findByText('分配页?state=idle')).toBeInTheDocument()
  })

  it('opens the week of onboarding on its page', async () => {
    setup(['menu:hr'], ['recruit:report'])
    const list = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    await userEvent.click(await within(list).findByTitle('7 天内待入职的候选人'))
    expect(await screen.findByText('入职页?risk=within7')).toBeInTheDocument()
  })

  it('opens the offers waiting for an answer on the candidates whose offer has been sent', async () => {
    setup(['menu:hr'], ['recruit:report'])
    const list = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    await userEvent.click(await within(list).findByTitle('等待候选人答复的 Offer'))
    expect(await screen.findByText('候选人页?offer_status=已发出')).toBeInTheDocument()
  })

  it('lists the overdue loans of assets, for who has the assets menu', async () => {
    setup(['menu:projects', 'menu:assets'])
    const list = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    await userEvent.click(within(list).getByTitle('借用已逾期的资产'))
    expect(await screen.findByText('资产页')).toBeInTheDocument()
  })

  it('counts the projects ending soon in a pill, names none of them, and opens the projects page', async () => {
    setup(['menu:projects'])
    const box = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    const pill = within(box).getByTitle('30 天内到期的项目')
    // the count, in the words the pill has room for; the projects themselves are the projects page's business
    expect(pill).toHaveTextContent('30天内到期')
    expect(pill).toHaveTextContent('2')
    for (const name of ['蚂蚁钱包', '滴滴金融', '2026-11-10', '2026-11-20']) {
      expect(within(box).queryByText(name)).not.toBeInTheDocument()
    }
    await userEvent.click(pill)
    expect(await screen.findByText('项目页')).toBeInTheDocument()
  })

  it('says each kind in a couple of words, counts it, and puts what is already late first', async () => {
    setup(['menu:allocation', 'menu:projects'])
    const box = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    // one pill per kind that has something to do, worst first; the kinds with none are not there at all
    expect(within(box).getAllByRole('button').map((b) => b.textContent)).toEqual([
      '超配员工2',
      '空闲员工1',
      '30天内到期项目2',
      '分配不满员工1',
    ])
  })

  it('shows no pill for the projects ending soon when none ends soon, and nudges to fill the missing end dates', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({}, { attention: { projects_ending_30d: 0, assets_borrow_overdue: 0, projects_missing_end_date: 35, ending_projects: [] } }))
    setup(['menu:projects'])
    const list = (await screen.findByText('需要处理')).closest('[data-testid="dashboard-attention"]') as HTMLElement
    expect(within(list).getByTitle('进行中但没填预计结束日期的项目')).toHaveTextContent('35')
    expect(within(list).queryByTitle('30 天内到期的项目')).not.toBeInTheDocument()
  })

  it('draws the four structures of the staff, the client one only for who has the projects menu', async () => {
    setup(['menu:employees'])
    for (const title of ['事业部人力', '岗位结构', '等级结构']) expect(await screen.findByText(title)).toBeInTheDocument()
    expect(screen.queryByText('客户人力占比')).not.toBeInTheDocument()
    expect(screen.queryByText('招聘管道')).not.toBeInTheDocument()
    expect(screen.queryByText('项目状态分布')).not.toBeInTheDocument()
  })

  it('draws every business unit, rather than hiding the smaller ones behind 「其他」', async () => {
    const units = Array.from({ length: 12 }, (_, i) => ({ name: `BU${i + 1}`, busy: 100 - i * 5, idle: 1, other: 0 }))
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({}, {
      // a unit with no department name still gets one on the chart
      unit_structure: [...units, { name: '', busy: 3, idle: 2, other: 0 }],
    }))
    setup(['menu:employees'])
    // Thirteen units are drawn as thirteen bars: the tail used to be added up as 其他, which read like unclassified
    // people while it hid real units (BU10 with 26 people, say).
    expect(await screen.findByText(/堆叠图BU1,BU2,BU3,BU4,BU5,BU6,BU7,BU8,BU9,BU10,BU11,BU12,未归属部门/)).toBeInTheDocument()
    expect(screen.queryByText(/其他/)).not.toBeInTheDocument()
    // every unit keeps its own numbers: BU12 is 45/1, the unit-less group 3/2
    expect(screen.getByText(/在岗:100\/95\/90\/85\/80\/75\/70\/65\/60\/55\/50\/45\/3/)).toBeInTheDocument()
    expect(screen.getByText(/空闲:1\/1\/1\/1\/1\/1\/1\/1\/1\/1\/1\/1\/2/)).toBeInTheDocument()
  })

  it('draws a share of a few parts as a ring, and the long lists as bars', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({}, {
      level_structure: [{ label: 'junior', count: 2 }, { label: 'mid', count: 8 }],
      position_structure: [{ label: '研发工程师', count: 439 }, { label: '质量保障工程师', count: 129 }],
      client_share: [{ name: '滴滴出行科技有限公司', short_name: '滴滴', fte: 60 }],
    }))
    setup(['menu:employees', 'menu:projects'])
    // the ring carries what its parts add up to, in the unit the caller counts in
    expect(await screen.findByText(/环形图初级=2,中级=8（中心:总人数）/)).toBeInTheDocument()
    expect(screen.getByText(/环形图滴滴=60（中心:全职当量）/)).toBeInTheDocument()
    // 16 positions and a 9-row unit breakdown keep their names down the side of a bar chart
    expect(screen.getByText(/条形图研发工程师=439,质量保障工程师=129/)).toBeInTheDocument()
  })

  it('says how much of the effort rests on the two biggest clients', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({}, { client_share: [{ name: 'A', short_name: '', fte: 60 }, { name: 'B', short_name: '', fte: 30 }, { name: 'C', short_name: '', fte: 10 }] }))
    setup(['menu:employees', 'menu:projects'])
    expect(await screen.findByText('前 2 名客户占 90%')).toBeInTheDocument()
  })

  it('names a client by its short name in the chart, the full name only staying in the tooltip', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({}, {
      client_share: [{ name: '滴滴出行科技有限公司', short_name: '滴滴', fte: 60 }, { name: '蚂蚁集团', short_name: '', fte: 40 }],
    }))
    setup(['menu:employees', 'menu:projects'])
    expect(await screen.findByText(/滴滴=60/)).toBeInTheDocument()
    // a client with no short name keeps its full name
    expect(screen.getByText(/蚂蚁集团=40/)).toBeInTheDocument()
    expect(screen.queryByText(/滴滴出行科技有限公司/)).not.toBeInTheDocument()
  })

  it('shows a department-scoped user only the figures of people: nothing of projects, assets or recruitment', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard(
      { own_company_id: 0, own_company_name: '', own_company_employees: 0 }, { scoped: true },
    ))
    setup(['menu:employees', 'menu:allocation', 'menu:projects', 'menu:assets', 'menu:hr'], ['recruit:report'])
    await screen.findByRole('button', { name: '所有员工' })
    // our own company is a company-wide figure, so the server leaves it out of a scoped request and the card is gone
    expect(screen.queryByRole('button', { name: '盛世云图员工' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '活跃项目' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '招聘职位' })).not.toBeInTheDocument()
    expect(screen.getByTitle('超配的员工（总分配率高于 100%）')).toBeInTheDocument()
    expect(screen.queryByTitle('30 天内到期的项目')).not.toBeInTheDocument()
    expect(screen.queryByTitle('借用已逾期的资产')).not.toBeInTheDocument()
    expect(screen.queryByText('客户人力占比')).not.toBeInTheDocument()
    expect(screen.getByText('事业部人力')).toBeInTheDocument()
    expect(recruitReportApi.overview).not.toHaveBeenCalled()
    expect(reportApi.monthlyTrend).not.toHaveBeenCalledWith(expect.objectContaining({ metric: 'active_projects' }))
  })

  it('leaves out an item with nothing to do, and says so when there is none', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({ allocation_issues: 0, allocation_over: 0, allocation_idle: 0, allocation_under: 0 }, { attention: { projects_ending_30d: 0, assets_borrow_overdue: 0, projects_missing_end_date: 0, ending_projects: [] } }))
    vi.mocked(recruitReportApi.overview).mockResolvedValue(overview() as never)
    setup(['menu:allocation', 'menu:hr'], ['recruit:report'])
    expect(await screen.findByText('目前没有需要处理的事项')).toBeInTheDocument()
    expect(screen.queryByText('已逾期未入职的候选人')).not.toBeInTheDocument()
  })

  it('counts the whole roster, and opens the employee list on it', async () => {
    setup(['menu:employees'])
    const card = await screen.findByRole('button', { name: '所有员工' })
    // every record, the people who left included: the figure has no change against last month, which counts the
    // people employed then
    expect(within(card).getByText('50')).toBeInTheDocument()
    await userEvent.click(card)
    expect(await screen.findByText('员工页')).toBeInTheDocument()
  })

  it('counts our own company beside the roster, and opens the list filtered to it', async () => {
    setup(['menu:employees'])
    const card = await screen.findByRole('button', { name: '盛世云图员工' })
    expect(within(card).getByText('30')).toBeInTheDocument()
    await userEvent.click(card)
    expect(await screen.findByText('员工页?company_id=3')).toBeInTheDocument()
  })

  it('has no card for our own company while no company is marked as ours', async () => {
    vi.mocked(reportApi.dashboard).mockResolvedValue(dashboard({ own_company_id: 0, own_company_name: '', own_company_employees: 0 }))
    setup(['menu:employees'])
    await screen.findByRole('button', { name: '所有员工' })
    expect(screen.queryByRole('button', { name: '盛世云图员工' })).not.toBeInTheDocument()
  })

  it('shows only the blocks of the modules the user has a menu for', async () => {
    setup(['menu:employees'])
    await screen.findByRole('button', { name: '所有员工' })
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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { departmentApi } from '@/modules/organization/api'
import { projectApi } from '@/modules/project/api'
import { allocationApi, type MonthlyAllocation } from '../api'
import { AllocationListPage } from './AllocationListPage'

const ok = <T,>(data: T) => ({ success: true as const, data })

const row = { employee_id: 1, employee_name: '程祥', month: '2026-11-01', total_pct: 0, is_valid: false, projects: [] } as MonthlyAllocation
const projects = [{ id: 2, name: '乙项目', code: '', status: 'active', client_id: 1, client_name: '客户' }]

// jsdom has no layout; give the grid a size so it renders its rows.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['allocation:view', 'allocation:edit'], user: { user_id: 'u', name: 'U', roles: ['x'] } })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

describe('AllocationListPage: the department of the month', () => {
  it('filters by the department on the row, and a parent covers its sub-departments', async () => {
    const user = userEvent.setup()
    const rows = [
      { ...row, employee_id: 1, employee_name: '研发的人', department_id: 2, department_name: '前端组', today_state: 'idle' as const },
      { ...row, employee_id: 2, employee_name: '市场的人', department_id: 5, department_name: '市场部', today_state: 'idle' as const },
      // no department for that month: nothing to match it against
      { ...row, employee_id: 3, employee_name: '没记录的人', today_state: 'idle' as const },
    ]
    vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue(ok(rows) as never)
    vi.spyOn(allocationApi, 'getAllocationAnomalies').mockResolvedValue(ok({ month: '2026-11', issues: [] }) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({
      departments: [
        { id: 1, name: '研发中心', children: [{ id: 2, name: '前端组', children: [] }] },
        { id: 5, name: '市场部', children: [] },
      ],
    }) as never)

    renderWithProviders(<AllocationListPage />)
    expect(await screen.findByText('研发的人')).toBeInTheDocument()
    expect(await screen.findByText('市场的人')).toBeInTheDocument()
    expect(await screen.findByText('没记录的人')).toBeInTheDocument()

    await user.click(screen.getByRole('combobox', { name: '部门' }))
    // The row of a department that has children also carries the expand arrow, whose name is part of the row's.
    await user.click(await screen.findByRole('menuitemcheckbox', { name: /研发中心/ }))

    await waitFor(() => expect(screen.queryByText('市场的人')).not.toBeInTheDocument())
    expect(screen.queryByText('没记录的人')).not.toBeInTheDocument()
    // the person is in 前端组 that month, which the parent department covers
    expect(screen.getByText('研发的人')).toBeInTheDocument()
  })
})

describe('AllocationListPage: the state the dashboard links with', () => {
  it('lists the rows the server says are in that state today, and only those', async () => {
    const rows = [
      { ...row, employee_id: 1, employee_name: '闲着的人', today_state: 'idle' as const },
      { ...row, employee_id: 2, employee_name: '超载的人', total_pct: 120, today_state: 'over' as const },
      // a month that does not include today carries no state: the row belongs to no list
      { ...row, employee_id: 3, employee_name: '没有状态的人' },
    ]
    vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue(ok(rows) as never)
    vi.spyOn(allocationApi, 'getAllocationAnomalies').mockResolvedValue(ok({ month: '2026-11', issues: [] }) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)

    renderWithProviders(<AllocationListPage />, { route: '/allocation?state=idle' })
    expect(await screen.findByText('闲着的人')).toBeInTheDocument()
    expect(screen.queryByText('超载的人')).not.toBeInTheDocument()
    expect(screen.queryByText('没有状态的人')).not.toBeInTheDocument()
  })
})

describe('AllocationListPage: the gap list it opens on', () => {
  const rows = [
    { ...row, employee_id: 1, employee_name: '闲着的人', department_id: 2, department_name: '前端组', today_state: 'idle' as const },
    { ...row, employee_id: 2, employee_name: '超载的人', total_pct: 120, today_state: 'over' as const },
    // exactly 100%: nothing to schedule, so the list leaves them out
    { ...row, employee_id: 3, employee_name: '满配的人', total_pct: 100 },
  ]

  beforeEach(() => {
    vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue(ok(rows) as never)
    vi.spyOn(allocationApi, 'getAllocationAnomalies').mockResolvedValue(ok({ month: '2026-11', issues: [] }) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)
  })

  it('counts the people with a gap, lists them, and keeps everyone one tab away', async () => {
    const user = userEvent.setup()
    renderWithProviders(<AllocationListPage />)

    expect(await screen.findByText('闲着的人')).toBeInTheDocument()
    expect(screen.getByText('超载的人')).toBeInTheDocument()
    expect(screen.queryByText('满配的人')).not.toBeInTheDocument()
    // the count is of everyone the page is about, and each gap says how many it holds
    expect(screen.getByText('共 3 人')).toBeInTheDocument()
    expect(screen.getByText('空闲 1')).toBeInTheDocument()
    expect(screen.getByText('超配 1')).toBeInTheDocument()
    expect(screen.getByText('不满配 0')).toBeInTheDocument()
    // the department of the month is a column, not only a filter
    expect(screen.getByRole('columnheader', { name: '当月部门' })).toBeInTheDocument()
    expect(screen.getByText('前端组')).toBeInTheDocument()

    // a name search for someone at exactly 100% must not come back empty: the full list is a tab away
    await user.click(screen.getByRole('tab', { name: '全部人员' }))
    expect(await screen.findByText('满配的人')).toBeInTheDocument()
    expect(screen.getByText('闲着的人')).toBeInTheDocument()
  })

  it('no longer labels a row normal or abnormal: the gap is the only thing the page judges', async () => {
    renderWithProviders(<AllocationListPage />)
    expect(await screen.findByText('闲着的人')).toBeInTheDocument()
    // the old column read "异常" on anyone not at exactly 100%, idle included, which is what the gap means
    expect(screen.queryByRole('columnheader', { name: '状态' })).not.toBeInTheDocument()
    expect(screen.queryByText('异常')).not.toBeInTheDocument()
  })

  it('opens the projects of the person on a row, with the way to their whole history', async () => {
    const user = userEvent.setup()
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({
      items: [{ id: 7, employee_id: 1, project_id: 2, project: { id: 2, name: '乙项目' }, status: 'active', join_date: '2025-01-01', allocation_pct: 100 }],
      total: 1, page: 1, page_size: 100,
    }) as never)
    renderWithProviders(<AllocationListPage />)

    await user.click(await screen.findByRole('row', { name: /闲着的人/ }))
    const ops = await screen.findByRole('dialog', { name: '项目分配 - 闲着的人' })
    expect(within(ops).getByText('乙项目')).toBeInTheDocument()

    await user.click(within(ops).getByRole('button', { name: '查看全部投入记录' }))
    const history = await screen.findByRole('dialog', { name: '分配历史 - 闲着的人' })
    expect(within(history).getByText('乙项目')).toBeInTheDocument()
  })
})

describe('AllocationListPage: joining a project', () => {
  it('puts the chosen person on the chosen project and reloads the list', async () => {
    const monthly = vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue(ok([{ ...row, today_state: 'idle' as const }]) as never)
    vi.spyOn(allocationApi, 'getAllocationAnomalies').mockResolvedValue(ok({ month: '2026-11', issues: [] }) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)
    vi.spyOn(projectApi, 'options').mockResolvedValue(ok(projects) as never)
    const create = vi.spyOn(allocationApi, 'createAssignment').mockResolvedValue(ok({}) as never)

    renderWithProviders(<AllocationListPage />)
    await userEvent.click(await screen.findByRole('row', { name: /程祥/ }))
    await userEvent.click(await screen.findByRole('button', { name: /加入新项目/ }))
    // antd gives every layer the same title id in a test build, so the modal on top of the drawer is found by
    // its own title rather than by the name the role resolves to
    const dialog = await waitFor(() => {
      const found = screen.getAllByRole('dialog').find((d) => within(d).queryByText('加入项目'))
      if (!found) throw new Error('the join dialog is not open')
      return found
    })
    await userEvent.click(within(dialog).getByRole('combobox', { name: /项目/ }))
    // the clickable option is the one the popup draws, titled with its label (the role="option" copy takes no click)
    await userEvent.click(await screen.findByTitle('乙项目'))
    const before = monthly.mock.calls.length
    await userEvent.click(within(dialog).getByRole('button', { name: '确认' }))

    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0][0]).toMatchObject({ employee_id: 1, project_id: 2, allocation_pct: 100 })
    await waitFor(() => expect(monthly.mock.calls.length).toBeGreaterThan(before))
  })
})

describe('AllocationListPage: the issue list speaks Chinese', () => {
  it('shows the translated issue type and message, not the API values', async () => {
    const user = userEvent.setup()
    vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue(ok([{ ...row, total_pct: 200 }]) as never)
    vi.spyOn(allocationApi, 'getAllocationAnomalies').mockResolvedValue(ok({
      month: '2026-11',
      total_employees: 1,
      valid_count: 0,
      invalid_count: 1,
      issues: [{
        employee_id: 1,
        employee_name: '程祥',
        total_pct: 200,
        issue_type: 'over_allocated',
        message: 'Over-allocated: 200% (exceeds 100%)',
        month_count: 1,
      }],
    }) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)

    renderWithProviders(<AllocationListPage />)
    await user.click(await screen.findByRole('tab', { name: '异常列表' }))

    const issueRow = (await screen.findByText('程祥')).closest('tr') as HTMLElement
    expect(within(issueRow).getByText('超配')).toBeInTheDocument()
    expect(within(issueRow).getByText('超配：200%（超过 100%）')).toBeInTheDocument()
    expect(screen.queryByText('over_allocated')).not.toBeInTheDocument()
    expect(screen.queryByText('Over-allocated: 200% (exceeds 100%)')).not.toBeInTheDocument()
  })
})

describe('AllocationListPage: the anomaly count and the tab it belongs to', () => {
  it('keeps the monthly count on 全部人员, where no today-state chips would sit beside it', async () => {
    const user = userEvent.setup()
    vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue(ok([
      { ...row, employee_id: 1, employee_name: '空闲的人', today_state: 'idle' as const },
    ]) as never)
    vi.spyOn(allocationApi, 'getAllocationAnomalies').mockResolvedValue(ok({
      month: '2026-11', issues: [], invalid_count: 2, valid_count: 3, total_employees: 5,
    }) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)

    renderWithProviders(<AllocationListPage />)
    // 待调度 counts today: the month's number is not shown there, so 1 (the chips) is the only count in sight
    expect(await screen.findByText('空闲的人')).toBeInTheDocument()
    expect(screen.getByText('空闲 1')).toBeInTheDocument()
    expect(screen.queryByText('本期有 2 条分配异常')).not.toBeInTheDocument()

    await user.click(screen.getByRole('tab', { name: '全部人员' }))
    expect(await screen.findByText('本期有 2 条分配异常')).toBeInTheDocument()
  })
})

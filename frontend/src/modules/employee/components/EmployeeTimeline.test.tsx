import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { employeeApi, type EmployeeTimeline } from '../api'
import { EmployeeTimeline as TimelineView } from './EmployeeTimeline'

const ok = <T,>(data: T) => ({ success: true as const, data })

const timeline: EmployeeTimeline = {
  postings: [
    { department_id: 2, department_name: '研发中心', is_primary: true, from: '2024-03-01', to: '2025-01-01' },
    { department_id: 3, department_name: '产品中心', is_primary: true, from: '2025-01-01', to: null },
  ],
  assignments: [
    {
      id: 9, project_id: 4, project_name: '示例项目', status: 'active', percentage: 60,
      join_date: '2024-04-01', leave_date: null, planned_leave: '2026-06-30',
    },
  ],
}

afterEach(() => vi.restoreAllMocks())

describe('EmployeeTimeline', () => {
  it('shows every stretch in a department, the closed one with its end and the open one as present', async () => {
    vi.spyOn(employeeApi, 'timeline').mockResolvedValue(ok(timeline))
    renderWithProviders(<TimelineView employeeId={7} />)

    const postings = await screen.findByTestId('employee-timeline-postings')
    const rows = within(postings).getAllByRole('listitem')
    expect(rows).toHaveLength(2)
    expect(within(rows[0]).getByText('研发中心')).toBeInTheDocument()
    expect(within(rows[0]).getByText('2024-03-01 — 2025-01-01')).toBeInTheDocument()
    expect(within(rows[0]).getByText('主部门')).toBeInTheDocument()
    expect(within(rows[1]).getByText('2025-01-01 — 至今')).toBeInTheDocument()
  })

  it('reads a project stay with the plan apart from the record', async () => {
    vi.spyOn(employeeApi, 'timeline').mockResolvedValue(ok(timeline))
    renderWithProviders(<TimelineView employeeId={7} />)

    const stays = await screen.findByTestId('employee-timeline-assignments')
    const row = within(stays).getAllByRole('listitem')[0]
    expect(within(row).getByText('示例项目')).toBeInTheDocument()
    expect(within(row).getByText('2024-04-01 — 至今 · 占比 60% · 计划离场 2026-06-30')).toBeInTheDocument()
  })

  it('says a person with nothing recorded has nothing, instead of an empty list', async () => {
    vi.spyOn(employeeApi, 'timeline').mockResolvedValue(ok({ postings: [], assignments: [] }))
    renderWithProviders(<TimelineView employeeId={7} />)

    expect(await screen.findByText('暂无任职记录')).toBeInTheDocument()
    expect(screen.getByText('暂无项目投入')).toBeInTheDocument()
    expect(screen.queryByTestId('employee-timeline-postings')).not.toBeInTheDocument()
  })

  it('says it could not read the history rather than an empty one', async () => {
    vi.spyOn(employeeApi, 'timeline').mockRejectedValue(new Error('boom'))
    renderWithProviders(<TimelineView employeeId={7} />)

    expect(await screen.findByText('无法读取该员工的任职与投入记录')).toBeInTheDocument()
  })
})

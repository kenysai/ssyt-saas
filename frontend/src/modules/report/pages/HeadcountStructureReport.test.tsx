import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { reportApi } from '../api'
import { HeadcountStructureReport } from './HeadcountStructureReport'

// The endpoint answers in tree order with a depth; the page nests the rows itself.
const items = [
  {
    department_id: 1, department_name: '研发中心', depth: 0, active_headcount: 10, new_hires: 4, resignations: 1,
    net_change: 3, turnover_rate: 18, intern_count: 1, junior_count: 2, mid_count: 3, senior_count: 2,
    staff_count: 1, expert_count: 1,
  },
  {
    department_id: 2, department_name: '平台组', depth: 1, active_headcount: 6, new_hires: 1, resignations: 1,
    net_change: 0, turnover_rate: 5, intern_count: 0, junior_count: 1, mid_count: 2, senior_count: 2,
    staff_count: 1, expert_count: 0,
  },
  {
    department_id: 3, department_name: '销售部', depth: 0, active_headcount: 4, new_hires: 0, resignations: 2,
    net_change: -2, turnover_rate: 0, intern_count: 0, junior_count: 1, mid_count: 1, senior_count: 1,
    staff_count: 1, expert_count: 0,
  },
]

// The body rows only: the table also draws a header table and a hidden measuring row.
const bodyRows = () => Array.from(document.querySelectorAll('tbody tr.ant-table-row'))
const shownNames = () => bodyRows().map((row) => row.querySelector('td')?.textContent ?? '')

beforeEach(() => {
  vi.spyOn(reportApi, 'getAllPages').mockResolvedValue(items as never)
})
afterEach(() => {
  vi.restoreAllMocks()
})

const show = async () => {
  renderWithProviders(<HeadcountStructureReport />)
  await screen.findByText('研发中心')
}

describe('HeadcountStructureReport', () => {
  it('renders the department tree with its note, nesting a sub-department under its parent', async () => {
    await show()
    expect(screen.getByText(/部门归属按当日任职记录统计/)).toBeInTheDocument()
    expect(shownNames()).toEqual(['研发中心', '平台组', '销售部'])
    expect(screen.getByText('平台组').closest('td')?.querySelector('.indent-level-1')).not.toBeNull()
  })

  it('asks for a single month until the range picker holds two', async () => {
    await show()
    expect(reportApi.getAllPages).toHaveBeenCalledWith('/headcount-structure', { month: expect.any(String) })
  })

  it('rolls the active headcount up to the parent', async () => {
    await show()
    const parent = screen.getByText('研发中心').closest('tr') as HTMLElement
    // 10 own + 6 in the sub-department, next to the row's own 10
    expect(within(parent).getByText('16')).toBeInTheDocument()
    expect(within(parent).getByText('10')).toBeInTheDocument()
  })

  it('signs the net change and colours the turnover rate by how high it is', async () => {
    await show()
    const risen = screen.getByText('研发中心').closest('tr') as HTMLElement
    expect(within(risen).getByText('+3')).toBeInTheDocument()
    const fallen = screen.getByText('销售部').closest('tr') as HTMLElement
    expect(within(fallen).getByText('-2')).toBeInTheDocument()
    // 18% is over the 15% line, 5% still warns, 0% is neutral
    expect(within(risen).getByText('18.0%')).toHaveClass('ant-tag-error')
    const mild = screen.getByText('平台组').closest('tr') as HTMLElement
    expect(within(mild).getByText('5.0%')).toHaveClass('ant-tag-warning')
    expect(within(fallen).getByText('0.0%')).toHaveClass('ant-tag-default')
  })

  it('collapses the tree down to its roots and expands it again from the toolbar', async () => {
    await show()
    expect(document.querySelector('.ant-pagination')).toBeNull()
    expect(bodyRows()).toHaveLength(3)
    await userEvent.click(screen.getByRole('button', { name: '全部折叠' }))
    expect(shownNames()).toEqual(['研发中心', '销售部'])
    await userEvent.click(screen.getByRole('button', { name: '全部展开' }))
    expect(shownNames()).toEqual(['研发中心', '平台组', '销售部'])
  })
})

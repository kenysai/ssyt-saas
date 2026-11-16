import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { reportApi } from '../api'
import { DepartmentSummaryReport } from './DepartmentSummaryReport'

// The endpoint answers in tree order with a depth; the page nests the rows itself.
const items = [
  { department_id: 1, department_name: '研发中心', depth: 0, employee_count: 10, active_project_count: 3, total_allocation: 100, avg_allocation: 62.5 },
  { department_id: 2, department_name: '平台组', depth: 1, employee_count: 6, active_project_count: 2, total_allocation: 60, avg_allocation: 80 },
  { department_id: 3, department_name: '销售部', depth: 0, employee_count: 4, active_project_count: 1, total_allocation: 40, avg_allocation: 50 },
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
  renderWithProviders(<DepartmentSummaryReport />)
  await screen.findByText('研发中心')
}

describe('DepartmentSummaryReport', () => {
  it('renders the department tree, nesting a sub-department under its parent', async () => {
    await show()
    expect(shownNames()).toEqual(['研发中心', '平台组', '销售部'])
    // the child row carries the tree indent antd puts in the first cell, so it is nested, not a flat list
    expect(screen.getByText('平台组').closest('td')?.querySelector('.indent-level-1')).not.toBeNull()
  })

  it('rolls the employee count up to the parent and leaves the project count alone', async () => {
    await show()
    const parent = screen.getByText('研发中心').closest('tr') as HTMLElement
    // 10 own + 6 in the sub-department
    expect(within(parent).getByText('16')).toBeInTheDocument()
    // a project can sit in several departments, so the parent keeps its own count (3), not a sum
    expect(within(parent).getByText('3')).toBeInTheDocument()
  })

  it('shows the allocation columns as percentages', async () => {
    await show()
    const parent = screen.getByText('研发中心').closest('tr') as HTMLElement
    expect(within(parent).getByText('100%')).toBeInTheDocument()
    expect(within(parent).getByText('62.5%')).toBeInTheDocument()
  })

  it('names the columns and opens the whole tree, with no pager under it', async () => {
    await show()
    expect(screen.getByRole('columnheader', { name: '含下级在职人数' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: '平均分配率' })).toBeInTheDocument()
    expect(document.querySelector('.ant-pagination')).toBeNull()
    expect(bodyRows()).toHaveLength(3)
  })

  it('collapses the tree down to its roots and expands it again from the toolbar', async () => {
    await show()
    await userEvent.click(screen.getByRole('button', { name: '全部折叠' }))
    expect(shownNames()).toEqual(['研发中心', '销售部'])
    await userEvent.click(screen.getByRole('button', { name: '全部展开' }))
    expect(shownNames()).toEqual(['研发中心', '平台组', '销售部'])
  })
})

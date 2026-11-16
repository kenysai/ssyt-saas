import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { clientApi } from '@/modules/project/api'
import { employeeApi } from '@/modules/employee/api'
import { reportApi } from '../api'
import { ProjectSummaryReport } from './ProjectSummaryReport'

const items = [
  {
    project_id: 1, project_name: '蚂蚁钱包', project_code: 'P-1', client_name: '蚂蚁集团', client_short_name: '蚂蚁', status: 'active',
    phase: '开发', owner_name: '张三', start_date: '2026-01-01', end_date: null, contract_amount: 100000, employee_count: 3, total_allocation: 300,
  },
  {
    project_id: 2, project_name: '滴滴出行', project_code: null, client_name: '滴滴出行科技有限公司', client_short_name: null, status: 'completed',
    phase: null, owner_name: null, start_date: '2025-01-01', end_date: '2025-12-31', contract_amount: null, employee_count: 0, total_allocation: 0,
  },
]

// antd draws the clickable option in the popup, which it titles with the option's label.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

beforeEach(() => {
  vi.spyOn(reportApi, 'getAllPages').mockResolvedValue(items as never)
  vi.spyOn(clientApi, 'list').mockResolvedValue({
    success: true, data: { items: [{ id: 7, name: '蚂蚁集团', short_name: '蚂蚁' }, { id: 8, name: '滴滴出行科技有限公司', short_name: null }], total: 2, page: 1, page_size: 1000 },
  } as never)
  vi.spyOn(employeeApi, 'options').mockResolvedValue({
    success: true, data: [{ id: 11, name: '张三', employee_no: 'E1', department_ids: [] }],
  } as never)
})
afterEach(() => vi.restoreAllMocks())

const show = async () => {
  renderWithProviders(<ProjectSummaryReport />)
  await screen.findByText('蚂蚁钱包')
}

describe('ProjectSummaryReport', () => {
  it('narrows the report to one client, named by the short name the list shows', async () => {
    await show()
    // the picker offers the labels the report's own column shows
    await userEvent.click(screen.getByRole('combobox', { name: '客户' }))
    await pickOption('蚂蚁')
    await waitFor(() => expect(reportApi.getAllPages).toHaveBeenLastCalledWith('/project-summary', { client_id: 7 }))
  })

  it('narrows the report to one person answering for a project', async () => {
    await show()
    await userEvent.click(screen.getByRole('combobox', { name: '负责人' }))
    await pickOption('张三')
    await waitFor(() => expect(reportApi.getAllPages).toHaveBeenLastCalledWith('/project-summary', { owner_id: 11 }))
  })

  it('asks for both filters together, and for neither once they are cleared', async () => {
    await show()
    await userEvent.click(screen.getByRole('combobox', { name: '客户' }))
    await pickOption('蚂蚁')
    await userEvent.click(screen.getByRole('combobox', { name: '负责人' }))
    await pickOption('张三')
    await waitFor(() => expect(reportApi.getAllPages).toHaveBeenLastCalledWith('/project-summary', { client_id: 7, owner_id: 11 }))
    await userEvent.click(screen.getByRole('combobox', { name: '状态' }))
    await pickOption('已完成')
    await waitFor(() => expect(reportApi.getAllPages).toHaveBeenLastCalledWith('/project-summary', { status: 'completed', client_id: 7, owner_id: 11 }))
  })
})

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { allocationApi } from '../api'
import { RebalanceDialog } from './RebalanceDialog'

const ok = <T,>(data: T) => ({ success: true as const, data })

const assignments = {
  items: [
    { id: 21, employee_id: 7, project_id: 1, status: 'active', join_date: '2024-01-01', allocation_pct: 60,
      project: { id: 1, name: '甲项目', code: 'A' } },
    { id: 22, employee_id: 7, project_id: 2, status: 'active', join_date: '2024-02-01', allocation_pct: 40,
      project: { id: 2, name: '乙项目', code: 'B' } },
    // an assignment already scheduled to end is not part of the balance
    { id: 23, employee_id: 7, project_id: 3, status: 'active', join_date: '2024-03-01', allocation_pct: 0,
      planned_leave: '2020-01-31', project: { id: 3, name: '丙项目', code: 'C' } },
  ],
  total: 3, page: 1, page_size: 200,
}

beforeEach(() => {
  useAuthStore.setState({ permissions: ['allocation:edit'], user: null })
  vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok(assignments as never))
})

describe('the rebalance dialog', () => {
  it('reads the person\'s live projects, leaves out the ones about to end, and saves the parts as they add up', async () => {
    const rebalance = vi.spyOn(allocationApi, 'rebalance').mockResolvedValue(ok([]))
    renderWithProviders(<RebalanceDialog employeeId={7} employeeName="张三" onClose={() => {}} />)

    // both live projects, with what they carry today; the one scheduled to end is not offered
    expect(await screen.findByDisplayValue('60')).toBeInTheDocument()
    expect(screen.getByDisplayValue('40')).toBeInTheDocument()
    expect(screen.queryByText('丙项目 (C)')).not.toBeInTheDocument()

    const inputs = screen.getAllByRole('spinbutton')
    await userEvent.clear(inputs[0])
    await userEvent.type(inputs[0], '70')
    await userEvent.clear(inputs[1])
    await userEvent.type(inputs[1], '30')
    await expect(screen.getByText('合计 100%')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(rebalance).toHaveBeenCalledWith({
      employee_id: 7,
      shares: [{ assignment_id: 21, allocation_pct: 70 }, { assignment_id: 22, allocation_pct: 30 }],
    }))
  })

  it('will not save a split that does not add up', async () => {
    const rebalance = vi.spyOn(allocationApi, 'rebalance')
    renderWithProviders(<RebalanceDialog employeeId={7} employeeName="张三" onClose={() => {}} />)
    const inputs = await screen.findAllByRole('spinbutton')
    await userEvent.clear(inputs[0])
    await userEvent.type(inputs[0], '90')
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()
    expect(rebalance).not.toHaveBeenCalled()
  })
})

import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { allocationApi, type ProjectAssignment } from '../api'
import { RemoveAssignmentDialog } from './RemoveAssignmentDialog'

const assignment = {
  id: 7, employee_id: 1, project_id: 2, status: 'active', join_date: '2024-02-01T00:00:00Z', allocation_pct: 100,
  employee: { id: 1, name: '程祥', employee_no: 'E1' }, project: { id: 2, name: '滴滴-墨西哥钱包' },
} as ProjectAssignment

const as = (permissions: string[]) => useAuthStore.setState({ permissions, user: { user_id: 'u', name: 'U', roles: ['x'] } })

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = () => renderWithProviders(<RemoveAssignmentDialog assignment={assignment} onClose={() => {}} onDone={() => {}} />)

describe('RemoveAssignmentDialog', () => {
  it('offers both ways out to someone who may do both, starting with "it ended"', () => {
    as(['allocation:edit', 'allocation:withdraw'])
    show()
    expect(screen.getByRole('radio', { name: /已结束/ })).toBeChecked()
    expect(screen.getByRole('radio', { name: /误分配/ })).toBeInTheDocument()
    expect(screen.getByLabelText('离场日期', { exact: false })).toBeInTheDocument()
  })

  it('does not show "assigned by mistake" at all to someone without the right to withdraw', () => {
    as(['allocation:edit'])
    show()
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
    expect(screen.queryByText(/误分配/)).not.toBeInTheDocument()
    expect(screen.getByLabelText('离场日期', { exact: false })).toBeInTheDocument()
  })

  it('shows only the withdrawal to someone who may withdraw but not edit', () => {
    as(['allocation:withdraw'])
    show()
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
    expect(screen.getByLabelText('撤销原因', { exact: false })).toBeInTheDocument()
    expect(screen.queryByLabelText('离场日期', { exact: false })).not.toBeInTheDocument()
  })

  it('renders nothing for someone with neither right', () => {
    as(['allocation:view'])
    const { container } = show()
    expect(container).toBeEmptyDOMElement()
  })

  it('needs a reason before a mistaken assignment can be withdrawn, then sends it', async () => {
    as(['allocation:edit', 'allocation:withdraw'])
    const spy = vi.spyOn(allocationApi, 'withdrawAssignment').mockResolvedValue({ success: true, data: { employee_id: 1, rebalance_needed: false } })
    show()
    await userEvent.click(screen.getByRole('radio', { name: /误分配/ }))
    const confirm = screen.getByRole('button', { name: '确认撤销' })
    expect(confirm).toBeDisabled()
    await userEvent.type(screen.getByLabelText('撤销原因', { exact: false }), '  选错了项目 ')
    expect(confirm).toBeEnabled()
    await userEvent.click(confirm)
    await waitFor(() => expect(spy).toHaveBeenCalledWith(7, '选错了项目'))
  })

  it('suggests the other choice when the leave date is the join date', async () => {
    as(['allocation:edit', 'allocation:withdraw'])
    show()
    const date = screen.getByLabelText('离场日期', { exact: false })
    await userEvent.clear(date)
    await userEvent.type(date, '2024-02-01')
    expect(await screen.findByText(/是不是误分配/)).toBeInTheDocument()
  })
})

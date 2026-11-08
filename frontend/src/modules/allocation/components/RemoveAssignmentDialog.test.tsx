import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { projectApi, type ProjectOption } from '@/modules/project/api'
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
    // they still choose between "it ended" and "moved to another project"
    expect(screen.getAllByRole('radio')).toHaveLength(2)
    expect(screen.queryByRole('radio', { name: /误分配/ })).not.toBeInTheDocument()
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

  describe('moving to another project', () => {
    const option = (id: number, name: string, status = 'active'): ProjectOption => ({ id, name, status, client_id: 1, client_name: 'C' })
    const mockProjects = () =>
      vi.spyOn(projectApi, 'options').mockResolvedValue({
        success: true,
        data: [
          option(2, '滴滴-墨西哥钱包'), option(3, '钱包科技-墨西哥站-ISV项目'), option(4, '已做完的项目', 'completed'),
          option(5, '取消的项目', 'cancelled'), option(6, '暂停的项目', 'on_hold'),
        ],
      })
    const openTransfer = async () => {
      as(['allocation:edit'])
      mockProjects()
      show()
      await userEvent.click(screen.getByRole('radio', { name: /转到其他项目/ }))
    }
    const setDate = async (value: string) => {
      const date = screen.getByLabelText('生效日期', { exact: false })
      await userEvent.clear(date)
      await userEvent.type(date, value)
    }
    const pick = async (name: string) => {
      await userEvent.click(screen.getByLabelText('转入项目', { exact: false }))
      // antd's list of choices is the visible rows; its role="option" nodes are a hidden copy for screen readers
      await userEvent.click(await screen.findByText(name, { selector: '.ant-select-item-option-content' }))
    }

    it('offers only projects that can take someone: not the current one, not finished or cancelled ones', async () => {
      await openTransfer()
      await userEvent.click(screen.getByLabelText('转入项目', { exact: false }))
      const offered = () => Array.from(document.querySelectorAll('.ant-select-item-option-content')).map((o) => o.textContent)
      await waitFor(() => expect(offered()).toEqual(['钱包科技-墨西哥站-ISV项目', '暂停的项目']))
    })

    it('needs a target and a valid share before it can be confirmed, and says which day the old project ends', async () => {
      await openTransfer()
      const confirm = screen.getByRole('button', { name: '确认转移' })
      expect(confirm).toBeDisabled()
      await setDate('2024-03-01')
      expect(screen.getByText(/原项目的最后一天是 2024-02-29/)).toBeInTheDocument()
      await pick('钱包科技-墨西哥站-ISV项目')
      expect(confirm).toBeEnabled()

      const pct = screen.getByLabelText('转移占比', { exact: false })
      for (const bad of ['0', '101', '']) {
        await userEvent.clear(pct)
        if (bad) await userEvent.type(pct, bad)
        expect(confirm).toBeDisabled()
      }
    })

    it('sends the whole share when nothing is changed', async () => {
      const spy = vi.spyOn(allocationApi, 'transferAssignment').mockResolvedValue({ success: true, data: {} as never })
      await openTransfer()
      await setDate('2024-03-01')
      await pick('钱包科技-墨西哥站-ISV项目')
      await userEvent.click(screen.getByRole('button', { name: '确认转移' }))
      await waitFor(() => expect(spy).toHaveBeenCalledWith(7, { target_project_id: 3, effective_date: '2024-03-01', allocation_pct: undefined, role: undefined }))
    })

    it('moves only part of the share and says what stays behind', async () => {
      const spy = vi.spyOn(allocationApi, 'transferAssignment').mockResolvedValue({ success: true, data: {} as never })
      await openTransfer()
      await setDate('2024-03-01')
      await pick('暂停的项目')
      const pct = screen.getByLabelText('转移占比', { exact: false })
      await userEvent.clear(pct)
      await userEvent.type(pct, '40')
      expect(screen.getByText(/原项目从生效日期起保留 60%/)).toBeInTheDocument()
      await userEvent.type(screen.getByLabelText('新项目的角色', { exact: false }), ' 测试 ')
      await userEvent.click(screen.getByRole('button', { name: '确认转移' }))
      await waitFor(() => expect(spy).toHaveBeenCalledWith(7, { target_project_id: 6, effective_date: '2024-03-01', allocation_pct: 40, role: '测试' }))
    })
  })
})

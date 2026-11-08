import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { allocationApi, type AssignmentChangeLog, type AssignmentChangeLogPage } from '../api'
import { AllocationChangeLogPage } from './AllocationChangeLogPage'

const row = (over: Partial<AssignmentChangeLog>): AssignmentChangeLog => ({
  id: 1, occurred_at: '2026-03-01T02:00:00Z', action: 'join', employee_id: 1, employee_name: '张三', employee_no: 'E001',
  project_id: 5, project_name: 'A', to_project_id: null, to_project_name: null, assignment_id: 9, related_assignment_ids: [],
  batch_id: null, effective_date: '2026-03-01', before: null, after: { allocation_pct: 40 }, remark: null, operator_id: 'u1', operator_name: '李四', source: 'live',
  ...over,
})
const pageOf = (items: AssignmentChangeLog[], total = items.length): { success: true; data: AssignmentChangeLogPage } => ({
  success: true, data: { items, total, page: 1, page_size: 20 },
})
const as = (permissions: string[]) => useAuthStore.setState({ permissions, user: { user_id: 'u', name: 'U', roles: ['x'] } })

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = () => renderWithProviders(<AllocationChangeLogPage />)

describe('AllocationChangeLogPage', () => {
  it('lists the changes as sentences with who did them and when', async () => {
    as(['allocation:view'])
    vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([
      row({ id: 2, action: 'transfer', to_project_name: 'B', after: { move_pct: 40, keep_pct: 60 } }),
      row({ id: 1, remark: '首次加入' }),
    ]))
    show()
    expect(await screen.findByText('张三 从 A 转到 B，占比 40%，自 2026-03-01（A 保留 60%）')).toBeInTheDocument()
    expect(screen.getByText('张三 加入 A，占比 40%，自 2026-03-01')).toBeInTheDocument()
    expect(screen.getByText('A → B')).toBeInTheDocument()
    expect(screen.getByText('首次加入')).toBeInTheDocument()
    expect(screen.getAllByText('李四')).toHaveLength(2)
  })

  it('marks rows rebuilt from older data, and an operator nobody knows', async () => {
    as(['allocation:view'])
    vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([row({ source: 'backfill', operator_id: null, operator_name: null })]))
    show()
    expect(await screen.findByText('历史补录')).toBeInTheDocument()
    expect(screen.getByText('未知（历史数据）')).toBeInTheDocument()
  })

  it('says so when nothing matches', async () => {
    as(['allocation:view'])
    vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([]))
    show()
    expect(await screen.findByText('没有符合条件的变更记录')).toBeInTheDocument()
  })

  it('when the server fails it says so with a retry that works, and shows no rows or empty message', async () => {
    as(['allocation:view'])
    const spy = vi.spyOn(allocationApi, 'listChanges').mockRejectedValueOnce(new Error('boom')).mockResolvedValue(pageOf([row({})]))
    show()
    expect(await screen.findByText('加载变更记录失败，请稍后重试')).toBeInTheDocument()
    expect(screen.queryByText('没有符合条件的变更记录')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('张三 加入 A，占比 40%，自 2026-03-01')).toBeInTheDocument()
    expect(screen.queryByText('加载变更记录失败，请稍后重试')).not.toBeInTheDocument()
    expect(spy).toHaveBeenCalledTimes(2)
  })

  it('hides rows it already had when a later load fails, rather than showing stale data next to the error', async () => {
    as(['allocation:view'])
    vi.spyOn(allocationApi, 'listChanges').mockResolvedValueOnce(pageOf([row({})])).mockRejectedValue(new Error('boom'))
    show()
    await screen.findByText('张三 加入 A，占比 40%，自 2026-03-01')
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    expect(await screen.findByText('加载变更记录失败，请稍后重试')).toBeInTheDocument()
    expect(screen.queryByText('张三 加入 A，占比 40%，自 2026-03-01')).not.toBeInTheDocument()
  })

  it('a response of the wrong shape does not crash the page', async () => {
    as(['allocation:view'])
    vi.spyOn(allocationApi, 'listChanges').mockResolvedValue({ success: false, data: null } as never)
    show()
    expect(await screen.findByText('没有符合条件的变更记录')).toBeInTheDocument()
  })

  it('asks for the first page, newest first, with no filter', async () => {
    as(['allocation:view'])
    const spy = vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([]))
    show()
    await waitFor(() => expect(spy).toHaveBeenCalled())
    expect(spy).toHaveBeenLastCalledWith({
      project: '', employee: '', operator: '', action: [], start_date: '', end_date: '', has_remark: false, order: 'desc', page: 1, page_size: 20,
    })
  })

  it('passes the text filters trimmed', async () => {
    as(['allocation:view'])
    const spy = vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([]))
    show()
    await userEvent.type(screen.getByLabelText('项目名称'), ' 滴滴 ')
    await userEvent.type(screen.getByLabelText('姓名或工号'), '张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await userEvent.type(screen.getByLabelText('操作人'), '李四')
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ project: '滴滴', employee: '张三', operator: '李四' })))
  })

  it('sends one request once the user stops typing, not one per keystroke', async () => {
    as(['allocation:view'])
    const spy = vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([]))
    show()
    await userEvent.type(screen.getByLabelText('项目名称'), 'abcdefgh')
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ project: 'abcdefgh' })))
    expect(spy.mock.calls.length).toBeLessThanOrEqual(3) // the first load, and at most one more on the way
  })

  it('goes back to the first page when a filter changes', async () => {
    as(['allocation:view'])
    const spy = vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([row({})], 145))
    show()
    await screen.findByText('张三 加入 A，占比 40%，自 2026-03-01')
    await userEvent.click(screen.getByRole('button', { name: '下一页' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 })))
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await userEvent.click(screen.getByRole('switch', { name: '仅有备注' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, has_remark: true })))
  })

  it('passes the change types, the date range and "only with remarks"', async () => {
    as(['allocation:view'])
    const spy = vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([]))
    show()
    await userEvent.click(screen.getByRole('combobox', { name: '变更类型' }))
    // antd's select: the item that takes the click carries its text; the role="option" copies ignore clicks
    await userEvent.click(await screen.findByText('转项目', { selector: '.ant-select-item-option-content' }))
    await userEvent.click(screen.getByText('撤销', { selector: '.ant-select-item-option-content' }))
    await userEvent.keyboard('{Escape}')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await userEvent.type(screen.getByLabelText('开始日期'), '2026-03-01')
    await userEvent.type(screen.getByLabelText('结束日期'), '2026-03-31')
    await userEvent.click(screen.getByRole('switch', { name: '仅有备注' }))
    await waitFor(() =>
      expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ action: ['transfer', 'withdraw'], start_date: '2026-03-01', end_date: '2026-03-31', has_remark: true })),
    )
  })

  it('does not ask the server for an end date before the start date, and says what is wrong', async () => {
    as(['allocation:view'])
    const spy = vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([row({})]))
    show()
    await screen.findByText('张三 加入 A，占比 40%，自 2026-03-01')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await userEvent.type(screen.getByLabelText('开始日期'), '2026-03-31')
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ start_date: '2026-03-31' })))
    const calls = spy.mock.calls.length
    await userEvent.type(screen.getByLabelText('结束日期'), '2026-03-01')
    expect(await screen.findByText('结束日期不能早于开始日期')).toBeInTheDocument()
    expect(spy.mock.calls.length).toBe(calls)
    expect(screen.queryByText('张三 加入 A，占比 40%，自 2026-03-01')).not.toBeInTheDocument()
  })

  describe('adding remarks', () => {
    it('offers no way to add one without allocation:edit', async () => {
      as(['allocation:view'])
      vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([row({})]))
      show()
      await screen.findByText('张三 加入 A，占比 40%，自 2026-03-01')
      expect(screen.queryByRole('button', { name: '添加备注' })).not.toBeInTheDocument()
      expect(screen.getByRole('button', { name: '刷新' })).toBeInTheDocument()
    })

    it('offers it on the page and on every row with allocation:edit', async () => {
      as(['allocation:view', 'allocation:edit'])
      vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([row({ id: 1 }), row({ id: 2 })]))
      show()
      await screen.findAllByText('张三 加入 A，占比 40%，自 2026-03-01')
      expect(screen.getAllByRole('button', { name: '添加备注' })).toHaveLength(3)
    })

    it('opens the dialog already tied to the row\'s person and project', async () => {
      as(['allocation:view', 'allocation:edit'])
      vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(pageOf([row({})]))
      show()
      await screen.findByText('张三 加入 A，占比 40%，自 2026-03-01')
      await userEvent.click(screen.getAllByRole('button', { name: '添加备注' })[1])
      expect(await screen.findByLabelText('员工')).toHaveValue('张三 (E001)')
      expect(screen.getByLabelText('项目（选填）')).toHaveValue('A')
    })
  })
})

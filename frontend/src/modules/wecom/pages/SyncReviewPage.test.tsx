import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { employeeApi } from '@/modules/employee/api'
import { wecomApi, type PendingChange, type PendingChangeListResponse, type SyncRecord } from '../api'
import { SyncPanel } from './SyncReviewPage'

const ok = <T,>(data: T) => ({ success: true as const, data })

const conflict: PendingChange = {
  id: 11, sync_record_id: 1, entity_type: 'employee', wecom_id: 'AnWenMing', local_entity_id: 1,
  change_type: 'conflict', status: 'pending', created_at: '',
  diff_fields: ['main_department_id', 'wecom_status', 'department'],
  proposed_data: { name: '安文明', main_department: 14, status: 1, department: [2, 3] },
  current_data: { name: '安文明', main_department_id: 0, wecom_status: 0, department: [5], department_names: ['研发中心 / 研发组'] },
}
const create: PendingChange = {
  id: 12, sync_record_id: 1, entity_type: 'employee', wecom_id: 'ZhaoXuan',
  change_type: 'create', status: 'pending', created_at: '',
  diff_fields: [],
  proposed_data: { name: '赵旋', main_department: 122, department: [122] },
}

const list: PendingChangeListResponse = {
  items: [conflict, create], total: 2, page: 1, page_size: 20,
  department_names: { '14': '公司 / 研发', '122': '(企业微信部门 122)' },
  local_department_names: { '5': '研发中心 / 研发组' },
  local_employee_names: { '1': '安文明 (SS10258)' },
  wx_department_map: { '2': '平台部', '14': '研发部' },
}

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1800)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1800)
  useAuthStore.setState({ permissions: ['wecom:sync-employees'], user: null })
  vi.spyOn(wecomApi.sync, 'listPending').mockResolvedValue(ok(list))
  vi.spyOn(wecomApi.sync, 'listRecords').mockResolvedValue(ok([]))
  vi.spyOn(wecomApi.sync, 'status').mockResolvedValue(ok({ linked_departments: 3, linked_employees: 3 }))
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const rowOf = async (text: string) => (await screen.findByText(text)).closest('tr') as HTMLElement

describe('wecom sync review', () => {
  it('names both sides of the main department and the WeCom status', async () => {
    renderWithProviders(<SyncPanel entityType="employee" />)
    const row = await rowOf('安文明 (SS10258)')
    // both sides are readable: the local column is unset, the WeCom side is mapped to a local department
    expect(within(row).getByTitle('主部门: 未设置 → 研发部 (#14)')).toBeInTheDocument()
    expect(within(row).getByTitle('wecom_status: 未知 → 已激活')).toBeInTheDocument()
  })

  it('shows the department change with names, and marks the departments nobody mapped', async () => {
    renderWithProviders(<SyncPanel entityType="employee" />)
    const row = await rowOf('安文明 (SS10258)')
    expect(within(row).getByTitle('所属部门: 研发中心 / 研发组 → 平台部 (#2)、未映射 (#3)')).toBeInTheDocument()
  })

  it('summarises a new member with the WeCom department names it has', async () => {
    renderWithProviders(<SyncPanel entityType="employee" />)
    const row = await rowOf('赵旋')
    expect(within(row).getByTitle(/主部门: \(企业微信部门 122\) \(#122\)/)).toBeInTheDocument()
  })

  it('turns a new member into a review of an existing employee the reviewer picks', async () => {
    vi.spyOn(employeeApi, 'options').mockResolvedValue(ok([
      { id: 7, name: '赵轩', employee_no: 'SS10700', status: 'active', position: '', department_ids: [], department_name: '研发', district_code: null },
    ]))
    const link = vi.spyOn(wecomApi.sync, 'linkPending').mockResolvedValue(ok({ ...create, change_type: 'conflict', local_entity_id: 7 }))
    renderWithProviders(<SyncPanel entityType="employee" />)

    const row = await rowOf('赵旋')
    await userEvent.click(within(row).getByRole('button', { name: '关联' }))
    const dialog = await screen.findByRole('dialog', { name: '关联到已有员工' })
    await userEvent.click(within(dialog).getByRole('combobox', { name: '搜索姓名或工号' }))
    await userEvent.click(await screen.findByTitle('赵轩（SS10700） · 研发'))
    await userEvent.click(within(dialog).getByRole('button', { name: '关联' }))

    await waitFor(() => expect(link).toHaveBeenCalledWith(12, 7))
  })

  it('says how many staged changes the batch could not apply, instead of a clean success', async () => {
    vi.spyOn(wecomApi.sync, 'approveAllNew').mockResolvedValue(ok({
      synced_record_id: 1,
      applied: 1,
      skipped: [{
        id: 12, entity_type: 'employee', wecom_id: 'ZhaoXuan', name: '赵旋',
        reason: 'no company is marked as the WeCom source',
      }],
    }) as never)
    renderWithProviders(<SyncPanel entityType="employee" />)

    await userEvent.click(await screen.findByRole('button', { name: '一键批准新增' }))
    expect(await screen.findByText(/1 条未能处理、仍留在列表里/)).toBeInTheDocument()
  })

  it('offers the link only for a new employee, not for a conflict or a removal', async () => {
    renderWithProviders(<SyncPanel entityType="employee" />)
    const conflictRow = await rowOf('安文明 (SS10258)')
    expect(within(conflictRow).queryByRole('button', { name: '关联' })).not.toBeInTheDocument()
    expect(within(conflictRow).getByRole('button', { name: '通过' })).toBeInTheDocument()
  })
})

describe('wecom sync progress', () => {
  const record = (over: Partial<SyncRecord>) => ok<SyncRecord>({
    id: 7, sync_type: 'department', status: 'running',
    total_count: 0, success_count: 0, fail_count: 0, started_at: '', triggered_by: '', ...over,
  })

  it('answers at once, then reads the run it started until it finishes', async () => {
    useAuthStore.setState({ permissions: ['wecom:sync-departments'], user: null })
    vi.spyOn(wecomApi.sync, 'listPending').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 20,
      department_names: {}, local_department_names: {}, local_employee_names: {}, wx_department_map: {} }))
    vi.spyOn(wecomApi.sync, 'departments').mockResolvedValue(record({}))
    vi.spyOn(wecomApi.sync, 'getRecord')
      .mockResolvedValueOnce(record({}))
      .mockResolvedValueOnce(record({ total_count: 4, success_count: 2 }))
      .mockResolvedValue(record({ status: 'completed', total_count: 4, success_count: 3, fail_count: 1 }))

    renderWithProviders(<SyncPanel entityType="department" />)
    await userEvent.click(await screen.findByRole('button', { name: '同步部门' }))

    // the run has no total yet: say what it is doing instead of drawing a bar that knows nothing
    expect(await screen.findByText('正在读取企业微信通讯录…')).toBeInTheDocument()
    // once the totals arrive, the bar counts departments compared
    expect(await screen.findByText('已比对 2 / 4 个部门（失败 0）', {}, { timeout: 4000 })).toBeInTheDocument()
    // finished: the panel goes away and the page says what the run staged
    await waitFor(() => expect(screen.queryByTestId('wecom-sync-progress')).toBeNull(), { timeout: 6000 })
    expect(await screen.findByText('同步完成：3 条待审，1 条失败')).toBeInTheDocument()
  })
})

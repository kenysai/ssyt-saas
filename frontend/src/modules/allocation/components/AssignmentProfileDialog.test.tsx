import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { certificationApi } from '@/modules/employee/api'
import { allocationApi, type AssignmentChangeLog, type ProjectAssignment } from '../api'
import { AssignmentProfileDialog } from './AssignmentProfileDialog'

const ok = <T,>(data: T) => ({ success: true as const, data })

const assignment = {
  id: 11,
  employee_id: 1,
  project_id: 2,
  status: 'active',
  join_date: '2026-01-01',
  allocation_pct: 50,
  notes: '批量分配 2026-10-12：按部门关联的项目',
  created_at: '2026-01-01',
  updated_at: '2026-01-01',
  employee: { id: 1, name: '张三', employee_no: 'E001' },
} as ProjectAssignment

const change = {
  id: 1,
  occurred_at: '2026-10-12T10:00:00Z',
  action: 'join',
  employee_id: 1,
  employee_name: '张三',
  employee_no: 'E001',
  project_id: 2,
  project_name: '进行中项目',
  to_project_id: null,
  to_project_name: null,
  assignment_id: 11,
  related_assignment_ids: [],
  batch_id: null,
  effective_date: '2026-10-12',
  before: null,
  after: { allocation_pct: 50, role: '开发' },
  remark: '批量分配导入',
  operator_id: null,
  operator_name: '王主管',
  source: 'backfill',
} as AssignmentChangeLog

const render = () =>
  renderWithProviders(
    <AssignmentProfileDialog
      assignment={assignment}
      projectName="进行中项目"
      employeeName="张三"
      employeeNo="E001"
      initialTab={2}
      onClose={() => {}}
    />,
  )

describe('AssignmentProfileDialog: audit log', () => {
  afterEach(() => useAuthStore.setState({ permissions: [], user: null }))
  it('shows this assignment change history and the allocation note in the audit tab', async () => {
    vi.spyOn(allocationApi, 'listTrackingNotes').mockResolvedValue(ok([]))
    vi.spyOn(certificationApi, 'getAllByEmployee').mockResolvedValue(ok({ project_certifications: [], client_certifications: [] }))
    const listChanges = vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(
      ok({ items: [change], total: 1, page: 1, page_size: 100 }),
    )

    render()

    expect(await screen.findByText('审计记录 (1)')).toBeInTheDocument()
    await userEvent.hover(within(screen.getByRole('tab', { name: '审计记录 (1)' })).getByTestId('tab-hint'))
    expect(await screen.findByText('加入、调整、移出、批量分配等系统操作记录')).toBeInTheDocument()
    expect(await screen.findByText('王主管', { exact: false })).toBeInTheDocument()
    expect(screen.getByText('加入')).toBeInTheDocument()
    expect(screen.getByText('历史数据补录')).toBeInTheDocument()
    expect(screen.getByText('批量分配 2026-10-12：按部门关联的项目')).toBeInTheDocument()
    expect(screen.getByText('批量分配导入', { exact: false })).toBeInTheDocument()
    expect(listChanges).toHaveBeenCalledWith({ employee_id: 1, project_id: 2, page_size: 100 })
  })

  it('puts the tracking guidance on the tab hint instead of the input', async () => {
    vi.spyOn(allocationApi, 'listTrackingNotes').mockResolvedValue(ok([]))
    vi.spyOn(certificationApi, 'getAllByEmployee').mockResolvedValue(ok({ project_certifications: [], client_certifications: [] }))
    vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }))

    render()
    useAuthStore.setState({ permissions: ['allocation:edit'], user: null })
    await userEvent.click(screen.getByRole('tab', { name: '跟进记录 (0)' }))
    const content = screen.getByLabelText('跟进内容')
    expect(content).not.toHaveAttribute('placeholder')

    await userEvent.hover(within(screen.getByRole('tab', { name: '跟进记录 (0)' })).getByTestId('tab-hint'))
    // antd's tooltip fades in (opacity 0 on its first frame), so its visibility is awaited, not asserted at once
    await waitFor(() => expect(screen.getByRole('tooltip')).toBeVisible())
    expect(screen.getByRole('tooltip')).toHaveTextContent(
      '记录答辩定级、计费调整、调岗计划、四同赋能或日常跟进事项（支持随时修改或删除）',
    )
  })

  it('says so when there is no audit row', async () => {
    vi.spyOn(allocationApi, 'listTrackingNotes').mockResolvedValue(ok([]))
    vi.spyOn(certificationApi, 'getAllByEmployee').mockResolvedValue(ok({ project_certifications: [], client_certifications: [] }))
    vi.spyOn(allocationApi, 'listChanges').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }))

    render()
    await userEvent.click(screen.getByRole('tab', { name: '审计记录 (0)' }))
    expect(await screen.findByText('暂无审计记录')).toBeInTheDocument()
  })
})

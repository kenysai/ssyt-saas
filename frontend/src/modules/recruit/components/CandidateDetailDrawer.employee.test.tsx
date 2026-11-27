import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useLocation } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, candidateEmployeeApi, interviewApi, type CandidateDetail, type EmployeeLinkInfo } from '../api'
import { CandidateDetailDrawer } from './CandidateDetailDrawer'

const ok = <T,>(data: T) => ({ success: true, data }) as never

const detail = (status: string): CandidateDetail => ({
  id: 4, name: '张三', phone: '13800000000', current_status: status, candidate_scope: 'pipeline', base_city: '无锡', analysis_status: 'none', ai_match_score: 0,
  analysis_started_at: null, analysis_error: null, resume_file_name: null, has_resume_file: false, resume_text: '',
  ai_parsed_info: {}, ai_mandatory_check: {}, work_experience: [], project_experience: [], education: {}, stability_qa: [],
  project_team_stability_template: [], created_at: '2026-10-01T08:00:00Z',
}) as unknown as CandidateDetail

const link = (over: Partial<EmployeeLinkInfo> = {}): EmployeeLinkInfo => ({ linked: false, employee: null, stale: false, eligible: true, reason: null, ...over })

function Where() {
  const l = useLocation()
  return <div data-testid="where">{l.pathname + l.search}</div>
}

const show = (status: string, info: EmployeeLinkInfo) => {
  vi.spyOn(candidateApi, 'get').mockResolvedValue(ok(detail(status)))
  const linkCall = vi.spyOn(candidateEmployeeApi, 'link').mockResolvedValue(ok(info))
  renderWithProviders(<><CandidateDetailDrawer candidateId={4} onClose={() => {}} /><Where /></>)
  return linkCall
}

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view', 'recruit:edit', 'employee:create'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'timeline').mockResolvedValue(ok([]))
  vi.spyOn(interviewApi, 'list').mockResolvedValue(ok([]))
})
afterEach(() => { vi.restoreAllMocks(); useAuthStore.setState({ user: null, permissions: [] }) })

describe('CandidateDetailDrawer: the employee record', () => {
  it('offers to create the record of a candidate that can have one, and opens the employee form for them', async () => {
    show('待入职', link())
    await userEvent.click(await screen.findByRole('button', { name: '创建员工档案' }))
    expect(screen.getByTestId('where')).toHaveTextContent('/employees?from_candidate=4')
  })

  it('offers it again when the linked employee was deleted since', async () => {
    show('已入职', link({ stale: true }))
    expect(await screen.findByRole('button', { name: '创建员工档案' })).toBeInTheDocument()
  })

  it('has no button without the permission to create employees, or for a candidate that cannot have a record', async () => {
    useAuthStore.setState({ permissions: ['recruit:view', 'recruit:edit'], user: { user_id: 'u', name: 'u', roles: [] } })
    const call = show('待入职', link())
    await waitFor(() => expect(call).toHaveBeenCalled())
    expect(screen.queryByRole('button', { name: '创建员工档案' })).not.toBeInTheDocument()
  })

  it('does not even ask for a candidate that is not waiting to onboard, and shows no button', async () => {
    const call = show('面试中', link({ eligible: false, reason: 'RECRUIT_EMPLOYEE_STATUS_NOT_ELIGIBLE' }))
    await screen.findByText('张三')
    expect(call).not.toHaveBeenCalled()
    expect(screen.queryByRole('button', { name: '创建员工档案' })).not.toBeInTheDocument()
  })

  it('shows no button when the record is not possible (no accepted offer)', async () => {
    const call = show('待入职', link({ eligible: false, reason: 'RECRUIT_EMPLOYEE_NO_ACCEPTED_OFFER' }))
    await waitFor(() => expect(call).toHaveBeenCalled())
    expect(screen.queryByRole('button', { name: '创建员工档案' })).not.toBeInTheDocument()
  })

  it('shows the employee number once linked, which opens the employee, and no create button', async () => {
    show('已入职', link({ linked: true, eligible: false, reason: 'RECRUIT_EMPLOYEE_ALREADY_LINKED', employee: { id: 12, employee_no: 'BD0012', name: '张三', status: 'active' } }))
    await userEvent.click(await screen.findByText('员工档案 BD0012'))
    expect(screen.getByTestId('where')).toHaveTextContent('/employees?view=12')
    expect(screen.queryByRole('button', { name: '创建员工档案' })).not.toBeInTheDocument()
  })

  it('says only that a record exists when the employee is outside the data scope', async () => {
    show('已入职', link({ linked: true, eligible: false, employee: null }))
    expect(await screen.findByText('已建档')).toBeInTheDocument()
  })

  it('unlinks after asking, and refreshes', async () => {
    show('已入职', link({ linked: true, eligible: false, employee: { id: 12, employee_no: 'BD0012', name: '张三', status: 'active' } }))
    const unlink = vi.spyOn(candidateEmployeeApi, 'unlink').mockResolvedValue(ok({ linked: false }))
    await screen.findByText('员工档案 BD0012')
    await userEvent.click(screen.getByLabelText('取消关联'))
    expect(unlink).not.toHaveBeenCalled()
    // antd's modal does not hide the drawer behind it, and the chip keeps a "取消关联" button of its own: ask inside
    // the dialog, as the conventions say
    const dialog = await screen.findByRole('dialog', { name: '取消关联员工档案' })
    await userEvent.click(within(dialog).getByRole('button', { name: '取消关联' }))
    await waitFor(() => expect(unlink).toHaveBeenCalledWith(4))
  })
})

describe('CandidateDetailDrawer: 已入职 needs the employee record', () => {
  it('cannot be moved to 已入职 before the record exists', async () => {
    const move = vi.spyOn(candidateApi, 'changeStatus')
    show('待入职', link())
    const btn = await screen.findByRole('button', { name: '已入职' })
    expect(btn).toBeDisabled()
    await userEvent.click(btn)
    expect(move).not.toHaveBeenCalled()
  })

  it('is moved to 已入职 once the record exists, asking first', async () => {
    const move = vi.spyOn(candidateApi, 'changeStatus').mockResolvedValue(ok(detail('已入职')))
    const linkCall = show('待入职', link({ linked: true, eligible: false, employee: { id: 12, employee_no: 'BD0012', name: '张三', status: 'active' } }))
    await waitFor(() => expect(linkCall).toHaveBeenCalled())
    const btn = await screen.findByRole('button', { name: '已入职' })
    await waitFor(() => expect(btn).toBeEnabled()) // enabled once the employee link has been read
    await userEvent.click(btn)
    await userEvent.click(await screen.findByRole('button', { name: '确认更改' }))
    await waitFor(() => expect(move).toHaveBeenCalledWith(4, expect.objectContaining({ status: '已入职' })))
  })
})

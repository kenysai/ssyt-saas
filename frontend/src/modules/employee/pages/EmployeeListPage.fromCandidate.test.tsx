import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { companyApi, type Company } from '@/modules/company/api'
import { departmentApi } from '@/modules/organization/api'
import { positionConfigApi } from '@/modules/position_config/api'
import { projectApi } from '@/modules/project/api'
import { techStackConfigApi } from '@/modules/tech_stack_config/api'
import { workplaceApi } from '@/modules/workplace/api'
import { candidateEmployeeApi, type DuplicateMatch, type EmployeeDraft } from '@/modules/recruit/api'
import { districtApi } from '@/modules/district/api'
import { employeeApi, type Employee } from '../api'
import { EmployeeListPage } from './EmployeeListPage'

const ok = <T,>(data: T) => ({ success: true as const, data })
const companies = [{ id: 1, name: '我司', is_wecom_synced: true }] as Company[]
const wang = { id: 3, name: '王五', employee_no: 'E3', base_level: 'senior', status: 'active', company_id: 1, company: { id: 1, name: '我司' }, departments: [] } as unknown as Employee

const draftOf = (over: Partial<EmployeeDraft> = {}): EmployeeDraft => ({
  draft: { name: '王小明', phone: '13800000001', email: 'wxm@example.com', position: '后端工程师', company_id: 1, base_city: '上海', hire_date: '2026-11-01' },
  salary: { value: 18000, frequency: 'monthly', effective_date: '2026-11-01' },
  dropped: [], matches: [], offer_id: 88, candidate_status: '待入职', default_mark_onboarded: true, ...over,
})
const blocking: DuplicateMatch = { visible: true, employee_id: 12, employee_no: 'BD0012', name: '李雷', status: 'active', reasons: ['phone'], block: true }
const confirming: DuplicateMatch = { visible: true, employee_id: 13, employee_no: 'BD0013', name: '韩梅梅', status: 'active', reasons: ['name_company'], block: false }

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['employee:view', 'employee:create', 'employee:view-sensitive', 'employee:view-salary'], user: null })
  vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [wang], total: 1, page: 1, pageSize: 20 }))
  vi.spyOn(districtApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(employeeApi, 'get').mockResolvedValue(ok(wang))
  vi.spyOn(companyApi, 'list').mockResolvedValue(ok(companies))
  vi.spyOn(workplaceApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)
  vi.spyOn(positionConfigApi, 'getActive').mockResolvedValue(ok([{ name: '后端工程师' }]) as never)
  vi.spyOn(techStackConfigApi, 'listActive').mockResolvedValue(ok([]) as never)
  vi.spyOn(projectApi, 'options').mockResolvedValue(ok([]) as never)
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const showFromCandidate = async (draft: EmployeeDraft) => {
  vi.spyOn(candidateEmployeeApi, 'draft').mockResolvedValue(ok(draft))
  renderWithProviders(<EmployeeListPage />, { route: '/employees?from_candidate=7' })
  return screen.findByRole('dialog')
}
const submit = (dialog: HTMLElement) => within(dialog).getByRole('button', { name: '创建' })

describe('EmployeeListPage opened from a candidate', () => {
  it('opens the add form filled from the draft, and saves through the candidate, not through the employee endpoint', async () => {
    const dialog = await showFromCandidate(draftOf())
    expect(within(dialog).getByText(/根据候选人「王小明」的已接受 Offer 预填/)).toBeInTheDocument()
    await waitFor(() => expect(within(dialog).getByLabelText(/^姓名/)).toHaveValue('王小明'))
    expect(within(dialog).getByLabelText(/^手机/)).toHaveValue('13800000001')
    expect(within(dialog).getByLabelText(/^入职日期/)).toHaveValue('2026-11-01')
    // the date has come: marking the candidate is on by default, the pay is not
    expect(within(dialog).getByRole('checkbox', { name: '同时标记候选人为已入职' })).toBeChecked()
    expect(within(dialog).getByRole('checkbox', { name: /写入 HR 资料/ })).not.toBeChecked()

    const create = vi.spyOn(candidateEmployeeApi, 'create').mockResolvedValue(ok({ employee: { ...wang, employee_no: 'BD0100' }, candidate_status: '已入职', linked: true }))
    const plain = vi.spyOn(employeeApi, 'create')
    await userEvent.click(within(dialog).getByRole('checkbox', { name: /写入 HR 资料/ }))
    await userEvent.click(submit(dialog))
    await waitFor(() => expect(create).toHaveBeenCalledWith(7, expect.objectContaining({
      name: '王小明', phone: '13800000001', email: 'wxm@example.com', position: '后端工程师', company_id: 1, base_city: '上海', hire_date: '2026-11-01',
      confirm_duplicates: false, mark_onboarded: true, write_salary: true,
    })))
    expect(plain).not.toHaveBeenCalled()
  })

  it('does not offer the pay without the permission', async () => {
    useAuthStore.setState({ permissions: ['employee:view', 'employee:create'], user: null })
    const dialog = await showFromCandidate(draftOf({ salary: null }))
    expect(within(dialog).queryByRole('checkbox', { name: /写入 HR 资料/ })).not.toBeInTheDocument()
    expect(within(dialog).getByText(/请由有「查看薪资」权限的人在员工详情里录入/)).toBeInTheDocument()
  })

  it('cannot be saved while an employee with the same phone exists; the way out is to link to that employee', async () => {
    const dialog = await showFromCandidate(draftOf({ matches: [blocking] }))
    expect(submit(dialog)).toBeDisabled()
    const join = vi.spyOn(candidateEmployeeApi, 'join').mockResolvedValue(ok({ employee: { id: 12, employee_no: 'BD0012', name: '李雷', status: 'active' }, candidate_status: '已入职', linked: true }))
    await userEvent.click(within(dialog).getByRole('button', { name: '关联到该员工' }))
    await waitFor(() => expect(join).toHaveBeenCalledWith(7, { employee_id: 12, mark_onboarded: true }))
  })

  it('needs the "not the same person" confirmation for a possible match, and sends it', async () => {
    const dialog = await showFromCandidate(draftOf({ matches: [confirming], default_mark_onboarded: false }))
    expect(submit(dialog)).toBeDisabled()
    const create = vi.spyOn(candidateEmployeeApi, 'create').mockResolvedValue(ok({ employee: wang, candidate_status: '待入职', linked: true }))
    await userEvent.click(within(dialog).getByRole('checkbox', { name: '我确认这不是同一个人' }))
    expect(submit(dialog)).toBeEnabled()
    await userEvent.click(submit(dialog))
    await waitFor(() => expect(create).toHaveBeenCalledWith(7, expect.objectContaining({ confirm_duplicates: true, mark_onboarded: false })))
  })

  it('shows what the server found when it answers 409 for a duplicate that appeared meanwhile', async () => {
    const dialog = await showFromCandidate(draftOf())
    const err = { response: { data: { error: { code: 'RECRUIT_EMPLOYEE_DUPLICATE', message: 'x', details: { matches: [blocking] } } } } }
    vi.spyOn(candidateEmployeeApi, 'create').mockRejectedValue(err)
    await userEvent.click(submit(dialog))
    expect(await within(dialog).findByText(/李雷 \(BD0012\)/)).toBeInTheDocument()
    expect(submit(dialog)).toBeDisabled()
  })

  it('does not open the form when the draft cannot be made', async () => {
    vi.spyOn(candidateEmployeeApi, 'draft').mockRejectedValue({ response: { data: { error: { code: 'RECRUIT_EMPLOYEE_ALREADY_LINKED', message: 'x' } } } })
    renderWithProviders(<EmployeeListPage />, { route: '/employees?from_candidate=7' })
    await screen.findByText('王五')
    await waitFor(() => expect(candidateEmployeeApi.draft).toHaveBeenCalled())
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('an ordinary visit makes no draft call and opens nothing', async () => {
    const draft = vi.spyOn(candidateEmployeeApi, 'draft')
    renderWithProviders(<EmployeeListPage />)
    await screen.findByText('王五')
    expect(draft).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('?view=ID opens that employee\'s details', async () => {
    renderWithProviders(<EmployeeListPage />, { route: '/employees?view=3' })
    expect(await screen.findByText('员工详情')).toBeInTheDocument()
    expect(employeeApi.get).toHaveBeenCalledWith(3)
  })
})

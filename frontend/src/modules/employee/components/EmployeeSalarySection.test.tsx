import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { employeeApi, type EmployeeSalaryRecord } from '../api'
import { EmployeeSalarySection } from './EmployeeSalarySection'

const ok = <T,>(data: T) => ({ success: true as const, data })
const rec = (o: Partial<EmployeeSalaryRecord>): EmployeeSalaryRecord => ({
  id: 1, employee_id: 7, kind: 'onboarding', salary: 20000, salary_frequency: 'monthly', effective_date: '2024-01-01T00:00:00Z',
  reason: '入职', created_by: 'admin', created_at: '2024-01-01T00:00:00Z', status: 'past', ...o,
})
const history = [
  rec({ id: 3, kind: 'adjustment', salary: 30000, effective_date: '2099-01-01T00:00:00Z', reason: '晋升', status: 'pending' }),
  rec({ id: 2, kind: 'adjustment', salary: 24000, effective_date: '2025-01-01T00:00:00Z', reason: '转正', status: 'current' }),
  rec({ id: 1 }),
]

afterEach(() => vi.restoreAllMocks())

describe('EmployeeSalarySection', () => {
  it('shows the current pay on top and every record under it, the future one marked pending', async () => {
    vi.spyOn(employeeApi, 'listSalaryRecords').mockResolvedValue(ok(history))
    renderWithProviders(<EmployeeSalarySection employeeId={7} canEdit />)
    expect(await screen.findByText('当前薪资')).toBeInTheDocument()
    expect(screen.getByText('自 2025-01-01 起')).toBeInTheDocument()
    const rows = screen.getAllByRole('listitem')
    expect(rows).toHaveLength(3)
    expect(within(rows[0]).getByText('待生效')).toBeInTheDocument()
    expect(within(rows[1]).getByText('当前')).toBeInTheDocument()
    expect(within(rows[2]).getByText('入职薪资')).toBeInTheDocument()
  })

  it('offers no way to write for a reader', async () => {
    vi.spyOn(employeeApi, 'listSalaryRecords').mockResolvedValue(ok(history))
    renderWithProviders(<EmployeeSalarySection employeeId={7} canEdit={false} />)
    await screen.findByText('当前薪资')
    expect(screen.queryByRole('button', { name: '新增调薪' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
  })

  it('asks for the onboarding pay first when there is no record, then sends the form', async () => {
    vi.spyOn(employeeApi, 'listSalaryRecords').mockResolvedValue(ok([]))
    const create = vi.spyOn(employeeApi, 'createSalaryRecord').mockResolvedValue(ok(rec({})))
    renderWithProviders(<EmployeeSalarySection employeeId={7} canEdit />)
    expect(await screen.findByText('暂无薪资记录')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '录入入职薪资' }))
    const dialog = await screen.findByRole('dialog')
    const save = within(dialog).getByRole('button', { name: '保存' })
    expect(save).toBeDisabled() // no amount yet
    await userEvent.type(within(dialog).getByLabelText(/^薪资/), '18000')
    await userEvent.type(within(dialog).getByLabelText('原因 / 备注'), '入职')
    await userEvent.click(save)
    expect(create).toHaveBeenCalledWith(7, expect.objectContaining({ salary: 18000, salary_frequency: 'monthly', reason: '入职' }))
  })

  it('deletes a record only after confirming', async () => {
    vi.spyOn(employeeApi, 'listSalaryRecords').mockResolvedValue(ok(history))
    const del = vi.spyOn(employeeApi, 'deleteSalaryRecord').mockResolvedValue(ok(null))
    renderWithProviders(<EmployeeSalarySection employeeId={7} canEdit />)
    const rows = await screen.findAllByRole('listitem')
    await userEvent.click(within(rows[0]).getByRole('button', { name: '删除' }))
    expect(del).not.toHaveBeenCalled()
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
    expect(del).toHaveBeenCalledWith(7, 3)
  })

  it('says so when the history cannot be loaded', async () => {
    vi.spyOn(employeeApi, 'listSalaryRecords').mockRejectedValue(new Error('boom'))
    renderWithProviders(<EmployeeSalarySection employeeId={7} canEdit />)
    expect(await screen.findByText('薪资加载失败')).toBeInTheDocument()
  })
})

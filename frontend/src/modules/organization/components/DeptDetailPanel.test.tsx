import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { certificationApi, employeeApi, type Employee } from '@/modules/employee/api'
import { DeptDetailPanel } from './DeptDetailPanel'

const emp = (id: number, name: string, extra: Partial<Employee> = {}) =>
  ({ id, name, employee_no: `E${id}`, base_level: 'senior', status: 'active', ...extra }) as Employee

const withBoth = emp(1, '张三', {
  base_city: '上海',
  workplace: { id: 7, name: '陆家嘴' },
})
const withNeither = emp(2, '李四')

afterEach(() => vi.restoreAllMocks())

const show = (employees: Employee[]) => {
  vi.spyOn(certificationApi, 'getByEmployees').mockResolvedValue({ success: true, data: { client_certifications: [], project_certifications: [] } })
  vi.spyOn(employeeApi, 'getAuditLogs').mockResolvedValue({ success: true, data: { items: [], total: 0 } })
  renderWithProviders(<DeptDetailPanel departmentId={5} departmentName="平台组" employees={employees} />)
}
const rowOf = (name: string) => screen.getByText(name).closest('tr') as HTMLElement

describe('DeptDetailPanel member list', () => {
  it('has Base地 and 职场 columns between the title and the certifications', () => {
    show([withBoth])
    const headers = screen.getAllByRole('columnheader').map((h) => h.textContent)
    expect(headers).toEqual(['姓名', '工号', '岗位等级', 'Base地', '职场', '认证', '状态', '操作'])
  })

  it('shows each member\'s Base地 and workplace', () => {
    show([withBoth])
    const row = rowOf('张三')
    expect(within(row).getByText('上海')).toBeInTheDocument()
    expect(within(row).getByText('陆家嘴')).toBeInTheDocument()
  })

  it('shows "-" for a member without either', () => {
    show([withNeither])
    // 认证 is "-" as well, so the row has three of them: Base地, 职场, 认证
    expect(within(rowOf('李四')).getAllByText('-')).toHaveLength(3)
  })

  it('shows both in the detail drawer, with "-" when empty', async () => {
    show([withBoth, withNeither])
    await userEvent.click(within(rowOf('张三')).getByRole('button'))
    const drawer = await screen.findByRole('dialog', { name: '员工详情' })
    expect(within(drawer).getByText('Base地').parentElement).toHaveTextContent('Base地上海')
    expect(within(drawer).getByText('职场').parentElement).toHaveTextContent('职场陆家嘴')
  })

  it('shows "-" in the drawer for a member without them', async () => {
    show([withNeither])
    await userEvent.click(within(rowOf('李四')).getByRole('button'))
    const drawer = await screen.findByRole('dialog', { name: '员工详情' })
    expect(within(drawer).getByText('Base地').parentElement).toHaveTextContent('Base地—')
    expect(within(drawer).getByText('职场').parentElement).toHaveTextContent('职场—')
  })
})

describe('DeptDetailPanel certifications', () => {
  it('asks for the certifications of every member in one request, not one per person', async () => {
    show([withBoth, withNeither])
    await screen.findByText('张三')
    expect(certificationApi.getByEmployees).toHaveBeenCalledTimes(1)
    expect(certificationApi.getByEmployees).toHaveBeenCalledWith([1, 2])
  })

  it('shows each member the certifications that are theirs', async () => {
    vi.spyOn(certificationApi, 'getByEmployees').mockResolvedValue({
      success: true,
      data: {
        client_certifications: [{ id: 1, employee_id: 1, client_id: 5, level: 'L2', certified_at: '2026-03-01', client: { id: 5, name: '甲客户' } }],
        project_certifications: [{ id: 2, employee_id: 2, project_id: 9, level: 'L3', certified_at: '2026-04-02', project: { id: 9, name: '乙项目' } }],
      },
    } as never)
    vi.spyOn(employeeApi, 'getAuditLogs').mockResolvedValue({ success: true, data: { items: [], total: 0 } })
    renderWithProviders(<DeptDetailPanel departmentId={5} departmentName="平台组" employees={[withBoth, withNeither]} />)
    expect(await within(rowOf('张三')).findByText('甲客户: L2')).toBeInTheDocument()
    expect(await within(rowOf('李四')).findByText('乙项目: L3')).toBeInTheDocument()
    expect(within(rowOf('张三')).queryByText('乙项目: L3')).not.toBeInTheDocument()
  })
})

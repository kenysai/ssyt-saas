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
  workplace: { id: 7, name: '上海总部', alias: '陆家嘴', display_name: '陆家嘴' },
})
const withNeither = emp(2, '李四')

afterEach(() => vi.restoreAllMocks())

const show = (employees: Employee[]) => {
  vi.spyOn(certificationApi, 'getAllByEmployee').mockResolvedValue({ success: true, data: { client_certifications: [], project_certifications: [] } })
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

  it('shows each member\'s Base地 and the workplace by its alias when it has one', () => {
    show([withBoth])
    const row = rowOf('张三')
    expect(within(row).getByText('上海')).toBeInTheDocument()
    expect(within(row).getByText('陆家嘴')).toBeInTheDocument()
    expect(within(row).queryByText('上海总部')).not.toBeInTheDocument()
  })

  it('shows "-" for a member without either', () => {
    show([withNeither])
    // 认证 is "-" as well, so the row has three of them: Base地, 职场, 认证
    expect(within(rowOf('李四')).getAllByText('-')).toHaveLength(3)
  })

  it('shows both in the detail drawer, with "-" when empty', async () => {
    show([withBoth, withNeither])
    await userEvent.click(within(rowOf('张三')).getByRole('button'))
    const drawer = await screen.findByRole('presentation')
    expect(within(drawer).getByText(/Base地:/).parentElement).toHaveTextContent('Base地: 上海')
    expect(within(drawer).getByText(/职场:/).parentElement).toHaveTextContent('职场: 陆家嘴')
  })

  it('shows "-" in the drawer for a member without them', async () => {
    show([withNeither])
    await userEvent.click(within(rowOf('李四')).getByRole('button'))
    const drawer = await screen.findByRole('presentation')
    expect(within(drawer).getByText(/Base地:/).parentElement).toHaveTextContent('Base地: -')
    expect(within(drawer).getByText(/职场:/).parentElement).toHaveTextContent('职场: -')
  })
})

import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { certificationApi, employeeApi, type Employee } from '@/modules/employee/api'
import type { Department } from '../api'
import { DeptDetailPanel } from './DeptDetailPanel'

const emp = (id: number, name: string, extra: Partial<Employee> = {}) =>
  ({ id, name, employee_no: `E${id}`, base_level: 'senior', status: 'active', ...extra }) as Employee

const withBoth = emp(1, '张三', {
  base_city: '上海',
  workplace: { id: 7, name: '陆家嘴' },
  departments: [{ id: 10, employee_id: 1, department_id: 5, is_primary: true, department: { id: 5, name: '平台组' } }],
})
const withNeither = emp(2, '李四')

const tree: Department[] = [
  {
    id: 1,
    name: '研发中心',
    order_index: 1,
    created_at: '',
    updated_at: '',
    children: [
      { id: 5, name: '平台组', parent_id: 1, order_index: 1, created_at: '', updated_at: '' },
      { id: 6, name: '算法组', parent_id: 1, order_index: 2, created_at: '', updated_at: '' },
    ],
  },
]

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = (employees: Employee[], departments: Department[] = tree) => {
  vi.spyOn(certificationApi, 'getByEmployees').mockResolvedValue({ success: true, data: { client_certifications: [], project_certifications: [] } })
  vi.spyOn(employeeApi, 'getAuditLogs').mockResolvedValue({ success: true, data: { items: [], total: 0 } })
  renderWithProviders(<DeptDetailPanel departmentId={5} departmentName="平台组" departments={departments} employees={employees} />)
}
const rowOf = (name: string) => screen.getByText(name).closest('tr') as HTMLElement

describe('DeptDetailPanel member list', () => {
  it('has Base地 and 职场 columns between the title and the certifications, and hides actions without employee:edit', () => {
    show([withBoth])
    const headers = screen.getAllByRole('columnheader').map((h) => h.textContent)
    expect(headers).toEqual(['姓名', '工号', '岗位等级', 'Base地', '职场', '认证', '状态'])
  })

  it('shows the actions column when the user holds employee:edit', () => {
    useAuthStore.setState({ permissions: ['employee:edit'], user: null })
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

  it('shows both in the detail drawer when clicking the row, with "-" when empty', async () => {
    show([withBoth, withNeither])
    await userEvent.click(screen.getByText('张三'))
    const drawer = await screen.findByRole('dialog', { name: '员工详情' })
    expect(within(drawer).getByText('Base地').parentElement).toHaveTextContent('Base地上海')
    expect(within(drawer).getByText('职场').parentElement).toHaveTextContent('职场陆家嘴')
  })

  it('shows "-" in the drawer for a member without them', async () => {
    show([withNeither])
    await userEvent.click(screen.getByText('李四'))
    const drawer = await screen.findByRole('dialog', { name: '员工详情' })
    expect(within(drawer).getByText('Base地').parentElement).toHaveTextContent('Base地—')
    expect(within(drawer).getByText('职场').parentElement).toHaveTextContent('职场—')
  })

  it('adjusts a member\'s department assignment from the row action without opening the detail drawer', async () => {
    useAuthStore.setState({ permissions: ['employee:edit'], user: null })
    const updateSpy = vi.spyOn(employeeApi, 'update').mockResolvedValue({
      success: true,
      data: { ...withBoth, departments: [{ id: 11, employee_id: 1, department_id: 6, is_primary: true, department: { id: 6, name: '算法组' } }] },
    })
    show([withBoth])

    await userEvent.click(within(rowOf('张三')).getByRole('button', { name: '调整部门归属' }))
    expect(screen.queryByRole('dialog', { name: '员工详情' })).not.toBeInTheDocument()

    const dialog = await screen.findByRole('dialog', { name: /调整部门归属 — 张三/ })
    // Open the picker and switch from 平台组 to 算法组. The tree opens expanded and a parent is a value of its own
    // (the allocation filter counts a parent as covering its sub-departments), so there is nothing to expand first.
    await userEvent.click(within(dialog).getByRole('combobox', { name: '部门' }))
    await userEvent.click(await screen.findByText('研发中心'))
    await userEvent.click(await screen.findByText('平台组')) // uncheck 平台组
    await userEvent.click(await screen.findByText('算法组')) // check 算法组
    await userEvent.keyboard('{Escape}') // close cascader popover

    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(updateSpy).toHaveBeenCalledWith(1, { department_ids: [6], primary_dept_id: 6 })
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

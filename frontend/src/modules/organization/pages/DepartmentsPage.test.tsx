import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { certificationApi, employeeApi, type Employee } from '@/modules/employee/api'
import { departmentApi, type Department } from '../api'
import { DepartmentsPage } from './DepartmentsPage'

const ok = <T,>(data: T) => ({ success: true as const, data })
const dept = (id: number, name: string, children: Department[] = [], member_count = 0, extra: Partial<Department> = {}) =>
  ({ id, name, order_index: id, created_at: '', updated_at: '', children, member_count, ...extra }) as Department
const tree = [dept(1, '研发中心', [dept(2, '平台组', [], 1)], 0), dept(3, '销售部', [], 2)]
const zhang = { id: 7, name: '张三', employee_no: 'E7', base_level: 'senior', status: 'active' } as Employee

beforeEach(() => {
  useAuthStore.setState({ permissions: ['department:edit'], user: null })
  vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: tree }))
  vi.spyOn(departmentApi, 'get').mockImplementation(async (id) =>
    ok({ ...(id === 2 ? tree[0].children![0] : tree[1]), leader: { id: 7, name: '张三', employee_no: 'E7' } }) as never)
  vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [zhang], total: 1, page: 1, page_size: 1000 }) as never)
  vi.spyOn(employeeApi, 'options').mockResolvedValue(ok([{ id: 7, name: '张三', employee_no: 'E7' }, { id: 8, name: '李四', employee_no: 'E8' }]) as never)
  vi.spyOn(certificationApi, 'getByEmployees').mockResolvedValue(ok({ client_certifications: [], project_certifications: [] }) as never)
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

// antd keeps the clickable option in the popup and a hidden copy in the combobox's own listbox, so the option is
// taken the way the conventions describe: by the title the popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

const show = async () => {
  renderWithProviders(<DepartmentsPage />)
  await screen.findByText('研发中心')
}

describe('DepartmentsPage', () => {
  it('has no tabs: the tree is the page, and its people are on the right', async () => {
    await show()
    expect(screen.queryByRole('tab')).not.toBeInTheDocument()
    expect(screen.getByRole('tree')).toBeInTheDocument()
    expect(screen.getByText('请选择左侧部门查看详情')).toBeInTheDocument()
  })

  it('shows where the chosen department is, who leads it and who is in it', async () => {
    await show()
    await userEvent.click(screen.getByText('平台组'))
    expect(await screen.findByText('研发中心 / 平台组')).toBeInTheDocument()
    expect(await screen.findByText('负责人: 张三')).toBeInTheDocument()
    expect(await screen.findByRole('cell', { name: '张三' })).toBeInTheDocument()
    expect(employeeApi.list).toHaveBeenCalledWith({ department_id: 2, employment: 'current', page_size: 1000 })
  })

  it('offers import and adding a root department with the edit right', async () => {
    await show()
    expect(screen.getByRole('button', { name: '导入' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '添加根部门' })).toBeInTheDocument()
  })

  it('offers only browsing and refreshing without it', async () => {
    useAuthStore.setState({ permissions: [], user: null })
    await show()
    expect(screen.queryByRole('button', { name: '导入' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '添加根部门' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /操作/ })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '刷新' })).toBeInTheDocument()
  })

  it('opens the form for a sub-department from the row of its parent and supports searching a leader', async () => {
    vi.spyOn(departmentApi, 'create').mockResolvedValue(ok(dept(4, '华东组')) as never)
    await show()
    await userEvent.click(within(screen.getByTestId('dept-row-3')).getByRole('button', { name: '操作 销售部' }))
    await userEvent.click(await screen.findByRole('menuitem', { name: '添加子部门' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('添加部门')).toBeInTheDocument()

    await userEvent.type(within(dialog).getByLabelText(/名称/), '华东组')
    const leaderInput = within(dialog).getByLabelText('负责人')
    await userEvent.type(leaderInput, '李四')
    await pickOption('李四 (E8)')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    await waitFor(() =>
      expect(departmentApi.create).toHaveBeenCalledWith(
        expect.objectContaining({ name: '华东组', parent_id: 3, leader_id: 8 }),
      ),
    )
  })

  it('refuses a department with no name, marks the field and sends nothing', async () => {
    const create = vi.spyOn(departmentApi, 'create')
    await show()
    await userEvent.click(screen.getByRole('button', { name: '添加根部门' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect(await within(dialog).findByText('请输入部门名称')).toBeInTheDocument()
    expect(within(dialog).getByLabelText(/名称/)).toHaveAttribute('aria-invalid', 'true')
    expect(create).not.toHaveBeenCalled()
  })

  it('asks for the tree again on refresh', async () => {
    await show()
    const calls = vi.mocked(departmentApi.tree).mock.calls.length
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(vi.mocked(departmentApi.tree).mock.calls.length).toBeGreaterThan(calls))
  })
})

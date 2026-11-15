import { afterEach, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { userApi, type User } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { UserListPage } from './UserListPage'

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

it('loads all employees in the create-user dialog and submits the selected employee_id', async () => {
  useAuthStore.setState({
    permissions: [],
    user: { user_id: 'admin', name: 'Admin', roles: ['admin'] },
  })
  vi.spyOn(userApi, 'listUsers').mockResolvedValue({
    success: true, data: { items: [], total: 0, page: 1, pageSize: 20 },
  })
  vi.spyOn(userApi, 'listRoles').mockResolvedValue({
    success: true, data: { items: [], total: 0 },
  })
  const optionsSpy = vi.spyOn(employeeApi, 'options').mockResolvedValue({
    success: true,
    data: [
      { id: 42, name: '张三', employee_no: 'E042', status: 'active', position: '工程师', department_ids: [1], department_name: '研发部' },
    ],
  })
  const createSpy = vi.spyOn(userApi, 'createUser').mockResolvedValue({
    success: true,
    data: {
      id: 'local_zhangsan', username: 'zhangsan', name: '张三', employee_id: 42,
      status: 'active', auth_type: 'local', created_at: '2026-10-30T00:00:00Z', updated_at: '2026-10-30T00:00:00Z', roles: [],
    },
  })
  vi.spyOn(userApi, 'createInvitation').mockResolvedValue({
    success: true,
    data: { url: 'http://localhost:5173/activate/tok', path: '/activate/tok', expires_at: '2026-10-31T00:00:00Z' },
  })

  renderWithProviders(<UserListPage />)

  await userEvent.click(await screen.findByRole('button', { name: '创建用户' }))
  await waitFor(() => expect(optionsSpy).toHaveBeenCalledWith({ status: '', limit: 5000 }))

  const dialog = await screen.findByRole('dialog', { name: '创建本地用户' })
  await userEvent.type(within(dialog).getByLabelText(/用户名/), 'zhangsan')
  await userEvent.click(within(dialog).getByLabelText('关联员工'))
  // antd's select renders a hidden, name-only copy of each option for assistive tech; the item that takes
  // the click is the one drawn in the list.
  await userEvent.click(await screen.findByText('张三 (E042) · 研发部', { selector: '.ant-select-item-option-content' }))

  // Selecting an employee also fills the name field when it was still empty.
  expect((within(dialog).getByLabelText(/姓名/) as HTMLInputElement).value).toBe('张三')

  await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
  await waitFor(() => expect(createSpy).toHaveBeenCalledWith({
    username: 'zhangsan',
    name: '张三',
    employee_id: 42,
  }))
})

const showWithOneUser = (user: User) => {
  useAuthStore.setState({ permissions: [], user: { user_id: 'admin', name: 'Admin', roles: ['admin'] } })
  vi.spyOn(userApi, 'listUsers').mockResolvedValue({ success: true, data: { items: [user], total: 1, page: 1, pageSize: 20 } })
  vi.spyOn(userApi, 'listRoles').mockResolvedValue({ success: true, data: { items: [], total: 0 } })
  vi.spyOn(employeeApi, 'options').mockResolvedValue({ success: true, data: [] })
  renderWithProviders(<UserListPage />)
}

const userRow = (extra: Partial<User> = {}): User => ({
  id: 'local_zhangsan', name: '张三', status: 'active', auth_type: 'local',
  created_at: '2026-10-30T00:00:00Z', updated_at: '2026-10-30T00:00:00Z', roles: [], ...extra,
})

// The username and the name were one toast before; now each empty box says it under itself.
it('refuses a new account without a username and a name, and calls nothing', async () => {
  showWithOneUser(userRow())
  const createSpy = vi.spyOn(userApi, 'createUser')

  await userEvent.click(await screen.findByRole('button', { name: '创建用户' }))
  const dialog = await screen.findByRole('dialog', { name: '创建本地用户' })
  await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))

  expect(await screen.findAllByText('请填写所有必填字段')).not.toHaveLength(0)
  expect(createSpy).not.toHaveBeenCalled()
})

it('says the name is missing when an edit leaves it empty, and calls nothing', async () => {
  showWithOneUser(userRow())
  const updateSpy = vi.spyOn(userApi, 'updateUser')

  await userEvent.click(await screen.findByLabelText('编辑'))
  const dialog = await screen.findByRole('dialog', { name: '编辑用户' })
  // the required mark is drawn, not typed: the name of the box is exactly its label
  await userEvent.clear(within(dialog).getByLabelText('姓名'))
  await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))

  expect(await screen.findByText('姓名不能为空')).toBeInTheDocument()
  expect(updateSpy).not.toHaveBeenCalled()
})

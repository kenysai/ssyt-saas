import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { userApi, type Role } from '../api'
import { RoleManagement } from './RoleManagement'

const role = (extra: Partial<Role> = {}): Role => ({
  id: 1, code: 'hr', name: '人事', description: '人事角色', menu_codes: [], is_system: false,
  data_scope: 'all', recruit_data_scope: 'all', project_data_scope: 'own', ...extra,
})

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

beforeEach(() => {
  vi.spyOn(userApi, 'listRoles').mockResolvedValue({ success: true, data: { items: [], total: 0 } })
  vi.spyOn(userApi, 'listPermissions').mockResolvedValue({ success: true, data: { items: [] } })
  vi.spyOn(userApi, 'listMenus').mockResolvedValue({ success: true, data: [] })
})
afterEach(() => {
  vi.restoreAllMocks()
})

async function createRole() {
  renderWithProviders(<RoleManagement />)
  await userEvent.click(screen.getByRole('button', { name: '创建角色' }))
  const dialog = screen.getByRole('dialog')
  await userEvent.type(within(dialog).getByLabelText(/角色代码/), 'hr')
  await userEvent.type(within(dialog).getByLabelText(/角色名称/), '人事')
  await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
}

describe('RoleManagement error messages', () => {
  it('says the role code is taken when the server answers 409', async () => {
    vi.spyOn(userApi, 'createRole').mockRejectedValue(httpError(409, { code: 'AUTH_ROLE_CODE_TAKEN', message: '角色编码已存在' }))
    await createRole()
    expect(await screen.findByText('角色编码已存在')).toBeInTheDocument()
    expect(screen.queryByText('创建角色失败')).not.toBeInTheDocument()
  })

  it('words a refused envelope by its code rather than its text', async () => {
    vi.spyOn(userApi, 'createRole').mockResolvedValue({ success: false, data: null as never, error: { code: 'AUTH_UNKNOWN_MENU', message: 'unknown menu' } })
    await createRole()
    expect(await screen.findByText('包含未知的菜单')).toBeInTheDocument()
  })

  it('keeps its own words when the server cannot be reached', async () => {
    vi.spyOn(userApi, 'createRole').mockRejectedValue(new Error('Network Error'))
    await createRole()
    expect(await screen.findByText('创建角色失败')).toBeInTheDocument()
  })

  // The code and the name were one toast before; now each empty box says it under itself.
  it('says the code and the name are missing without creating anything', async () => {
    const createRole = vi.spyOn(userApi, 'createRole')
    renderWithProviders(<RoleManagement />)
    await userEvent.click(screen.getByRole('button', { name: '创建角色' }))
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '创建' }))

    expect(await screen.findAllByText('角色代码和名称不能为空')).not.toHaveLength(0)
    expect(createRole).not.toHaveBeenCalled()
  })

  it('says the name is missing when an edit leaves it empty', async () => {
    vi.spyOn(userApi, 'listRoles').mockResolvedValue({ success: true, data: { items: [role()], total: 1 } })
    vi.spyOn(userApi, 'getRolePermissions').mockResolvedValue({ success: true, data: { permission_codes: [] } })
    const updateRole = vi.spyOn(userApi, 'updateRole')
    renderWithProviders(<RoleManagement />)

    await userEvent.click(await screen.findByText('人事'))
    const dialog = await screen.findByRole('dialog')
    // the required mark is drawn, not typed: the name of the box is exactly its label
    await userEvent.clear(within(dialog).getByLabelText('角色名称'))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))

    expect(await screen.findByText('角色名称不能为空')).toBeInTheDocument()
    expect(updateRole).not.toHaveBeenCalled()
  })
})

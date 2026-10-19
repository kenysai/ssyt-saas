import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { userApi } from '../api'
import { RoleManagement } from './RoleManagement'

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
})

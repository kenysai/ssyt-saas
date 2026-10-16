import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { auditApi } from '@/modules/audit/api'
import { SystemSettingsPage } from './SettingsPage'

// The pages behind the other entries are not what is tested here.
vi.mock('@/modules/user/pages/UserListPage', () => ({ UserListPage: () => <div>user list page</div> }))
vi.mock('@/modules/user/components/RoleManagement', () => ({ RoleManagement: () => <div>role page</div> }))

beforeEach(() => {
  vi.spyOn(auditApi, 'list').mockResolvedValue({ success: true, data: { items: [], has_more: false } })
  vi.spyOn(auditApi, 'status').mockResolvedValue({ success: false, data: null as never })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

describe('system settings: the audit log entry', () => {
  it('is not offered to someone without audit:view', () => {
    useAuthStore.setState({ permissions: ['config:edit'], user: { user_id: 'u', name: 'U', roles: ['hr'] } })
    renderWithProviders(<SystemSettingsPage />)
    expect(screen.getByRole('button', { name: '角色管理' })).toBeInTheDocument() // the page itself is there
    expect(screen.queryByRole('button', { name: '审计日志' })).not.toBeInTheDocument()
  })

  it('opens the audit log for someone with audit:view', async () => {
    useAuthStore.setState({ permissions: ['audit:view'], user: { user_id: 'u', name: 'U', roles: ['auditor'] } })
    renderWithProviders(<SystemSettingsPage />)
    await userEvent.click(screen.getByRole('button', { name: '审计日志' }))
    expect(await screen.findByRole('heading', { name: '审计日志' })).toBeInTheDocument()
    expect(await screen.findByText('这个范围内没有符合条件的记录')).toBeInTheDocument()
  })

  it('is offered to an administrator, who holds every permission', () => {
    useAuthStore.setState({ permissions: [], user: { user_id: 'dev', name: 'Dev', roles: ['admin'] } })
    renderWithProviders(<SystemSettingsPage />)
    expect(screen.getByRole('button', { name: '审计日志' })).toBeInTheDocument()
  })
})

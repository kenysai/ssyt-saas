import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import en from '@/locales/en.json'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { auditApi } from '@/modules/audit/api'
import { meApi, passkeyApi } from '@/modules/user/api'
import { PersonalSettingsPage, SystemSettingsPage } from './SettingsPage'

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

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

describe('personal settings: error messages', () => {
  afterEach(async () => {
    vi.unstubAllGlobals()
    await i18n.changeLanguage('zh')
  })

  it("words a refused password change by its code in the user's language", async () => {
    i18n.addResourceBundle('en', 'translation', en, true, true)
    await i18n.changeLanguage('en')
    vi.spyOn(meApi, 'changePassword').mockRejectedValue(httpError(400, { code: 'AUTH_CURRENT_PASSWORD_WRONG', message: '当前密码不正确' }))
    renderWithProviders(<PersonalSettingsPage />)
    await userEvent.click(screen.getByRole('button', { name: 'Change Password' }))
    await userEvent.type(screen.getByLabelText('Current Password'), 'Old12345')
    await userEvent.type(screen.getByLabelText('New Password'), 'New12345')
    await userEvent.type(screen.getByLabelText('Confirm New Password'), 'New12345')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText('The current password is incorrect.')).toBeInTheDocument()
    expect(screen.queryByText('当前密码不正确')).not.toBeInTheDocument()
  })

  it("does not show axios' own text when a passkey cannot be added", async () => {
    vi.stubGlobal('PublicKeyCredential', function PublicKeyCredential() {})
    vi.spyOn(passkeyApi, 'list').mockResolvedValue({ success: true, data: [] })
    vi.spyOn(passkeyApi, 'registerBegin').mockRejectedValue(httpError(400, { code: 'AUTH_PASSKEY_BEGIN_FAILED', message: 'webauthn: bad config' }))
    renderWithProviders(<PersonalSettingsPage />)
    await userEvent.click(screen.getByRole('button', { name: 'Passkey' }))
    await userEvent.click(await screen.findByRole('button', { name: '添加 Passkey' }))
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '注册' }))
    expect(await screen.findByText('无法开始通行密钥注册')).toBeInTheDocument()
    expect(screen.queryByText(/Request failed/)).not.toBeInTheDocument()
  })
})

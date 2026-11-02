import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { activationApi } from '@/modules/user/api'
import { authApi } from '@/api/client'
import { ActivatePage } from './ActivatePage'

// The browser's Passkey prompt is not under test: options and the credential pass through untouched.
vi.mock('@/utils/webauthn', () => ({
  prepareCreationOptions: () => ({}),
  serializeCredential: () => ({}),
}))

const ok = <T,>(data: T) => ({ success: true as const, data })
const apiError = (status: number, code: string, details?: unknown) =>
  Promise.reject({ response: { status, data: { success: false, error: { code, message: 'server text', details } } } })

const SUBMIT = '创建 Passkey 并登录'
const INVALID = '此激活链接无效或已过期，请联系管理员重新发送。'

let createCredential: ReturnType<typeof vi.fn>
beforeEach(() => {
  vi.stubGlobal('PublicKeyCredential', function PublicKeyCredential() {})
  createCredential = vi.fn().mockResolvedValue({ id: 'cred' })
  Object.defineProperty(navigator, 'credentials', { value: { create: createCredential }, configurable: true })
  vi.spyOn(activationApi, 'preview').mockResolvedValue(ok({ name: '张三', username: 'zhangsan', expires_at: '2099-01-01T00:00:00Z' }))
  vi.spyOn(activationApi, 'begin').mockResolvedValue(ok({ publicKey: {} }))
})
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const submit = async () => {
  renderWithProviders(<ActivatePage />)
  await userEvent.click(await screen.findByRole('button', { name: SUBMIT }))
}

// The link is in the address bar (and comes back from WeCom in the query string), so these need the real route.
const renderAt = (route: string) => renderWithProviders(
  <Routes><Route path="/activate/:token" element={<ActivatePage />} /></Routes>,
  { route },
)

describe('ActivatePage', () => {
  it('stops offering a retry when finishing finds the link invalid or expired', async () => {
    vi.spyOn(activationApi, 'finish').mockImplementation(() => apiError(404, 'AUTH_INVITATION_INVALID'))
    await submit()
    expect(await screen.findByText(INVALID)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: SUBMIT })).not.toBeInTheDocument()
  })

  it('stops offering a retry when beginning finds the link invalid or expired', async () => {
    vi.spyOn(activationApi, 'begin').mockImplementation(() => apiError(404, 'AUTH_INVITATION_INVALID'))
    const finish = vi.spyOn(activationApi, 'finish')
    await submit()
    expect(await screen.findByText(INVALID)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: SUBMIT })).not.toBeInTheDocument()
    expect(finish).not.toHaveBeenCalled()
  })

  it('shows why the Passkey registration could not start and lets the user try again', async () => {
    vi.spyOn(activationApi, 'begin').mockImplementation(() => apiError(400, 'AUTH_PASSKEY_BEGIN_FAILED'))
    await submit()
    expect(await screen.findByText('无法开始通行密钥注册')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('button', { name: SUBMIT })).toBeEnabled())
  })

  it('says it is too many requests when finishing is rate limited, and lets the user try again', async () => {
    vi.spyOn(activationApi, 'finish').mockImplementation(() => apiError(429, 'TOO_MANY_REQUESTS'))
    await submit()
    expect(await screen.findByText('操作太频繁，请稍后再试')).toBeInTheDocument()
    expect(screen.queryByText(INVALID)).not.toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('button', { name: SUBMIT })).toBeEnabled())
  })

  it('shows why the Passkey was refused and lets the user try again', async () => {
    vi.spyOn(activationApi, 'finish').mockImplementation(() => apiError(400, 'AUTH_PASSKEY_REGISTER_FAILED'))
    await submit()
    expect(await screen.findByText('通行密钥注册失败，请重试')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('button', { name: SUBMIT })).toBeEnabled())
  })

  it('shows that the device name is too long and lets the user shorten it', async () => {
    vi.spyOn(activationApi, 'finish').mockImplementation(() => apiError(400, 'REQUEST_FIELD_TOO_LONG', { field: 'name', max: 100 }))
    await submit()
    expect(await screen.findByText('名称不能超过 100 个字符')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: SUBMIT })).toBeEnabled()
  })

  it('falls back to the general failure when the answer carries no code', async () => {
    vi.spyOn(activationApi, 'finish').mockRejectedValue(new Error('Network Error'))
    await submit()
    expect(await screen.findByText(/创建 Passkey 失败。链接仍然有效/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: SUBMIT })).toBeEnabled()
  })

  it('says the prompt was cancelled and the link still works', async () => {
    createCredential.mockRejectedValue(Object.assign(new Error('x'), { name: 'NotAllowedError' }))
    await submit()
    expect(await screen.findByText(/你取消了操作/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: SUBMIT })).toBeEnabled()
  })

  // A device that cannot hold a Passkey is not a failed attempt: the page must not keep offering a
  // retry that cannot work, and must leave the link usable.
  it('offers the ways out when the browser has no Passkey API', async () => {
    vi.stubGlobal('PublicKeyCredential', undefined)
    renderWithProviders(<ActivatePage />)
    expect(await screen.findByText(/这台设备无法创建 Passkey/)).toBeInTheDocument()
    expect(screen.getByText(/换一台设备打开这个链接/)).toBeInTheDocument()
    expect(screen.getByText(/用企业微信激活，不需要 Passkey/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: SUBMIT })).not.toBeInTheDocument()
    expect(activationApi.preview).not.toHaveBeenCalled()
  })

  it('treats a device that refuses the Passkey as unsupported instead of retrying', async () => {
    createCredential.mockRejectedValue(Object.assign(new Error('x'), { name: 'NotSupportedError' }))
    const finish = vi.spyOn(activationApi, 'finish')
    await submit()
    expect(await screen.findByText(/这台设备无法创建 Passkey/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: SUBMIT })).not.toBeInTheDocument()
    expect(finish).not.toHaveBeenCalled()
  })

  it('says the browser refused the request when the Passkey domain does not match', async () => {
    createCredential.mockRejectedValue(Object.assign(new Error('x'), { name: 'SecurityError' }))
    await submit()
    expect(await screen.findByText(/浏览器拒绝了这次请求/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: SUBMIT })).toBeEnabled()
  })

  it('does not call a link invalid when looking it up failed for another reason', async () => {
    vi.spyOn(activationApi, 'preview').mockImplementation(() => apiError(429, 'TOO_MANY_REQUESTS'))
    renderWithProviders(<ActivatePage />)
    expect(await screen.findByText('操作太频繁，请稍后再试')).toBeInTheDocument()
    expect(screen.queryByText(INVALID)).not.toBeInTheDocument()
  })

  it('calls a link invalid when the server says so', async () => {
    vi.spyOn(activationApi, 'preview').mockImplementation(() => apiError(404, 'AUTH_INVITATION_INVALID'))
    renderWithProviders(<ActivatePage />)
    expect(await screen.findByText(INVALID)).toBeInTheDocument()
  })

  // The way in for a Huawei phone or Windows 7: the link is spent binding WeCom instead of a Passkey,
  // and WeCom opens on any browser. The button must be on the page that says the device cannot do it.
  it('offers WeCom where the device cannot hold a Passkey', async () => {
    vi.stubGlobal('PublicKeyCredential', undefined)
    const qr = vi.spyOn(authApi, 'getWeComQRUrl').mockResolvedValue(ok({ url: '#wecom' }))
    renderAt('/activate/TOKEN1')
    await userEvent.click(await screen.findByRole('button', { name: '改用企业微信激活' }))
    await waitFor(() => expect(qr).toHaveBeenCalledWith(`${window.location.origin}/activate/TOKEN1`))
    expect(activationApi.preview).not.toHaveBeenCalled()
  })

  it('finishes the activation when WeCom hands the code back to the page', async () => {
    const wecom = vi.spyOn(activationApi, 'wecom').mockResolvedValue(ok({
      access_token: 'a', refresh_token: 'r', user: { user_id: 'u1', name: '张三' },
    }))
    renderAt('/activate/TOKEN1?code=CODE1')
    await waitFor(() => expect(wecom).toHaveBeenCalledWith('TOKEN1', 'CODE1', 'qr'))
    expect(createCredential).not.toHaveBeenCalled()
  })

  // An identity that belongs to someone else is refused before the link is spent, so the page keeps
  // both ways in: scan with the right WeCom account, or create a Passkey after all.
  it('shows why WeCom activation failed and leaves the Passkey option', async () => {
    vi.spyOn(activationApi, 'wecom').mockImplementation(() => apiError(409, 'AUTH_WECOM_ALREADY_BOUND'))
    renderAt('/activate/TOKEN1?code=CODE1')
    expect(await screen.findByText('该企业微信账号已绑定其他用户')).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: SUBMIT })).toBeEnabled()
  })
})

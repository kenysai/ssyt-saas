import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { activationApi } from '@/modules/user/api'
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
})

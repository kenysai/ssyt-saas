import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import en from '@/locales/en.json'
import { renderWithProviders } from '@/test/render'
import { apiClient, authApi } from '@/api/client'
import { passkeyApi } from '@/modules/user/api'
import { Login } from './Login'

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

beforeEach(() => {
  vi.spyOn(authApi, 'loginOptions').mockResolvedValue({ success: true, data: { mock_login: false } })
})
afterEach(async () => {
  vi.restoreAllMocks()
  await i18n.changeLanguage('zh')
})

async function signIn() {
  await userEvent.click(screen.getByRole('button', { name: '使用账号密码登录' }))
  await userEvent.type(screen.getByLabelText('用户名'), 'alice')
  await userEvent.type(screen.getByLabelText('密码'), 'wrong')
  await userEvent.click(screen.getByRole('button', { name: '登录' }))
}

describe('Login error messages', () => {
  it('says the username or password is wrong, not what axios says', async () => {
    vi.spyOn(apiClient, 'post').mockRejectedValue(httpError(401, { code: 'INVALID_CREDENTIALS', message: '用户名或密码错误' }))
    renderWithProviders(<Login />)
    await signIn()
    expect(await screen.findByText('用户名或密码错误')).toBeInTheDocument()
    expect(screen.queryByText(/Request failed/)).not.toBeInTheDocument()
  })

  it('says the sign-in failed when the server cannot be reached', async () => {
    vi.spyOn(apiClient, 'post').mockRejectedValue(new Error('Network Error'))
    renderWithProviders(<Login />)
    await signIn()
    expect(await screen.findByText('登录失败')).toBeInTheDocument()
    expect(screen.queryByText('Network Error')).not.toBeInTheDocument()
  })

  it("words a refused WeCom sign-in by its code in the user's language", async () => {
    i18n.addResourceBundle('en', 'translation', en, true, true)
    await i18n.changeLanguage('en')
    vi.spyOn(authApi, 'login').mockRejectedValue(httpError(401, { code: 'AUTH_WECOM_NOT_BOUND', message: '该企业微信账号尚未绑定系统账号' }))
    renderWithProviders(<Login />, { route: '/login?code=abc&state=login' })
    expect(await screen.findByText(/This WeCom account is not bound to an account yet/)).toBeInTheDocument()
  })

  it("does not show the browser's or the network's own text for a failed passkey sign-in", async () => {
    vi.stubGlobal('PublicKeyCredential', function PublicKeyCredential() {})
    vi.spyOn(passkeyApi, 'loginBegin').mockRejectedValue(new Error('Network Error'))
    renderWithProviders(<Login />)
    await userEvent.click(screen.getByRole('button', { name: '使用 Passkey 登录' }))
    expect(await screen.findByText('登录失败')).toBeInTheDocument()
    expect(screen.queryByText('Network Error')).not.toBeInTheDocument()
    vi.unstubAllGlobals()
  })
})

describe('Login layout', () => {
  it('offers Passkey and WeCom first, with no user name or password to fill in', () => {
    renderWithProviders(<Login />)
    expect(screen.getByRole('button', { name: '使用 Passkey 登录' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '企业微信登录' })).toBeInTheDocument()
    expect(screen.queryByLabelText('用户名')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('密码')).not.toBeInTheDocument()
  })

  it('opens the user name and password only on request, and closes them again', async () => {
    renderWithProviders(<Login />)
    const toggle = screen.getByRole('button', { name: '使用账号密码登录' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(toggle)
    expect(screen.getByLabelText('用户名')).toBeInTheDocument()
    expect(screen.getByLabelText('密码')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '收起账号密码登录' }))
    expect(screen.queryByLabelText('用户名')).not.toBeInTheDocument()
  })

  it('asks for both before it tries a password sign-in', async () => {
    const post = vi.spyOn(apiClient, 'post')
    renderWithProviders(<Login />)
    await userEvent.click(screen.getByRole('button', { name: '使用账号密码登录' }))
    await userEvent.click(screen.getByRole('button', { name: '登录' }))
    expect(await screen.findByText('请输入用户名和密码')).toBeInTheDocument()
    expect(post).not.toHaveBeenCalled()
  })
})

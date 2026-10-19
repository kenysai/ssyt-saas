import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { meApi } from '@/modules/user/api'
import { WeComBindCallbackPage } from './WeComBindCallbackPage'

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

const show = () =>
  renderWithProviders(
    <Routes>
      <Route path="/wecom-bind" element={<WeComBindCallbackPage />} />
      <Route path="/settings" element={<div>settings page</div>} />
    </Routes>,
    { route: '/wecom-bind?code=abc' },
  )

afterEach(() => {
  vi.restoreAllMocks()
})

describe('WeComBindCallbackPage error messages', () => {
  it('says the WeCom account is bound to someone else, not what axios says', async () => {
    vi.spyOn(meApi, 'bindWecom').mockRejectedValue(httpError(409, { code: 'AUTH_WECOM_ALREADY_BOUND', message: '该企业微信账号已绑定其他用户' }))
    show()
    expect(await screen.findByText('该企业微信账号已绑定其他用户')).toBeInTheDocument()
    expect(screen.queryByText(/Request failed/)).not.toBeInTheDocument()
    expect(await screen.findByText('settings page')).toBeInTheDocument()
  })

  it('keeps its own words when the server cannot be reached', async () => {
    vi.spyOn(meApi, 'bindWecom').mockRejectedValue(new Error('Network Error'))
    show()
    expect(await screen.findByText('企业微信绑定失败')).toBeInTheDocument()
  })
})

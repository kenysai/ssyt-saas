import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Routes, Route } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { NoAccessPage } from './NoAccessPage'
import { NotFoundPage } from './NotFoundPage'

describe('the screens a refused or a mistyped address lands on', () => {
  it('tells the user a page is not theirs to open, with the words the backend refusals use', () => {
    renderWithProviders(<NoAccessPage />)
    expect(screen.getByText('无访问权限')).toBeInTheDocument()
    expect(screen.getByText('您没有权限访问此页面，请联系管理员')).toBeInTheDocument()
  })

  it('tells the user an address does not exist, and offers the way back', async () => {
    renderWithProviders(
      <Routes>
        <Route path="/" element={<div>首页</div>} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>,
      { route: '/no-such-page' },
    )
    expect(screen.getByText('页面不存在')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '回到首页' }))
    expect(screen.getByText('首页')).toBeInTheDocument()
  })
})

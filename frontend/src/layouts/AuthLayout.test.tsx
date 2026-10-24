import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { AuthLayout } from './AuthLayout'

describe('AuthLayout', () => {
  it('shows the company logo above the page it frames', () => {
    renderWithProviders(<AuthLayout><p>登录表单</p></AuthLayout>)
    expect(screen.getByRole('img', { name: '盛世云图' })).toBeInTheDocument()
    expect(screen.getByText('登录表单')).toBeInTheDocument()
  })
})

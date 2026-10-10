import { afterEach, describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { ToolboxPage } from './ToolboxPage'

const asUser = (permissions: string[], roles: string[] = ['finance']) =>
  useAuthStore.setState({ permissions, user: { id: 'u1', name: 'U', roles } as never })

afterEach(() => useAuthStore.setState({ permissions: [], user: null }))

describe('ToolboxPage', () => {
  it('shows a tool to someone who may use it', () => {
    asUser(['invoice:view'])
    renderWithProviders(<ToolboxPage />)
    expect(screen.getByRole('button', { name: '发票生成器' })).toBeInTheDocument()
  })

  it('hides a tool from someone without its permission and says so', () => {
    asUser([])
    renderWithProviders(<ToolboxPage />)
    expect(screen.queryByRole('button', { name: '发票生成器' })).not.toBeInTheDocument()
    expect(screen.getByText('没有可用的工具')).toBeInTheDocument()
  })

  it('shows every tool to an administrator', () => {
    asUser([], ['admin'])
    renderWithProviders(<ToolboxPage />)
    expect(screen.getByRole('button', { name: '发票生成器' })).toBeInTheDocument()
  })
})

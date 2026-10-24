import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { PublicLayout } from './PublicLayout'

describe('PublicLayout', () => {
  it('shows the company logo above the page opened from a link', () => {
    renderWithProviders(<PublicLayout><p>面试反馈</p></PublicLayout>)
    expect(screen.getByRole('img', { name: '盛世云图' })).toBeInTheDocument()
    expect(screen.getByText('面试反馈')).toBeInTheDocument()
  })
})

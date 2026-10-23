import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { UnverifiedNote } from './UnverifiedNote'

describe('UnverifiedNote', () => {
  it('lists the numbers that could not be checked, and only warns', () => {
    renderWithProviders(<UnverifiedNote numbers={['99', '12.5']} />)
    expect(screen.getByText(/没能在报表数据里核对到：99、12.5/)).toBeInTheDocument()
  })

  it('shows nothing when every number was found', () => {
    const { container } = renderWithProviders(<UnverifiedNote numbers={[]} />)
    expect(container).toBeEmptyDOMElement()
  })
})

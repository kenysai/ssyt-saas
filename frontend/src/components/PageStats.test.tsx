import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { PageStats } from './PageStats'

describe('PageStats', () => {
  it('renders label/value pairs', () => {
    render(<PageStats items={[{ label: '总数', value: 12 }, { label: '超配', value: 3, color: 'red' }]} />)
    expect(screen.getByText('12')).toBeInTheDocument()
    expect(screen.getByText('3')).toHaveStyle({ color: 'rgb(255, 0, 0)' })
    expect(screen.getByText(/总数/)).toBeInTheDocument()
  })
})

import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { PageStats } from './PageStats'

describe('PageStats', () => {
  it('renders label/value pairs', () => {
    render(<PageStats items={[{ label: '总数', value: 12 }, { label: '超配', value: 3, color: 'error' }]} />)
    expect(screen.getByText('12')).toBeInTheDocument()
    // the palette's text shade (#B91C1C), not the CSS keyword red that measured 4.0:1 on white
    expect(screen.getByText('3')).toHaveStyle({ color: 'rgb(185, 28, 28)' })
    expect(screen.getByText(/总数/)).toBeInTheDocument()
  })
})

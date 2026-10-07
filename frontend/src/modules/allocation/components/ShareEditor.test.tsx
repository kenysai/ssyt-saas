import { describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import theme from '@/theme/theme'
import { ShareEditor } from './ShareEditor'

describe('ShareEditor', () => {
  it('shows the total in normal color when it is 100', () => {
    renderWithProviders(<ShareEditor rows={[{ key: 1, label: 'A', pct: 60 }, { key: 2, label: 'B', pct: 40 }]} onChange={() => {}} />)
    const total = screen.getByText('合计 100%')
    expect(total).not.toHaveStyle({ color: theme.palette.error.main })
  })

  it('shows the total in error color when it is not 100', () => {
    renderWithProviders(<ShareEditor rows={[{ key: 1, label: 'A', pct: 60 }, { key: 2, label: 'B', pct: 30 }]} onChange={() => {}} />)
    expect(screen.getByText('合计 90%')).toHaveStyle({ color: theme.palette.error.main })
  })

  it('reports edits by row key as numbers', () => {
    const onChange = vi.fn()
    renderWithProviders(<ShareEditor rows={[{ key: 7, label: 'A', pct: 50 }, { key: 8, label: 'B', pct: 50 }]} onChange={onChange} />)
    fireEvent.change(screen.getAllByRole('spinbutton')[0], { target: { value: '70' } })
    expect(onChange).toHaveBeenCalledWith(7, 70)
  })
})

import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ClientName } from './ClientName'
import { clientLabel } from './clientLabel'

describe('clientLabel', () => {
  it('prefers the short name', () => {
    expect(clientLabel('滴滴', '滴滴出行科技有限公司')).toBe('滴滴')
  })

  it('falls back to the full name when the short name is missing or blank', () => {
    expect(clientLabel(null, '滴滴出行科技有限公司')).toBe('滴滴出行科技有限公司')
    expect(clientLabel('   ', '滴滴出行科技有限公司')).toBe('滴滴出行科技有限公司')
  })

  it('is empty when the client has no name at all', () => {
    expect(clientLabel(undefined, undefined)).toBe('')
  })
})

describe('ClientName', () => {
  it('shows the short name and keeps the full name in the tooltip', () => {
    render(<ClientName shortName="滴滴" name="滴滴出行科技有限公司" />)
    const cell = screen.getByText('滴滴')
    expect(cell).toHaveAttribute('title', '滴滴出行科技有限公司')
  })

  it('shows the full name when there is no short name, with no tooltip to repeat it', () => {
    render(<ClientName shortName={null} name="滴滴出行科技有限公司" />)
    const cell = screen.getByText('滴滴出行科技有限公司')
    expect(cell).not.toHaveAttribute('title')
  })

  it('shows a dash when the row has no client', () => {
    render(<ClientName shortName={null} name={null} />)
    expect(screen.getByText('-')).toBeInTheDocument()
  })
})

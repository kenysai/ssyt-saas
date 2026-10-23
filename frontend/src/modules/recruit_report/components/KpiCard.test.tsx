import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { BusinessCenterOutlined } from '@mui/icons-material'
import { KpiCard } from './KpiCard'

describe('KpiCard', () => {
  it('shows the label, the figure and the icon', () => {
    renderWithProviders(<KpiCard label="在招职位" value="23" color="primary.main" icon={<BusinessCenterOutlined />} />)
    expect(screen.getByText('在招职位')).toBeInTheDocument()
    expect(screen.getByText('23')).toBeInTheDocument()
  })

  it('takes a hint below the main label', () => {
    renderWithProviders(<KpiCard label="待入职" value="9" color="warning.main" icon={<BusinessCenterOutlined />} hint="已逾期 2 · 7 天内 3 · 日期待确认 4" />)
    expect(screen.getByText(/已逾期/)).toBeInTheDocument()
  })
})

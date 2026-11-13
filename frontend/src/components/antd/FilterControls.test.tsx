import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { FilterInput, FilterSelect } from './FilterControls'

// The point of these two: the name is required, and one prop is all a page writes. It is shown inside the control
// and it is what assistive tech reads, so a filter cannot be left without one.
describe('filter controls', () => {
  it('names a dropdown inside the box, and to a screen reader', () => {
    renderWithProviders(
      <FilterSelect
        label="客户"
        value=""
        onChange={() => {}}
        options={[
          { value: '', label: '全部' },
          { value: '1', label: '盛世云图' },
        ]}
      />,
    )
    const select = screen.getByRole('combobox', { name: '客户' })
    expect(select).toBeInTheDocument()
    // the name is drawn in the box, next to the value: a chosen value must not be the only thing left
    expect(screen.getByText('客户')).toBeInTheDocument()
    expect(screen.getByText('全部')).toBeInTheDocument()
  })

  it('names a search box as its placeholder, behind the same magnifier', () => {
    renderWithProviders(<FilterInput label="搜索姓名" value="" onChange={() => {}} />)
    const input = screen.getByRole('textbox', { name: '搜索姓名' })
    expect(input).toHaveAttribute('placeholder', '搜索姓名')
  })

  it('lets the caller override the name it hands to the control', () => {
    renderWithProviders(<FilterInput label="搜索姓名" placeholder="姓名或工号" value="" onChange={() => {}} />)
    expect(screen.getByRole('textbox', { name: '搜索姓名' })).toHaveAttribute('placeholder', '姓名或工号')
  })
})

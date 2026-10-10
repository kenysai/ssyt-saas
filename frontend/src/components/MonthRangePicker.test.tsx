import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { MonthRangePicker } from './MonthRangePicker'

async function openPicker() {
  fireEvent.click(screen.getByLabelText('月份'))
  await screen.findByText('最长 12 个月')
}

const month = (n: number) => screen.getByRole('button', { name: `${n}月` })
const base = { start: '2026-03', end: '2026-03' }

describe('MonthRangePicker', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date(2026, 9, 15)) // 2026-10
  })
  afterEach(() => vi.useRealTimers())

  it('shows a single month as YYYY-MM and a period as start ~ end', () => {
    const { unmount } = renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={() => {}} />)
    expect(screen.getByLabelText('月份')).toHaveValue('2026-03')
    unmount()
    renderWithProviders(<MonthRangePicker label="月份" value={{ start: '2026-07', end: '2026-10' }} onChange={() => {}} />)
    expect(screen.getByLabelText('月份')).toHaveValue('2026-07 ~ 2026-10')
  })

  it('emits the range after clicking start then end', async () => {
    const onChange = vi.fn()
    renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={onChange} />)
    await openPicker()
    fireEvent.click(month(5))
    expect(onChange).not.toHaveBeenCalled()
    fireEvent.click(month(8))
    expect(onChange).toHaveBeenCalledTimes(1)
    expect(onChange).toHaveBeenCalledWith({ start: '2026-05', end: '2026-08' })
  })

  it('emits a single month when the same month is clicked twice', async () => {
    const onChange = vi.fn()
    renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={onChange} />)
    await openPicker()
    fireEvent.click(month(6))
    fireEvent.click(month(6))
    expect(onChange).toHaveBeenCalledTimes(1)
    expect(onChange).toHaveBeenCalledWith({ start: '2026-06', end: '2026-06' })
  })

  it('swaps start and end when the second click is earlier', async () => {
    const onChange = vi.fn()
    renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={onChange} />)
    await openPicker()
    fireEvent.click(month(9))
    fireEvent.click(month(4))
    expect(onChange).toHaveBeenCalledWith({ start: '2026-04', end: '2026-09' })
  })

  it('disables months beyond the max span and allows crossing years', async () => {
    const onChange = vi.fn()
    renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={onChange} />)
    await openPicker()
    fireEvent.click(month(3)) // start 2026-03
    expect(month(12)).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: '下一年' }))
    // 2027-02 is the 12th month inclusive; 2027-03 would be the 13th
    expect(month(2)).toBeEnabled()
    expect(month(3)).toBeDisabled()
    expect(month(12)).toBeDisabled()
    fireEvent.click(month(2))
    expect(onChange).toHaveBeenCalledWith({ start: '2026-03', end: '2027-02' })
  })

  it.each([
    ['本月', '2026-10', '2026-10'],
    ['近3个月', '2026-08', '2026-10'],
    ['近6个月', '2026-05', '2026-10'],
    ['近12个月', '2025-11', '2026-10'],
  ])('preset %s emits %s ~ %s', async (name, start, end) => {
    const onChange = vi.fn()
    renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={onChange} />)
    await openPicker()
    fireEvent.click(screen.getByText(name))
    expect(onChange).toHaveBeenCalledTimes(1)
    expect(onChange).toHaveBeenCalledWith({ start, end })
  })

  it('Esc cancels without emitting a half-chosen start', async () => {
    const onChange = vi.fn()
    renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={onChange} />)
    await openPicker()
    fireEvent.click(month(5))
    fireEvent.keyDown(screen.getByRole('presentation'), { key: 'Escape' })
    expect(onChange).not.toHaveBeenCalled()
    expect(screen.getByLabelText('月份')).toHaveValue('2026-03')
  })
  describe('making clear that a start and an end are chosen', () => {
    it('shows the current start and end and tells what to do first', async () => {
      renderWithProviders(<MonthRangePicker label="月份" value={{ start: '2026-07', end: '2026-10' }} onChange={() => {}} />)
      await openPicker()
      expect(screen.getByText('开始')).toBeInTheDocument()
      expect(screen.getByText('结束')).toBeInTheDocument()
      expect(screen.getByText('2026-07')).toBeInTheDocument()
      expect(screen.getByText('2026-10')).toBeInTheDocument()
      expect(screen.getByText('先点开始月份，再点结束月份')).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: '只选这个月' })).not.toBeInTheDocument()
    })

    it('after the first click shows the picked start, asks for the end and previews it under the pointer', async () => {
      renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={() => {}} />)
      await openPicker()
      fireEvent.click(month(5))
      expect(screen.getByText('再点结束月份')).toBeInTheDocument()
      expect(screen.getByText('2026-05')).toBeInTheDocument()
      expect(screen.getByText('请选择')).toBeInTheDocument() // no end yet
      fireEvent.mouseEnter(month(8))
      expect(screen.getByText('2026-08')).toBeInTheDocument()
      expect(screen.queryByText('请选择')).not.toBeInTheDocument()
    })

    it('has a button for just one month, so nobody has to know to click the same month twice', async () => {
      const onChange = vi.fn()
      renderWithProviders(<MonthRangePicker label="月份" value={base} onChange={onChange} />)
      await openPicker()
      fireEvent.click(month(6))
      fireEvent.click(screen.getByRole('button', { name: '只选这个月' }))
      expect(onChange).toHaveBeenCalledTimes(1)
      expect(onChange).toHaveBeenCalledWith({ start: '2026-06', end: '2026-06' })
    })
  })
})

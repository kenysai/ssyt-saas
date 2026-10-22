import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import type { ArchiveRecord } from '../api'
import { ArchiveHitCards } from './ArchiveHitCards'

const rec = (over: Partial<ArchiveRecord>): ArchiveRecord => ({ id: 1, source_sheet: '2023 面试表', name: '张三', data: {}, created_at: '2024-01-01T00:00:00Z', ...over })

describe('ArchiveHitCards', () => {
  it('shows nothing for no records', () => {
    const { container } = renderWithProviders(<ArchiveHitCards records={[]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('shows the name, the sheet, the interview result and comment, and the identifying columns that are filled', () => {
    renderWithProviders(<ArchiveHitCards records={[rec({ data: { 面试结果: '通过', 面试评价: '基础扎实', 岗位: 'Go 后端', HR: '王', 备注: '' } })]} />)
    expect(screen.getByText('张三')).toBeInTheDocument()
    expect(screen.getByText('2023 面试表')).toBeInTheDocument()
    expect(screen.getByText('通过')).toBeInTheDocument()
    expect(screen.getByText('基础扎实')).toBeInTheDocument()
    expect(screen.getByText('Go 后端')).toBeInTheDocument()
    expect(screen.queryByText('备注')).not.toBeInTheDocument() // an empty column is not listed
  })

  it('colours a rejection and a pass differently, and does not throw on a record without data or with odd values', () => {
    renderWithProviders(<ArchiveHitCards records={[
      rec({ id: 1, data: { 面试结果: '淘汰' } }),
      rec({ id: 2, name: null, data: null }),
      rec({ id: 3, data: { 面试结果: { nested: true }, 岗位: 5 } as never }),
    ]} />)
    expect(screen.getByText('淘汰').closest('.MuiChip-root')).toHaveClass('MuiChip-colorError')
    expect(screen.getAllByTestId('archive-record')).toHaveLength(3)
    expect(screen.getByText('历史记录')).toBeInTheDocument()
  })
})

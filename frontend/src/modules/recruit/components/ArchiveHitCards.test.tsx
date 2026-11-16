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
    // the result is coloured by the tag itself, which carries its tone in a class rather than in the text
    expect(screen.getByText('淘汰').closest('.ant-tag')).toHaveClass('ant-tag-error')
    expect(screen.getAllByTestId('archive-record')).toHaveLength(3)
    expect(screen.getByText('历史记录')).toBeInTheDocument()
  })

  it('shows the other columns a record carries (a hit carries the columns its batch makes public), after the usual ones', () => {
    renderWithProviders(<ArchiveHitCards records={[rec({ data: { 岗位: 'Go 后端', 毕业院校: '某大学', 面试结果: '通过', 姓名: '张三' } })]} />)
    expect(screen.getByText('毕业院校')).toBeInTheDocument()
    expect(screen.getByText('某大学')).toBeInTheDocument()
    // the result and the name are shown on their own, not again as columns
    expect(screen.getAllByText('通过')).toHaveLength(1)
    expect(screen.getAllByText('张三')).toHaveLength(1)
  })

  it('says how many columns are left out when the record has hidden ones, and says nothing when none are', () => {
    renderWithProviders(<ArchiveHitCards records={[rec({ id: 1, hidden_field_count: 2, data: { 岗位: 'Go' } }), rec({ id: 2, hidden_field_count: 0, data: { 岗位: 'Java' } }), rec({ id: 3, data: { 岗位: 'C' } })]} />)
    expect(screen.getAllByText('另有 2 项内容仅限有权限的人查看')).toHaveLength(1)
    expect(screen.queryByText(/另有 0 项/)).not.toBeInTheDocument()
  })

  it('shows the note for a record whose public columns are none at all', () => {
    renderWithProviders(<ArchiveHitCards records={[rec({ hidden_field_count: 5, data: {} })]} />)
    expect(screen.getByText('另有 5 项内容仅限有权限的人查看')).toBeInTheDocument()
    expect(screen.getByText('张三')).toBeInTheDocument()
  })

  it('shortens a long column to one line in the hint, and wraps it when it shows the whole record', () => {
    const long = '很长的备注'.repeat(80)
    const records = [rec({ data: { 备注: long } })]
    const { unmount } = renderWithProviders(<ArchiveHitCards records={records} />)
    expect(screen.getByTitle(long)).toHaveStyle({ whiteSpace: 'nowrap', textOverflow: 'ellipsis' })
    unmount()
    renderWithProviders(<ArchiveHitCards records={records} wrap />)
    const el = screen.getByTitle(long)
    expect(el).not.toHaveStyle({ textOverflow: 'ellipsis' })
    expect(el).toHaveStyle({ whiteSpace: 'pre-wrap', overflowWrap: 'normal' })
    expect(el).toHaveTextContent(long)
  })

  it('shows no sheet chip when the batch does not open the sheet', () => {
    renderWithProviders(<ArchiveHitCards records={[rec({ source_sheet: null, data: { 岗位: 'Go' } })]} />)
    expect(screen.queryByText('2023 面试表')).not.toBeInTheDocument()
  })
})

import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import type { ArchiveBatch } from '../api'
import { ArchiveBatchEditDialog } from './ArchiveBatchEditDialog'

const batch = (over: Partial<ArchiveBatch>): ArchiveBatch => ({
  batch_id: 'b1', filename: 'old.xlsx', source_kind: 'xlsx', row_count: 3, skipped_no_phone: 0, headers: ['日期', '岗位'], public_fields: [],
  imported_by_user_id: null, imported_by_name: null, imported_at: '2024-01-01T00:00:00Z', expires_at: null, expired: false, ...over,
})

describe('ArchiveBatchEditDialog', () => {
  it('cannot save an expired batch: the server refuses an edit of it, only deleting is left', () => {
    renderWithProviders(<ArchiveBatchEditDialog batch={batch({ expired: true, expires_at: '2024-02-01T00:00:00Z' })} onClose={() => {}} />)
    expect(screen.getByText('该批次已过期，记录不可见，也不能再修改；只能删除。')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()
    expect(screen.getByRole('checkbox', { name: '岗位' })).toBeDisabled()
  })

  it('offers the public columns of a live batch', () => {
    renderWithProviders(<ArchiveBatchEditDialog batch={batch({})} onClose={() => {}} />)
    expect(screen.getByRole('checkbox', { name: '岗位' })).toBeEnabled()
    expect(screen.getByRole('checkbox', { name: '来源表（原文件的工作表名）' })).toBeEnabled()
  })
})

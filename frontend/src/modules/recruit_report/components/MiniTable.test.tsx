import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import type { ColumnDef } from '@/components/table/types'
import { renderWithProviders } from '@/test/render'
import { MiniTable } from './MiniTable'

interface Row { id: number; name: string }
const columns: ColumnDef<Row>[] = [{ field: 'name', headerName: '名称', flex: 1 }]

describe('MiniTable', () => {
  it('lists its rows under the headers it is given, with no paging', () => {
    const rows = Array.from({ length: 30 }, (_, i) => ({ id: i, name: `行${i}` }))
    renderWithProviders(<MiniTable rows={rows} columns={columns} getRowId={(r) => r.id} />)
    expect(screen.getByRole('columnheader', { name: '名称' })).toBeInTheDocument()
    expect(screen.getByText('行0')).toBeInTheDocument()
    expect(screen.queryByText(/Rows per page|每页/)).not.toBeInTheDocument()
  })

  it('says there are no figures when there are no rows', () => {
    renderWithProviders(<MiniTable rows={[]} columns={columns} getRowId={(r) => r.id} />)
    expect(screen.getByText('暂无数据')).toBeInTheDocument()
  })
})

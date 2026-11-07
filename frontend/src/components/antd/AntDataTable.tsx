import { useEffect, useRef, useState } from 'react'
import { Empty, Table } from 'antd'
import type { TableProps } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import type { SorterResult } from 'antd/es/table/interface'
import { useTranslation } from 'react-i18next'
import type { Key } from 'react'
import { PAGE_SIZE_OPTIONS } from '../pageSize'
import { shouldIgnoreRowClick } from '@/utils/rowClick'

export interface TableSort {
  field: string
  order: 'asc' | 'desc'
}

interface AntDataTableProps<R> {
  rows: readonly R[]
  columns: ColumnsType<R>
  rowKey: keyof R & string
  total: number
  page: number // zero-based, like the rest of the app
  pageSize: number
  onPageChange: (page: number, pageSize: number) => void
  sort?: readonly TableSort[]
  onSortChange?: (sort: TableSort[]) => void
  selectedKeys?: Key[]
  onSelectionChange?: (keys: Key[]) => void
  onRowClick?: (row: R) => void
}

// The table body is scrolled on its own so the header stays put. antd wants a pixel
// height for that, and the available height depends on the surrounding page, so measure it.
function useBodyHeight() {
  const ref = useRef<HTMLDivElement>(null)
  const [height, setHeight] = useState(0)
  useEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(([entry]) => setHeight(entry.contentRect.height))
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  return [ref, height] as const
}

// antd Table with the same server-side contract as the DataGrid wrapper: zero-based pages,
// a single sort column, row selection by key and a clickable row. Column widths are fixed,
// so the table scrolls sideways instead of squeezing the last column.
export function AntDataTable<R extends object>({
  rows,
  columns,
  rowKey,
  total,
  page,
  pageSize,
  onPageChange,
  sort,
  onSortChange,
  selectedKeys,
  onSelectionChange,
  onRowClick,
}: AntDataTableProps<R>) {
  const { t } = useTranslation()
  const [areaRef, bodyHeight] = useBodyHeight()

  const sortedColumns: ColumnsType<R> = columns.map((column) => {
    if (!column.sorter) return column
    const field = String(column.key ?? '')
    const active = sort?.find((s) => s.field === field)
    return { ...column, sortOrder: active ? (active.order === 'asc' ? 'ascend' as const : 'descend' as const) : null }
  })

  const handleChange: NonNullable<TableProps<R>['onChange']> = (paginationConfig, _filters, sorter, extra) => {
    if (extra.action === 'paginate') {
      const nextSize = paginationConfig.pageSize ?? pageSize
      onPageChange(nextSize === pageSize ? (paginationConfig.current ?? 1) - 1 : 0, nextSize)
      return
    }
    if (extra.action === 'sort' && onSortChange) {
      const first = (Array.isArray(sorter) ? sorter[0] : sorter) as SorterResult<R> | undefined
      const field = first?.columnKey == null ? '' : String(first.columnKey)
      onSortChange(field && first?.order ? [{ field, order: first.order === 'ascend' ? 'asc' : 'desc' }] : [])
    }
  }

  const scrollX = columns.reduce((sum, column) => sum + (typeof column.width === 'number' ? column.width : 120), 0)

  return (
    <div ref={areaRef} style={{ height: '100%', minHeight: 0 }}>
      <Table<R>
        size="middle"
        tableLayout="fixed"
        rowKey={rowKey}
        columns={sortedColumns}
        dataSource={rows as R[]}
        onChange={handleChange}
        scroll={{ x: scrollX, y: bodyHeight > 0 ? Math.max(bodyHeight - 108, 160) : undefined }}
        pagination={{
          current: page + 1,
          pageSize,
          total,
          showSizeChanger: true,
          pageSizeOptions: PAGE_SIZE_OPTIONS.map(String),
          showTotal: (count) => t('common.pagination.total', { total: count, defaultValue: `共 ${count} 条` }),
        }}
        rowSelection={
          onSelectionChange
            ? { selectedRowKeys: selectedKeys, onChange: (keys) => onSelectionChange(keys) }
            : undefined
        }
        onRow={
          onRowClick
            ? (row) => ({
                onClick: (event) => {
                  if (!shouldIgnoreRowClick(event)) onRowClick(row)
                },
                style: { cursor: 'pointer' },
              })
            : undefined
        }
        locale={{
          emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('common.message.noRecords')} />,
        }}
      />
    </div>
  )
}

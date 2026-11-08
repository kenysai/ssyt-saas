import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Empty, Table } from 'antd'
import type { TableProps } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import type { SorterResult } from 'antd/es/table/interface'
import { useTranslation } from 'react-i18next'
import type { Key } from 'react'
import { PAGE_SIZE_OPTIONS } from '../pageSize'
import { shouldIgnoreRowClick } from '@/utils/rowClick'
import { cx, sxClass } from '@/ui'

export interface TableSort {
  field: string
  order: 'asc' | 'desc'
}

interface AntDataTableProps<R> {
  rows: readonly R[]
  columns: ColumnsType<R>
  rowKey: string | ((row: R) => Key)
  total: number
  page: number // zero-based, like the rest of the app
  pageSize: number
  onPageChange: (page: number, pageSize: number) => void
  sort?: readonly TableSort[]
  onSortChange?: (sort: TableSort[]) => void
  selectedKeys?: Key[]
  onSelectionChange?: (keys: Key[]) => void
  onRowClick?: (row: R, event: React.MouseEvent) => void
  loading?: boolean
  emptyText?: ReactNode
  // Rows that cannot be selected at all (the checkbox is rendered disabled).
  isRowSelectable?: (row: R) => boolean
  // Explicit body row height in pixels, for the few tables whose cells carry two text lines.
  rowHeight?: number
  // Let long text wrap onto a second line and the row grow, instead of truncating it.
  wrapCells?: boolean
  // Arrays rendered below the table get their own paging, so the table hides its pager.
  hideFooter?: boolean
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
  loading,
  emptyText,
  isRowSelectable,
  rowHeight,
  wrapCells,
  hideFooter,
}: AntDataTableProps<R>) {
  const { t } = useTranslation()
  const [areaRef, bodyHeight] = useBodyHeight()

  const sortedColumns: ColumnsType<R> = columns.map((column) => {
    const dataIndex = 'dataIndex' in column ? column.dataIndex : undefined
    const field = column.key != null ? String(column.key) : typeof dataIndex === 'string' ? dataIndex : undefined
    // Every cell carries the field it shows, the way the grid tagged them, so callers' tests and
    // deep links can name a column without relying on the order of the cells.
    const onCell: ColumnsType<R>[number]['onCell'] = field
      ? (record, index) => ({ 'data-field': field, ...(column.onCell?.(record, index) ?? {}) })
      : column.onCell
    if (!column.sorter) return { ...column, onCell }
    const sortField = String(column.key ?? '')
    const active = sort?.find((s) => s.field === sortField)
    return { ...column, onCell, sortOrder: active ? (active.order === 'asc' ? 'ascend' as const : 'descend' as const) : null }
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
  const rowHeightClass = rowHeight
    ? sxClass({ [`& .ant-table-tbody > tr > td`]: { height: rowHeight, paddingTop: 6, paddingBottom: 6 } })
    : undefined
  const wrapClass = wrapCells
    ? sxClass({ [`& .ant-table-tbody > tr > td`]: { whiteSpace: 'normal', overflowWrap: 'anywhere' } })
    : undefined

  return (
    <div ref={areaRef} className={cx(rowHeightClass, wrapClass)} style={{ height: '100%', minHeight: 0 }}>
      <Table<R>
        size="middle"
        tableLayout="fixed"
        rowKey={rowKey}
        columns={sortedColumns}
        dataSource={rows as R[]}
        loading={loading}
        onChange={handleChange}
        scroll={{ x: scrollX, y: bodyHeight > 0 ? Math.max(bodyHeight - 108, 160) : undefined }}
        pagination={hideFooter ? false : {
          current: page + 1,
          pageSize,
          total,
          showSizeChanger: {
            // antd draws no label next to the size selector, and the specs (and screen readers) need a
            // name for it. Plain numbers keep the option labels equal to the values.
            'aria-label': t('common.pagination.rowsPerPage', { defaultValue: '每页行数' }),
            options: PAGE_SIZE_OPTIONS.map((value) => ({ value, label: String(value) })),
          },
          showTotal: (count) => t('common.pagination.total', { total: count, defaultValue: `共 ${count} 条` }),
        }}
        rowSelection={
          onSelectionChange
            ? {
                selectedRowKeys: selectedKeys,
                onChange: (keys) => onSelectionChange(keys),
                getCheckboxProps: isRowSelectable ? (row: R) => ({ disabled: !isRowSelectable(row) }) : undefined,
              }
            : undefined
        }
        // The grid numbered its rows, and callers' tests find the data rows by that number.
        onRow={(row, index) => ({
          'data-rowindex': index,
          ...(onRowClick
            ? {
                onClick: (event: React.MouseEvent) => {
                  if (!shouldIgnoreRowClick(event)) onRowClick(row, event)
                },
                style: { cursor: 'pointer' },
              }
            : {}),
        })}
        locale={{
          // While the first page is on its way the spinner speaks for itself; the "no records" text
          // under it would read as an answer the table does not have yet.
          emptyText: loading ? null : (emptyText ?? <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('common.message.noRecords')} />),
        }}
      />
    </div>
  )
}

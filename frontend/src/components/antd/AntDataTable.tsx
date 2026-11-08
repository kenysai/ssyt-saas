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
// height for that, and the available height depends on the surrounding page, so measure it; the
// width tells us whether the declared column widths actually fit the panel.
function useAreaSize() {
  const ref = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState({ width: 0, height: 0 })
  useEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(([entry]) => setSize({ width: entry.contentRect.width, height: entry.contentRect.height }))
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  return [ref, size] as const
}

// A row is 48px: an 8× step, tall enough for a 24px tag and short enough that 9 rows plus the pager
// still fit a 900px screen. A table that needs two lines asks for its own height.
const ROW_HEIGHT = 48
// Overflow this small is a scrollbar drawn for a few pixels of chrome; shrink the columns instead.
const FIT_TOLERANCE = 160

// antd Table with the same server-side contract as the DataGrid wrapper: zero-based pages,
// a single sort column, row selection by key and a clickable row. Column widths are fixed; a small
// overflow is absorbed by the columns, a large one scrolls sideways.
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
  const [areaRef, area] = useAreaSize()
  const bodyHeight = area.height

  const widthOf = (column: ColumnsType<R>[number]) => (typeof column.width === 'number' ? column.width : 120)
  const declaredWidth = columns.reduce((sum, column) => sum + widthOf(column), 0)
  // Only ever shrink (never stretch), and only when the overflow is small: a table with genuinely more
  // columns than the panel can hold keeps its horizontal scroll.
  const overflow = declaredWidth - area.width
  const fit = area.width > 0 && overflow > 0 && overflow <= FIT_TOLERANCE ? area.width / declaredWidth : 1

  const sortedColumns: ColumnsType<R> = columns.map((column) => {
    const dataIndex = 'dataIndex' in column ? column.dataIndex : undefined
    const field = column.key != null ? String(column.key) : typeof dataIndex === 'string' ? dataIndex : undefined
    // Every cell carries the field it shows, the way the grid tagged them, so callers' tests and
    // deep links can name a column without relying on the order of the cells.
    const onCell: ColumnsType<R>[number]['onCell'] = field
      ? (record, index) => ({ 'data-field': field, ...(column.onCell?.(record, index) ?? {}) })
      : column.onCell
    const width = fit < 1 ? Math.floor(widthOf(column) * fit) : column.width
    if (!column.sorter) return { ...column, width, onCell }
    const sortField = String(column.key ?? '')
    const active = sort?.find((s) => s.field === sortField)
    return { ...column, width, onCell, sortOrder: active ? (active.order === 'asc' ? 'ascend' as const : 'descend' as const) : null }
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

  const scrollX = columns.reduce((sum, column) => sum + Math.floor(widthOf(column) * fit), 0)
  // One row height for every list table, and numbers in a column line up (tabular figures), which they
  // do not in a proportional face.
  const bodyClass = sxClass({
    '& .ant-table-tbody > tr > td': {
      height: rowHeight ?? ROW_HEIGHT,
      ...(rowHeight ? { paddingTop: 6, paddingBottom: 6 } : {}),
      fontVariantNumeric: 'tabular-nums',
    },
  })
  const wrapClass = wrapCells
    ? sxClass({ [`& .ant-table-tbody > tr > td`]: { whiteSpace: 'normal', overflowWrap: 'anywhere' } })
    : undefined

  return (
    <div ref={areaRef} className={cx(bodyClass, wrapClass)} style={{ height: '100%', minHeight: 0 }}>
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

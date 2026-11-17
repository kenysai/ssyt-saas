import { useEffect, useRef, useState, type ReactNode, type ThHTMLAttributes } from 'react'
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
// A column can be dragged narrower than it was declared, but not below what its header can still say.
const MIN_COLUMN_WIDTH = 64

interface ResizableHeaderCellProps extends ThHTMLAttributes<HTMLTableCellElement> {
  resizeField?: string
  onResizeStart?: (field: string, event: React.PointerEvent<HTMLElement>) => void
}

// A grip on the right edge of every header cell, the way the MUI grid had one: antd's Table has no
// column resizing of its own, and the width of a column is a number this component owns.
function ResizableHeaderCell({ resizeField: field, onResizeStart, ...rest }: ResizableHeaderCellProps) {
  // A pinned column is `position: sticky` by class; an inline `relative` would unpin it and push the
  // last column out of the panel.
  const pinned = typeof rest.className === 'string' && rest.className.includes('ant-table-cell-fix')
  return (
    <th {...rest} style={{ ...rest.style, ...(pinned ? {} : { position: 'relative' }) }}>
      {rest.children}
      {field && onResizeStart && (
        <span
          aria-hidden="true"
          data-resize-field={field}
          onPointerDown={(event) => onResizeStart(field, event)}
          onClick={(event) => event.stopPropagation()}
          style={{ position: 'absolute', top: 0, right: -4, bottom: 0, width: 8, zIndex: 2, cursor: 'col-resize', touchAction: 'none' }}
        />
      )}
    </th>
  )
}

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

  // Widths the user dragged, by field, for as long as the page is open: a column keeps what it was
  // given until the page is reloaded, like the grid did.
  const [draggedWidths, setDraggedWidths] = useState<Record<string, number>>({})

  const fieldOf = (column: ColumnsType<R>[number]) => {
    const dataIndex = 'dataIndex' in column ? column.dataIndex : undefined
    return column.key != null ? String(column.key) : typeof dataIndex === 'string' ? dataIndex : undefined
  }
  const widthOf = (column: ColumnsType<R>[number]) => (typeof column.width === 'number' ? column.width : 120)
  const declaredWidth = columns.reduce((sum, column) => sum + widthOf(column), 0)
  // Only ever shrink (never stretch), and only when the overflow is small: a table with genuinely more
  // columns than the panel can hold keeps its horizontal scroll.
  const overflow = declaredWidth - area.width
  const fit = area.width > 0 && overflow > 0 && overflow <= FIT_TOLERANCE ? area.width / declaredWidth : 1
  // What a column measures right now: the width the user dragged, else the declared width after the
  // table has scaled itself to fit. A dragged column is left exactly as the user left it.
  const widthFor = (column: ColumnsType<R>[number]) => {
    const field = fieldOf(column)
    const dragged = field ? draggedWidths[field] : undefined
    if (dragged) return dragged
    return fit < 1 ? Math.floor(widthOf(column) * fit) : widthOf(column)
  }

  // A drag reads the width the column has at the moment it starts, so the pointer's first pixel does
  // not jump it, and listens on the window so the pointer may leave the header cell.
  const startResize = (field: string, event: React.PointerEvent<HTMLElement>) => {
    event.preventDefault()
    event.stopPropagation()
    const column = columns.find((candidate) => fieldOf(candidate) === field)
    if (!column) return
    const startX = event.clientX
    const startWidth = widthFor(column)
    const body = document.body
    const previousCursor = body.style.cursor
    const previousSelect = body.style.userSelect
    body.style.cursor = 'col-resize'
    body.style.userSelect = 'none'
    const onMove = (move: PointerEvent) => {
      const next = Math.max(MIN_COLUMN_WIDTH, Math.round(startWidth + move.clientX - startX))
      setDraggedWidths((current) => ({ ...current, [field]: next }))
    }
    const onUp = () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      body.style.cursor = previousCursor
      body.style.userSelect = previousSelect
    }
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
  }

  const sortedColumns: ColumnsType<R> = columns.map((column) => {
    const field = fieldOf(column)
    // Every cell carries the field it shows, the way the grid tagged them, so callers' tests and
    // deep links can name a column without relying on the order of the cells.
    const onCell: ColumnsType<R>[number]['onCell'] = field
      ? (record, index) => ({ 'data-field': field, ...(column.onCell?.(record, index) ?? {}) })
      : column.onCell
    const width = widthFor(column)
    const ownHeaderCell = column.onHeaderCell
    const onHeaderCell: ColumnsType<R>[number]['onHeaderCell'] = field
      ? (header, index) => ({
          ...ownHeaderCell?.(header, index),
          resizeField: field,
          onResizeStart: startResize,
        }) as ResizableHeaderCellProps
      : ownHeaderCell
    if (!column.sorter) return { ...column, width, onCell, onHeaderCell }
    const sortField = String(column.key ?? '')
    const active = sort?.find((s) => s.field === sortField)
    return { ...column, width, onCell, onHeaderCell, sortOrder: active ? (active.order === 'asc' ? 'ascend' as const : 'descend' as const) : null }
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

  const scrollX = columns.reduce((sum, column) => sum + widthFor(column), 0)
  // What the body leaves for the rest of the table: the header (45), the pager (28) and the 16px between them. The
  // pager has no margin below it (see bodyClass), so the area ends where the pager ends.
  const CHROME_HEIGHT = 45 + 28 + 16
  const scrollY = bodyHeight > 0 ? Math.max(bodyHeight - CHROME_HEIGHT, 160) : undefined
  // One row height for every list table, and numbers in a column line up (tabular figures), which they
  // do not in a proportional face.
  const bodyClass = sxClass({
    // A cell never lets its content reach the next column: a long name, a list of departments or a chip that
    // grows wider than its column used to be drawn over the neighbouring cell. Columns whose content is plain
    // text also ellipsise (antd's `ellipsis`); the ones that carry controls keep their own layout, and this
    // clip is the backstop for them.
    '& .ant-table-tbody > tr > td, & .ant-table-thead > tr > th': { overflow: 'hidden' },
    // A header never wraps. A title that does not fit its column used to fold onto a second line (with its sort
    // arrows) and lift the whole header row from 45px to 64px, and which pages did it depended on the window
    // width, because the columns are scaled to fit (FIT_TOLERANCE). One line, cut with an ellipsis, keeps the header
    // row the same height on every table.
    '& .ant-table-thead > tr > th': { whiteSpace: 'nowrap' },
    '& .ant-table-thead .ant-table-column-sorters': { flexWrap: 'nowrap' },
    '& .ant-table-thead .ant-table-column-title': { overflow: 'hidden', textOverflow: 'ellipsis' },
    // scroll.y is only a ceiling for the body: with a few rows the body shrinks and the pager rides up the
    // page. Pinning a floor at the same height keeps the body the size of the area, so the pager stays
    // at the bottom whatever the row count. The floor is the body's *empty* space when the rows are few, which is
    // why clipping it (see the box below) costs no rows: the analysis tab's cards are as tall as their rows, and
    // only the blank part of the body is what used to hang past their edge.
    '& .ant-table-body': { minHeight: 'var(--table-body-height)' },
    // The pager sits flush with the bottom of its area. antd gives it 16px above and below, and the one below stacked
    // on the panel's own 16px, so a table ended 36px from the card's edge while the filter row began 17px from it.
    // The page margin is the panel's alone (AppLayout); nothing inside adds to it.
    '& .ant-table-pagination.ant-pagination': { marginBottom: 0 },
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
    <div
      ref={areaRef}
      className={cx(bodyClass, wrapClass)}
      // `overflow: hidden` because the floor below (`--table-body-height`) is a floor, not a ceiling for a table that
      // is handed a container shorter than it asked for: in a card whose height its own content decides, the body
      // kept its 160px minimum and painted 113px past the card's edge, over the gap and over the next card.
      style={{ height: '100%', minHeight: 0, overflow: 'hidden', ['--table-body-height' as string]: scrollY ? `${scrollY}px` : 'auto' }}
    >
      <Table<R>
        size="middle"
        tableLayout="fixed"
        components={{ header: { cell: ResizableHeaderCell } }}
        rowKey={rowKey}
        columns={sortedColumns}
        dataSource={rows as R[]}
        loading={loading}
        onChange={handleChange}
        scroll={{ x: scrollX, y: scrollY }}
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

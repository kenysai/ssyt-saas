import { useCallback, useEffect, useMemo, useState, type Key, type ReactNode } from 'react'
import type {
  GridColDef,
  GridPaginationModel,
  GridRenderCellParams,
  GridRowId,
  GridRowParams,
  GridRowSelectionModel,
  GridSortModel,
  GridValidRowModel,
} from '@mui/x-data-grid'
import type { SxProps, Theme } from '@mui/material'
import type { ColumnsType } from 'antd/es/table'
import { useTranslation } from 'react-i18next'
import { Box, Text, sxClass, type Sx } from '@/ui'
import { PAGE_SIZE_OPTIONS } from './pageSize'
import { AntDataTable } from './antd/AntDataTable'
import type { TableSort } from './antd/AntDataTable'

const svgClass = sxClass({ width: 40, height: 40, color: 'grey.300' })

function EmptyRowsOverlay({ label }: { label: string }) {
  return (
    <Box
      data-testid="empty-rows-overlay"
      sx={{
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        height: '100%',
        py: 5,
        gap: 1,
        color: 'text.disabled',
        userSelect: 'none',
      }}
    >
      <svg viewBox="0 0 48 48" fill="none" aria-hidden="true" className={svgClass}>
        <rect x="8" y="10" width="32" height="28" rx="4" stroke="currentColor" strokeWidth="1.75" />
        <path d="M8 18H40" stroke="currentColor" strokeWidth="1.75" />
        <path d="M15 25H27" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
        <path d="M15 31H22" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
      </svg>
      <Text variant="body2" component="span" color="text.secondary">
        {label}
      </Text>
    </Box>
  )
}

interface DataTableProps<R extends GridValidRowModel> {
  rows: readonly R[]
  columns: readonly GridColDef<R>[]
  loading?: boolean
  getRowId?: (row: R) => GridRowId
  rowCount?: number
  paginationMode?: 'client' | 'server'
  paginationModel?: GridPaginationModel
  onPaginationModelChange?: (model: GridPaginationModel) => void
  sortingMode?: 'client' | 'server'
  sortModel?: GridSortModel
  onSortModelChange?: (model: GridSortModel) => void
  initialState?: { pagination?: { paginationModel?: Partial<GridPaginationModel> } }
  onRowClick?: (params: GridRowParams<R>, event: React.MouseEvent) => void
  rowHeight?: number
  rowSelectionModel?: GridRowSelectionModel
  onRowSelectionModelChange?: (model: GridRowSelectionModel) => void
  checkboxSelection?: boolean
  pageSizeOptions?: readonly number[]
  isRowSelectable?: (params: GridRowParams<R>) => boolean
  localeText?: { noRowsLabel?: string }
  // Grid props with no antd counterpart. They are accepted so the call sites stay valid
  // until each page moves to `AntDataTable`; `hideFooter` hides the pagination bar.
  hideFooter?: boolean
  disableColumnMenu?: boolean
  columnHeaderHeight?: number
  getRowHeight?: () => number | 'auto'
  slots?: { noRowsOverlay?: () => ReactNode }
  sx?: SxProps<Theme>
}

// Compares two cell values the way the grid did: numbers by value, text by locale and digits.
function compareValues(a: unknown, b: unknown): number {
  if (a == null && b == null) return 0
  if (a == null) return -1
  if (b == null) return 1
  if (typeof a === 'number' && typeof b === 'number') return a - b
  return String(a).localeCompare(String(b), undefined, { numeric: true })
}

const isBlank = (value: unknown) => value == null || value === ''

const asStyleObject = (sx: SxProps<Theme> | undefined): Record<string, unknown> | undefined => {
  if (!sx || typeof sx === 'function') return undefined
  return (Array.isArray(sx) ? Object.assign({}, ...sx.filter((part) => typeof part === 'object')) : sx) as Record<string, unknown>
}

// Shared table used by every list page.
//
// It keeps the call-site shape the pages already use (grid column definitions, zero-based
// pages, `{ type, ids }` selection) and renders antd's Table underneath, so a page keeps
// working while it is migrated component by component. New code should use
// `components/antd/AntDataTable` directly with native antd column definitions.
export function DataTable<R extends GridValidRowModel>(props: DataTableProps<R>) {
  const { t } = useTranslation()
  const {
    rows,
    columns,
    loading,
    getRowId,
    rowCount,
    paginationMode = 'client',
    paginationModel,
    onPaginationModelChange,
    sortingMode = 'client',
    sortModel,
    onSortModelChange,
    initialState,
    onRowClick,
    rowHeight,
    rowSelectionModel,
    onRowSelectionModelChange,
    checkboxSelection,
    isRowSelectable,
    localeText,
    hideFooter,
    slots,
    sx,
  } = props

  const initialPageSize = initialState?.pagination?.paginationModel?.pageSize ?? PAGE_SIZE_OPTIONS[0]
  const [innerPage, setInnerPage] = useState<GridPaginationModel>({
    page: initialState?.pagination?.paginationModel?.page ?? 0,
    pageSize: initialPageSize,
  })
  const [innerSort, setInnerSort] = useState<GridSortModel>([])
  const [innerSelection, setInnerSelection] = useState<GridRowSelectionModel>({ type: 'include', ids: new Set() })

  const model = paginationModel ?? innerPage
  const sort = sortModel ?? innerSort
  const selection = rowSelectionModel ?? innerSelection

  const idOf = useCallback(
    (row: R): GridRowId => (getRowId ? getRowId(row) : ((row as { id?: GridRowId }).id ?? 0)),
    [getRowId],
  )

  const handlePageChange = (page: number, pageSize: number) => {
    const next = { page, pageSize }
    if (!paginationModel) setInnerPage(next)
    onPaginationModelChange?.(next)
  }

  const tableSort = useMemo<TableSort[]>(
    () => sort.flatMap((item) => (item?.sort ? [{ field: String(item.field), order: item.sort }] : [])),
    [sort],
  )

  // The grid stepped back by itself when the page it was on had been emptied by a reload
  // (a row deleted elsewhere shrinks the total). Without a server total there is nothing to
  // step back from, so only a counted list clamps.
  const lastPage = rowCount == null || rowCount === 0 ? 0 : Math.max(0, Math.ceil(rowCount / model.pageSize) - 1)
  useEffect(() => {
    if (paginationMode !== 'server' || rowCount == null) return
    if (model.page <= lastPage) return
    const next = { page: lastPage, pageSize: model.pageSize }
    if (!paginationModel) setInnerPage(next)
    onPaginationModelChange?.(next)
    // `handlePageChange` is rebuilt every render; the model and the total are what move.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [paginationMode, rowCount, model.page, model.pageSize, lastPage])

  const handleSortChange = (next: TableSort[]) => {
    const mapped: GridSortModel = next.map((item) => ({ field: item.field, sort: item.order }))
    if (!sortModel) setInnerSort(mapped)
    onSortModelChange?.(mapped)
  }

  const selectedKeys = useMemo(() => Array.from(selection.ids) as Key[], [selection])

  const handleSelectionChange = (keys: Key[]) => {
    const next: GridRowSelectionModel = { type: 'include', ids: new Set(keys as GridRowId[]) }
    if (!rowSelectionModel) setInnerSelection(next)
    onRowSelectionModelChange?.(next)
  }

  const antColumns = useMemo<ColumnsType<R>>(
    () =>
      columns.map((column) => {
        const field = column.field
        const valueOf = (row: R): unknown => {
          if (column.valueGetter) {
            // MUI's signature: (value, row, column, apiRef). Single-argument getters read the cell
            // value, two-argument ones read the row as well; nothing here destructures a params object.
            const getter = column.valueGetter as unknown as (...args: unknown[]) => unknown
            return getter((row as Record<string, unknown>)[field], row, column, null)
          }
          return (row as Record<string, unknown>)[field]
        }
        // The grid sorted locally only in client mode; a server-sorted table already arrives
        // in order, so its headers must not reorder the page in the browser.
        const sorter =
          column.sortable === false
            ? undefined
            : sortingMode === 'client'
              ? (a: R, b: R) => compareValues(valueOf(a), valueOf(b))
              : () => 0
        const rightAligned = column.align === 'right' || (column.align == null && column.type === 'number')
        return {
          key: field,
          dataIndex: field,
          title: column.headerName ?? field,
          // The grid tagged every cell with its field, and callers' tests read cells by it.
          onCell: () => ({ 'data-field': field }) as React.HTMLAttributes<HTMLElement>,
          width: column.width ?? column.minWidth,
          align: rightAligned ? ('right' as const) : column.align,
          // Custom cells carry buttons and chips and must not be clipped mid-control.
          ellipsis: !column.renderCell,
          sorter,
          sortDirections: ['ascend', 'descend'] as ('ascend' | 'descend')[],
          render: (_value: unknown, row: R): ReactNode => {
            const value = valueOf(row)
            const formatted = column.valueFormatter
              ? (column.valueFormatter as unknown as (...args: unknown[]) => ReactNode)(value, row, column, null)
              : value
            if (column.renderCell) {
              return column.renderCell({
                row,
                value,
                id: idOf(row),
                field,
                colDef: column,
                formattedValue: formatted,
              } as unknown as GridRenderCellParams<R>)
            }
            if (isBlank(formatted)) return ''
            return typeof formatted === 'boolean' ? String(formatted) : (formatted as ReactNode)
          },
        }
      }),
    [columns, idOf, sortingMode],
  )

  const noRowsLabel = localeText?.noRowsLabel ?? t('common.message.noRecords')
  const sxStyles = asStyleObject(sx)

  return (
    <Box className={sxStyles ? sxClass(sxStyles as Sx) : undefined} sx={{ height: '100%', minHeight: 0 }}>
      <AntDataTable<R>
        rows={rows}
        columns={antColumns}
        rowKey={(row) => idOf(row)}
        total={paginationMode === 'server' ? (rowCount ?? rows.length) : rows.length}
        page={model.page}
        pageSize={model.pageSize}
        onPageChange={handlePageChange}
        sort={tableSort}
        onSortChange={handleSortChange}
        selectedKeys={checkboxSelection ? selectedKeys : undefined}
        onSelectionChange={checkboxSelection ? handleSelectionChange : undefined}
        isRowSelectable={
          isRowSelectable ? (row: R) => isRowSelectable({ row, id: idOf(row) } as GridRowParams<R>) : undefined
        }
        onRowClick={
          onRowClick
            ? (row, event) => onRowClick({ row, id: idOf(row) } as GridRowParams<R>, event)
            : undefined
        }
        loading={loading}
        hideFooter={hideFooter}
        emptyText={slots?.noRowsOverlay ? slots.noRowsOverlay() : <EmptyRowsOverlay label={noRowsLabel} />}
        rowHeight={rowHeight}
      />
    </Box>
  )
}

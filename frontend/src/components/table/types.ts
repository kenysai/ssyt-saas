/* eslint-disable @typescript-eslint/no-explicit-any --
   Cell values and row models are row data whose shape each page decides for itself; the call sites
   (renderCell, valueGetter, valueFormatter) read and return them without narrowing. That is the
   vocabulary the list pages are written in, so the generic default stays `any`. */
import type { ReactNode } from 'react'
import type { SortOrder } from '@/utils/tableSort'

// The table vocabulary the list pages are written in.
//
// It used to come from MUI's data grid, which rendered the tables. antd renders them now
// (components/DataTable translates these definitions into antd columns), so the vocabulary lives
// here: same shape at the call sites, nothing left of the grid.
export type RowId = string | number

export type RowModel = { [key: string]: any }

export interface PaginationModel {
  page: number // zero-based, like the rest of the app
  pageSize: number
}

export interface SortItem {
  field: string
  sort?: SortOrder | null
}

export type SortModel = SortItem[]

// Only what the app selects by: `{ type: 'include', ids: new Set([1, 2]) }`.
export interface RowSelection {
  type: 'include' | 'exclude'
  ids: Set<RowId>
}

export interface RowParams<R extends RowModel = any> {
  row: R
  id: RowId
}

export interface RenderCellParams<R extends RowModel = any> {
  row: R
  value: any
  id: RowId
  field: string
  colDef: ColumnDef<R>
  formattedValue: any
}

export interface ColumnDef<R extends RowModel = any> {
  field: string
  headerName?: ReactNode
  width?: number
  minWidth?: number
  flex?: number
  // 'number' right-aligns the column; anything else is left as text.
  type?: 'string' | 'number' | 'boolean' | 'date' | 'dateTime'
  align?: 'left' | 'center' | 'right'
  // The header may align differently from its cells (a right-aligned number column has a centred title).
  headerAlign?: 'left' | 'center' | 'right'
  sortable?: boolean
  hide?: boolean
  description?: string
  renderCell?: (params: RenderCellParams<R>) => ReactNode
  // (cell value, row, column) — the grid passed an api reference fourth that nothing here reads.
  valueGetter?: (value: any, row: R, column: ColumnDef<R>, api?: unknown) => any
  valueFormatter?: (value: any, row: R, column: ColumnDef<R>, api?: unknown) => any
}

import { DataGrid, type DataGridProps, type GridValidRowModel } from '@mui/x-data-grid'
import type { SxProps, Theme } from '@mui/material'

// Shared DataGrid wrapper. Bakes in the repeated boilerplate (fill height,
// vertically-centered cells, no row-selection-on-click, default page sizes)
// so every table looks and behaves the same. All DataGrid props pass through;
// pass `sx` to extend (merged after the base styles). Generic over the row
// type so getRowId / callbacks keep full type inference.
const BASE_SX: SxProps<Theme> = {
  height: '100%',
  '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' },
}

export function DataTable<R extends GridValidRowModel>(props: DataGridProps<R>) {
  const { sx, pageSizeOptions, disableRowSelectionOnClick, ...rest } = props
  return (
    <DataGrid<R>
      disableRowSelectionOnClick={disableRowSelectionOnClick ?? true}
      pageSizeOptions={pageSizeOptions ?? [20, 50, 100]}
      {...rest}
      sx={sx ? [BASE_SX, ...(Array.isArray(sx) ? sx : [sx])] : BASE_SX}
    />
  )
}

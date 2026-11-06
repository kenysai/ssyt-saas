import { useMemo } from 'react'
import { DataGrid, useGridRootProps, type DataGridProps, type GridColDef, type GridRowParams, type GridValidRowModel } from '@mui/x-data-grid'
import { enUS, zhCN } from '@mui/x-data-grid/locales'
import { Box, Typography, type SxProps, type Theme } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { PAGE_SIZE_OPTIONS } from './pageSize'

function EmptyRowsOverlay() {
  const { t } = useTranslation()
  const rootProps = useGridRootProps()
  const rawLabel = rootProps.localeText?.noRowsLabel
  const label = !rawLabel || rawLabel === 'No rows' ? t('common.message.noRecords') : rawLabel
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
      <Box
        component="svg"
        viewBox="0 0 48 48"
        fill="none"
        aria-hidden="true"
        sx={{ width: 40, height: 40, color: 'grey.300' }}
      >
        <rect x="8" y="10" width="32" height="28" rx="4" stroke="currentColor" strokeWidth="1.75" />
        <path d="M8 18H40" stroke="currentColor" strokeWidth="1.75" />
        <path d="M15 25H27" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
        <path d="M15 31H22" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
      </Box>
      <Typography variant="body2" component="span" color="text.secondary">
        {label}
      </Typography>
    </Box>
  )
}

// Shared DataGrid wrapper. Bakes in the repeated boilerplate (fill height,
// vertically-centered cells, no row-selection-on-click, default page sizes,
// virtualization disabled so the right-sticky `actions` column is never unmounted
// during horizontal/vertical scrolling) so every table looks and behaves the same.
// All DataGrid props pass through; pass `sx` to extend (merged after the base styles).
// Generic over the row type so getRowId / callbacks keep full type inference.
const BASE_SX: SxProps<Theme> = {
  height: '100%',
  '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' },
  '& .MuiDataGrid-columnHeader:not([data-field="actions"])': {
    zIndex: 1,
  },
  '& .MuiDataGrid-columnHeader[data-field="actions"]': {
    position: 'sticky',
    right: 0,
    zIndex: 3,
    px: 1,
    bgcolor: 'grey.50',
    boxShadow: (theme) => `-1px 0 0 ${theme.palette.grey[100]}`,
  },
  '& .MuiDataGrid-cell[data-field="actions"]': {
    position: 'sticky',
    right: 0,
    zIndex: 2,
    px: 1,
    bgcolor: 'background.paper',
    boxShadow: (theme) => `-1px 0 0 ${theme.palette.grey[100]}`,
  },
  '& .MuiDataGrid-row:hover .MuiDataGrid-cell[data-field="actions"]': {
    bgcolor: 'grey.50',
  },
  '& .MuiDataGrid-row.Mui-selected .MuiDataGrid-cell[data-field="actions"]': {
    bgcolor: '#F1F0FE',
  },
  '& .MuiDataGrid-row.Mui-selected:hover .MuiDataGrid-cell[data-field="actions"]': {
    bgcolor: '#EAE8FD',
  },
}

// When a table has an `actions` column and every other column is fixed-width, the row can be
// narrower than the grid viewport, leaving `position: sticky; right: 0` right after the last
// data column instead of at the right edge of the table. Give the column before `actions`
// `flex: 1` (preserving its width as `minWidth` for horizontal scrolling on narrow viewports).
function ensureFlexBeforeActions<R extends GridValidRowModel>(columns: readonly GridColDef<R>[]): readonly GridColDef<R>[] {
  const actionsIdx = columns.findIndex((c) => c.field === 'actions')
  const needsFallbackFlex =
    actionsIdx > 0 && !columns.some((c, idx) => idx !== actionsIdx && c.flex != null && c.flex > 0)
  const targetIdx = needsFallbackFlex ? actionsIdx - 1 : -1

  return columns.map((col, idx) => {
    if (col.field === 'actions') {
      return col.resizable === false ? col : { ...col, resizable: false }
    }
    if (idx === targetIdx) {
      return { ...col, flex: 1, minWidth: col.minWidth ?? col.width ?? 120, width: undefined }
    }
    const minWidth = col.minWidth ?? Math.min(col.width ?? 64, 64)
    return col.minWidth != null ? col : { ...col, minWidth }
  })
}

// Ignore row clicks when the user selected text to copy or clicked an interactive element inside the row.
function shouldIgnoreRowClick(event: React.MouseEvent<HTMLElement>): boolean {
  const selection = typeof window !== 'undefined' ? window.getSelection?.()?.toString().trim() : ''
  if (selection) return true
  const target = event.target as HTMLElement | null
  if (!target) return false
  return Boolean(
    target.closest(
      'button, a, input, textarea, select, [role="button"], [role="menuitem"], [role="checkbox"], [data-field="actions"]',
    ),
  )
}

export function DataTable<R extends GridValidRowModel>(props: DataGridProps<R>) {
  const { t, i18n } = useTranslation()
  const {
    sx,
    columns,
    pageSizeOptions,
    disableRowSelectionOnClick,
    disableRowSelectionExcludeModel,
    disableVirtualization,
    onRowClick,
    slots,
    localeText,
    ...rest
  } = props
  const gridLocale = (i18n.language?.startsWith('en') ? enUS : zhCN).components.MuiDataGrid.defaultProps.localeText
  const mergedLocaleText = useMemo(
    () => ({
      ...gridLocale,
      // The grid's own "no rows" text differs from the app's; the custom overlay below shows this one.
      noRowsLabel: t('common.message.noRecords'),
      ...localeText,
    }),
    [gridLocale, localeText, t],
  )
  const handleRowClick: DataGridProps<R>['onRowClick'] = onRowClick
    ? (params: GridRowParams<R>, event, details) => {
        if (shouldIgnoreRowClick(event)) return
        onRowClick(params, event, details)
      }
    : undefined
  const clickableSx: SxProps<Theme> | undefined = onRowClick ? { '& .MuiDataGrid-row': { cursor: 'pointer' } } : undefined
  const mergedSx: SxProps<Theme> = [
    BASE_SX,
    ...(clickableSx ? [clickableSx] : []),
    ...(sx ? (Array.isArray(sx) ? sx : [sx]) : []),
  ]
  return (
    <DataGrid<R>
      disableVirtualization={disableVirtualization ?? true}
      disableRowSelectionOnClick={disableRowSelectionOnClick ?? true}
      disableRowSelectionExcludeModel={disableRowSelectionExcludeModel ?? true}
      pageSizeOptions={pageSizeOptions ?? PAGE_SIZE_OPTIONS}
      columns={ensureFlexBeforeActions(columns)}
      onRowClick={handleRowClick}
      localeText={mergedLocaleText}
      slots={{ noRowsOverlay: EmptyRowsOverlay, noResultsOverlay: EmptyRowsOverlay, ...slots }}
      {...rest}
      sx={mergedSx}
    />
  )
}



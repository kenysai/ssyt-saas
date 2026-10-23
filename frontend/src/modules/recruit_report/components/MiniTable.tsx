import { Box } from '@mui/material'
import type { GridColDef, GridValidRowModel } from '@mui/x-data-grid'
import { useTranslation } from 'react-i18next'
import { DataTable } from '@/components'

interface MiniTableProps<R extends GridValidRowModel> {
  rows: R[]
  columns: GridColDef<R>[]
  getRowId: (row: R) => string | number
  testId?: string
}

// A table that sits inside a report (a block among others, not the page's own list): as tall as its rows, up to a
// limit, and scrolling inside beyond it, so the page around it is not taken over by a long table. No paging.
export function MiniTable<R extends GridValidRowModel>({ rows, columns, getRowId, testId }: MiniTableProps<R>) {
  const { t } = useTranslation()
  const height = Math.min(Math.max(48 + 44 * rows.length, 150), 440)
  return (
    <Box sx={{ height }} data-testid={testId}>
      <DataTable<R>
        rows={rows}
        columns={columns}
        getRowId={getRowId}
        hideFooter
        rowHeight={44}
        columnHeaderHeight={44}
        localeText={{ noRowsLabel: t('recruitReport.empty.table') }}
      />
    </Box>
  )
}

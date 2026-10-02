import { ReactNode } from 'react'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TableContainer,
  Paper,
  Typography,
  Box,
  Chip,
  Tooltip,
} from '@mui/material'
import { useTranslation } from 'react-i18next'

interface Column<T> {
  key: keyof T | string
  label: string
  width?: number
  align?: 'left' | 'right' | 'center'
  // Column value type depends on the (possibly dotted) key, so callers annotate it themselves.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  render?: (value: any, row: T) => ReactNode
}

interface ReportTableProps<T> {
  columns: Column<T>[]
  data: T[]
  emptyMessage?: string
  stickyHeader?: boolean
  onRowClick?: (row: T) => void
  maxHeight?: number | string
}

export function ReportTable<T extends object>({
  columns,
  data,
  emptyMessage,
  stickyHeader = false,
  onRowClick,
  maxHeight,
}: ReportTableProps<T>) {
  const { t } = useTranslation()
  const emptyMsg = emptyMessage ?? t('report.table.noData')

  const getValue = (row: T, key: keyof T | string): unknown => {
    if (typeof key === 'string' && key.includes('.')) {
      const keys = key.split('.')
      let value: unknown = row
      for (const k of keys) {
        value = (value as Record<string, unknown> | null | undefined)?.[k]
      }
      return value
    }
    return row[key as keyof T]
  }

  const defaultRender = (value: unknown): ReactNode => {
    if (value === null || value === undefined) return '-'
    if (typeof value === 'boolean') return value ? t('common.bool.yes') : t('common.bool.no')
    if (typeof value === 'number') return value.toLocaleString()
    if (typeof value === 'object') return JSON.stringify(value)
    return String(value)
  }

  return (
    <TableContainer
      component={Paper}
      variant="outlined"
      elevation={0}
      sx={{
        maxHeight: maxHeight,
        border: '1px solid #E0E0EA',
        borderRadius: '12px',
        bgcolor: '#FFFFFF',
      }}
    >
      <Table
        stickyHeader={stickyHeader}
        size="small"
        sx={{
          '& .MuiTableCell-head': {
            bgcolor: '#F0F0F5',
            fontSize: '0.75rem',
            fontWeight: 600,
            color: '#6E6E73',
            borderBottom: '1px solid #E0E0EA',
          },
          '& .MuiTableCell-body': {
            fontSize: '0.8125rem',
            borderBottom: '1px solid #EBEBF0',
          },
          '& .MuiTableBody-root .MuiTableRow-root:last-child .MuiTableCell-body': {
            borderBottom: 'none',
          },
          '& .MuiTableBody-root .MuiTableRow-root:hover': {
            bgcolor: '#F8F8FC',
          },
        }}
      >
        <TableHead>
          <TableRow>
            {columns.map((col) => (
              <TableCell
                key={String(col.key)}
                width={col.width}
                align={col.align || 'left'}
              >
                {col.label}
              </TableCell>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {data.length === 0 ? (
            <TableRow>
              <TableCell colSpan={columns.length} align="center" sx={{ py: 4 }}>
                <Typography color="text.secondary">{emptyMsg}</Typography>
              </TableCell>
            </TableRow>
          ) : (
            data.map((row, index) => (
              <TableRow
                key={index}
                onClick={() => onRowClick?.(row)}
                sx={{ cursor: onRowClick ? 'pointer' : 'default' }}
              >
                {columns.map((col) => {
                  const value = getValue(row, col.key)
                  const content = col.render ? col.render(value, row) : defaultRender(value)
                  return (
                    <TableCell key={String(col.key)} align={col.align || 'left'}>
                      {content}
                    </TableCell>
                  )
                })}
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
    </TableContainer>
  )
}

export function renderStatus(status: string, t?: (key: string, opts?: Record<string, unknown>) => string): ReactNode {
  const colors: Record<string, 'success' | 'warning' | 'error' | 'info' | 'default'> = {
    active: 'success',
    inactive: 'warning',
    pending: 'warning',
    completed: 'success',
    cancelled: 'error',
    on_hold: 'warning',
    open: 'success',
    closed: 'error',
    draft: 'default',
    filled: 'success',
  }
  const label = t
    ? t(`report.table.status.${status}`, { defaultValue: status })
    : status
  return <Chip label={label} color={colors[status] || 'default'} size="small" />
}

export function renderPercent(value: number, target: number = 100): ReactNode {
  const percent = Math.round((value / target) * 100)
  const color = percent === 100 ? 'success.main' : percent > 100 ? 'warning.main' : 'error.main'
  return (
    <Tooltip title={`${value}%`}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
        <Typography variant="body2" color={color}>
          {percent}%
        </Typography>
      </Box>
    </Tooltip>
  )
}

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

interface Column<T> {
  key: keyof T | string
  label: string
  width?: number
  align?: 'left' | 'right' | 'center'
  render?: (value: any, row: T) => ReactNode
}

interface ReportTableProps<T> {
  columns: Column<T>[]
  data: T[]
  emptyMessage?: string
  stickyHeader?: boolean
  onRowClick?: (row: T) => void
}

export function ReportTable<T extends Record<string, any>>({
  columns,
  data,
  emptyMessage = '暂无数据',
  stickyHeader = true,
  onRowClick,
}: ReportTableProps<T>) {
  const getValue = (row: T, key: keyof T | string): any => {
    if (typeof key === 'string' && key.includes('.')) {
      const keys = key.split('.')
      let value: any = row
      for (const k of keys) {
        value = value?.[k]
      }
      return value
    }
    return row[key as keyof T]
  }

  const defaultRender = (value: any): ReactNode => {
    if (value === null || value === undefined) return '-'
    if (typeof value === 'boolean') return value ? '是' : '否'
    if (typeof value === 'number') return value.toLocaleString()
    if (typeof value === 'object') return JSON.stringify(value)
    return String(value)
  }

  return (
    <TableContainer component={Paper} sx={{ maxHeight: stickyHeader ? 600 : undefined }}>
      <Table stickyHeader={stickyHeader} size="small">
        <TableHead>
          <TableRow>
            {columns.map((col) => (
              <TableCell
                key={String(col.key)}
                width={col.width}
                align={col.align || 'left'}
                sx={{ fontWeight: 'bold', bgcolor: 'background.default' }}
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
                <Typography color="text.secondary">{emptyMessage}</Typography>
              </TableCell>
            </TableRow>
          ) : (
            data.map((row, index) => (
              <TableRow
                key={index}
                hover={!!onRowClick}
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

export function renderStatus(status: string): ReactNode {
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
  const labels: Record<string, string> = {
    active: '活跃',
    inactive: '非活跃',
    pending: '待定',
    completed: '已完成',
    cancelled: '已取消',
    on_hold: '暂停',
    open: '开放',
    closed: '已关闭',
    draft: '草稿',
    filled: '已满',
  }
  return <Chip label={labels[status] || status} color={colors[status] || 'default'} size="small" />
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

import { ReactNode } from 'react'
import { Box, Chip, Tooltip, Typography } from '@mui/material'

// Cell renderers for ReportTable columns. Kept out of ReportTable.tsx so that
// file only exports components (react-refresh/only-export-components).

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

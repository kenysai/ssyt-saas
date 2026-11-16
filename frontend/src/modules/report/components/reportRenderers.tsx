import type { ReactNode } from 'react'
import { Tag, Tooltip } from 'antd'
import { Box, Text } from '@/ui'

// Cell renderers for ReportTable columns. Kept out of ReportTable.tsx so that
// file only exports components (react-refresh/only-export-components).

export function renderStatus(status: string, t?: (key: string, opts?: Record<string, unknown>) => string): ReactNode {
  // MUI's chip colours in antd's tag names: `info` is `processing` there, the rest are the same words.
  const colors: Record<string, 'success' | 'warning' | 'error' | 'processing' | 'default'> = {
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
  return <Tag color={colors[status] || 'default'}>{label}</Tag>
}

export function renderPercent(value: number, target: number = 100): ReactNode {
  const percent = Math.round((value / target) * 100)
  const color = percent === 100 ? 'success.main' : percent > 100 ? 'warning.main' : 'error.main'
  return (
    <Tooltip title={`${value}%`}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
        <Text variant="body2" color={color}>
          {percent}%
        </Text>
      </Box>
    </Tooltip>
  )
}

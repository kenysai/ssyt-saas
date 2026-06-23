import { Chip, ChipProps } from '@mui/material'

const statusColors: Record<string, ChipProps['color']> = {
  active: 'success',
  inactive: 'default',
  pending: 'warning',
  resigned: 'error',
  open: 'success',
  closed: 'default',
  draft: 'warning',
  archived: 'error',
}

const statusLabels: Record<string, string> = {
  active: '在职',
  inactive: '已停用',
  pending: '待入职',
  resigned: '已离职',
  open: '开放',
  closed: '已关闭',
  draft: '草稿',
  archived: '已归档',
}

interface StatusChipProps {
  status: string
  label?: string
  size?: 'small' | 'medium'
}

export function StatusChip({ status, label, size = 'small' }: StatusChipProps) {
  return (
    <Chip
      label={label || statusLabels[status] || status}
      color={statusColors[status] || 'default'}
      size={size}
    />
  )
}

// WeCom status chip
const wecomStatusMap: Record<number, { label: string; color: ChipProps['color'] }> = {
  1: { label: '已激活', color: 'success' },
  2: { label: '已禁用', color: 'error' },
  4: { label: '未激活', color: 'warning' },
  5: { label: '已退出', color: 'default' },
}

interface WeComStatusChipProps {
  status: number
  size?: 'small' | 'medium'
}

export function WeComStatusChip({ status, size = 'small' }: WeComStatusChipProps) {
  const info = wecomStatusMap[status] || { label: '未知', color: 'default' }
  return <Chip label={info.label} color={info.color} size={size} />
}

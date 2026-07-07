import { Chip, ChipProps } from '@mui/material'
import { useTranslation } from 'react-i18next'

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

interface StatusChipProps {
  status: string
  label?: string
  size?: 'small' | 'medium'
}

export function StatusChip({ status, label, size = 'small' }: StatusChipProps) {
  const { t } = useTranslation()
  const defaultLabel = t(`status.${status}`, { defaultValue: status })
  return (
    <Chip
      label={label || defaultLabel}
      color={statusColors[status] || 'default'}
      size={size}
    />
  )
}

const wecomStatusKeys: Record<number, { key: string; color: ChipProps['color'] }> = {
  1: { key: 'status.wecom.activated', color: 'success' },
  2: { key: 'status.wecom.disabled', color: 'error' },
  4: { key: 'status.wecom.notActivated', color: 'warning' },
  5: { key: 'status.wecom.exited', color: 'default' },
}

interface WeComStatusChipProps {
  status: number
  size?: 'small' | 'medium'
}

export function WeComStatusChip({ status, size = 'small' }: WeComStatusChipProps) {
  const { t } = useTranslation()
  const info = wecomStatusKeys[status] || { key: 'status.wecom.unknown', color: 'default' as const }
  return <Chip label={t(info.key)} color={info.color} size={size} />
}

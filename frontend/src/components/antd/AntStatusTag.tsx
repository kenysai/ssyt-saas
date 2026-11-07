import { Tag } from 'antd'
import { useTranslation } from 'react-i18next'

const statusColors: Record<string, string> = {
  active: 'success',
  inactive: 'default',
  pending: 'warning',
  resigned: 'error',
  open: 'success',
  closed: 'default',
  draft: 'warning',
  archived: 'error',
}

interface StatusTagProps {
  status: string
  label?: string
}

export function StatusTag({ status, label }: StatusTagProps) {
  const { t } = useTranslation()
  return <Tag color={statusColors[status] || 'default'}>{label || t(`status.${status}`, { defaultValue: status })}</Tag>
}

const wecomStatusKeys: Record<number, { key: string; color: string }> = {
  1: { key: 'status.wecom.activated', color: 'success' },
  2: { key: 'status.wecom.disabled', color: 'error' },
  4: { key: 'status.wecom.notActivated', color: 'warning' },
  5: { key: 'status.wecom.exited', color: 'default' },
}

export function WeComStatusTag({ status }: { status: number }) {
  const { t } = useTranslation()
  const info = wecomStatusKeys[status] || { key: 'status.wecom.unknown', color: 'default' }
  return <Tag color={info.color}>{t(info.key)}</Tag>
}

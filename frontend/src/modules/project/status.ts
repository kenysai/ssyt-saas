import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

// A project's status reads the same everywhere: its label from the translations, its tone for tags, and which
// status may follow which. Kept in one place so the list, the page and the drawer cannot disagree.
export const PROJECT_STATUS_COLORS: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  pending: 'default',
  active: 'primary',
  completed: 'success',
  cancelled: 'error',
  on_hold: 'warning',
}

// The same tones as antd tags name them.
const TAG_COLORS: Record<string, string> = {
  default: 'default',
  primary: 'blue',
  secondary: 'purple',
  info: 'processing',
  warning: 'warning',
  error: 'error',
  success: 'success',
}

export const tagColor = (tone: string | undefined) => TAG_COLORS[tone ?? 'default'] ?? 'default'

export const STATUS_TRANSITIONS: Record<string, string[]> = {
  pending: ['active', 'cancelled'],
  active: ['completed', 'on_hold', 'cancelled'],
  on_hold: ['active', 'cancelled'],
  completed: [],
  cancelled: ['pending'],
}

export function useProjectStatusText(): Record<string, string> {
  const { t } = useTranslation()
  return useMemo(() => ({
    pending: t('project.status.pending'),
    active: t('project.status.active'),
    completed: t('project.status.completed'),
    cancelled: t('project.status.cancelled'),
    on_hold: t('project.status.onHold'),
  }), [t])
}

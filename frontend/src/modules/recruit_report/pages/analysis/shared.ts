import type { TFunction } from 'i18next'
import type { ExportType, GroupBy, RangeParams } from '../../api'

// What the five blocks of the analysis tab share: the window, the way to export, the way to ask again.
export interface BlockProps {
  range: RangeParams
  // reads the "refresh" flag at the moment a query runs
  isFresh: () => boolean
  onExport: (type: ExportType, params: object) => void
  exporting: boolean
  onRetry: () => void
}

// A group's name: a round shows as "Round 2" ("4 or more" for the last), the others are the names the server sends.
export function groupLabel(t: TFunction, groupBy: GroupBy, group: { key: string; label: string }): string {
  if (groupBy === 'round') return group.key === '4' ? t('recruitReport.label.round4Plus') : t('recruitReport.label.round', { round: group.key })
  return group.label || '—'
}

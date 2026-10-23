import type { TFunction } from 'i18next'
import { ARCHIVE_MAX_BYTES, type ArchiveBatch, type ArchiveItem, type ArchiveRecord } from './api'
import { formatDate } from './utils'

// How long an imported batch is kept. The server's default for an import without a retention is three years; "for good" is
// 0 days on an import and null on an edit.
export type RetentionKey = 'forever' | 'year1' | 'year2' | 'year3' | 'year5'

export const RETENTION_OPTIONS: { key: RetentionKey; days: number }[] = [
  { key: 'forever', days: 0 },
  { key: 'year1', days: 365 },
  { key: 'year2', days: 730 },
  { key: 'year3', days: 1095 },
  { key: 'year5', days: 1825 },
]

export const DEFAULT_RETENTION: RetentionKey = 'year3'

export const retentionDays = (key: RetentionKey): number => RETENTION_OPTIONS.find((o) => o.key === key)?.days ?? 0

// The two kinds of file the library takes.
export const isArchiveFile = (name: string) => /\.(xlsx|csv)$/i.test(name)

export const archiveFileTooBig = (file: File) => file.size > ARCHIVE_MAX_BYTES

// "kept for good", "until 2029-10-23" or "expired" for the retention column of a batch.
export function retentionText(t: TFunction, b: Pick<ArchiveBatch, 'expires_at' | 'expired'>): string {
  if (b.expired) return t('recruit.archiveLib.retention.expired')
  if (!b.expires_at) return t('recruit.archiveLib.retention.forever')
  return t('recruit.archiveLib.retention.until', { date: formatDate(b.expires_at) })
}

// What a hit card shows of a row of the browse list.
export function toArchiveRecord(item: ArchiveItem): ArchiveRecord {
  return { id: item.id, source_sheet: item.source_sheet, name: item.name, data: item.data, created_at: item.created_at }
}

// Whether two lists hold the same columns, whatever their order.
export function sameColumns(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((x) => b.includes(x))
}

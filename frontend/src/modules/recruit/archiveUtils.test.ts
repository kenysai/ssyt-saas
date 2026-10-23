import { describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { ARCHIVE_MAX_BYTES, type ArchiveItem } from './api'
import { DEFAULT_RETENTION, RETENTION_OPTIONS, archiveFileTooBig, isArchiveFile, retentionDays, retentionText, sameColumns, toArchiveRecord } from './archiveUtils'

const t = i18n.t.bind(i18n)

describe('retention', () => {
  it('offers for good, one, two, three and five years, and defaults to three years (the server\'s default too)', () => {
    expect(RETENTION_OPTIONS.map((o) => o.days)).toEqual([0, 365, 730, 1095, 1825])
    expect(retentionDays(DEFAULT_RETENTION)).toBe(1095)
    expect(retentionDays('forever')).toBe(0)
  })
  it('words a batch as kept for good, kept until a day, or expired', () => {
    expect(retentionText(t, { expires_at: null, expired: false })).toBe('长期保留')
    expect(retentionText(t, { expires_at: '2029-10-23T00:00:00Z', expired: false })).toMatch(/^保留至 2029-10-2\d$/)
    expect(retentionText(t, { expires_at: '2020-01-01T00:00:00Z', expired: true })).toBe('已过期')
    // an expired batch is told as expired even when it would have had no end
    expect(retentionText(t, { expires_at: null, expired: true })).toBe('已过期')
  })
})

describe('the file of the library', () => {
  it('takes .xlsx and .csv, whatever the case, and nothing else', () => {
    for (const ok of ['a.xlsx', 'A.XLSX', 'b.csv', 'c.d.CSV']) expect(isArchiveFile(ok), ok).toBe(true)
    for (const bad of ['a.xls', 'a.xlsx.exe', 'a.pdf', 'xlsx', 'a.csv.txt']) expect(isArchiveFile(bad), bad).toBe(false)
  })
  it('is too big above the limit of the server, and not at it', () => {
    expect(archiveFileTooBig({ size: ARCHIVE_MAX_BYTES } as File)).toBe(false)
    expect(archiveFileTooBig({ size: ARCHIVE_MAX_BYTES + 1 } as File)).toBe(true)
  })
})

describe('helpers', () => {
  it('turns a row of the browse list into the record a card shows', () => {
    const item: ArchiveItem = { id: 4, name: '张三', phone_raw: '13800000000', source_sheet: 's', data: { a: 1 }, batch_id: 'b', created_at: '2026-01-01T00:00:00Z' }
    expect(toArchiveRecord(item)).toEqual({ id: 4, name: '张三', source_sheet: 's', data: { a: 1 }, created_at: '2026-01-01T00:00:00Z' })
  })
  it('compares two lists of columns whatever their order', () => {
    expect(sameColumns(['a', 'b'], ['b', 'a'])).toBe(true)
    expect(sameColumns(['a'], ['a', 'b'])).toBe(false)
    expect(sameColumns([], [])).toBe(true)
  })
})

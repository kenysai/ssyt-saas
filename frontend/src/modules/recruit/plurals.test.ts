import { describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { poolAgeLabel } from './poolUtils'

// The English wording of the pool and the history library counts people, batches and records: one of them must not
// read "1 people" or "1 batches" (the _one / _other keys, as recruit.label.daysAgo has).
describe('English plurals of the pool and the history library', () => {
  const t = i18n.getFixedT('en')
  const cases: [string, Record<string, unknown>, string, string][] = [
    ['recruit.pool.find.matched', {}, '1 person matches', '2 people match'],
    ['recruit.pool.find.scopeNote', {}, '1 person of the pool is within', '2 people of the pool are within'],
    ['recruit.pool.find.confirmTitle', { job: 'J' }, 'Activate 1 person to "J"?', 'Activate 2 people to "J"?'],
    ['recruit.pool.find.confirmCount', {}, '1 person', '2 people'],
    ['recruit.pool.find.resultCount', {}, 'the 1 person', 'the 2 people'],
    ['recruit.pool.find.limitSelectedFirst', { max: 50 }, '1 person shown', '2 people shown'],
    ['recruit.archiveLib.expiredNote', {}, '1 batch has expired', '2 batches have expired'],
    ['recruit.archiveLib.batch.deleted', {}, '1 record deleted', '2 records deleted'],
    ['recruit.archiveLib.batch.deleteConfirm', { file: 'f' }, 'its 1 record?', 'its 2 records?'],
    ['recruit.archiveLib.import.purged', {}, '1 expired batch was cleared', '2 expired batches were cleared'],
    ['recruit.archiveLib.purge.confirm', {}, '1 expired batch and all of its records', '2 expired batches and all of their records'],
    ['recruit.archiveLib.hiddenNote', {}, '1 more item is', '2 more items are'],
    ['recruit.intake.dedup.archiveCount', {}, '1 interview record in', '2 interview records in'],
    ['recruit.intake.archive.title', {}, '(1 record)', '(2 records)'],
    ['recruit.intake.batchLog.file_archive_hit', { name: 'n' }, '1 record in', '2 records in'],
  ]
  it.each(cases)('%s counts one and many', (key, extra, one, many) => {
    expect(t(key, { ...extra, count: 1 })).toContain(one)
    expect(t(key, { ...extra, count: 2 })).toContain(many)
  })

  it('says "Saved 1 day", not "Saved 1 days"', () => {
    const reserved = new Date(Date.now() - 36 * 3600 * 1000).toISOString()
    expect(poolAgeLabel(t, reserved)).toBe('Saved 1 day')
    expect(poolAgeLabel(t, new Date(Date.now() - 3 * 24 * 3600 * 1000).toISOString())).toBe('Saved 3 days')
  })

  it('keeps the Chinese wording (no plural forms there)', () => {
    const zh = i18n.getFixedT('zh')
    expect(zh('recruit.pool.find.matched', { count: 1 })).toContain('1')
    expect(poolAgeLabel(zh, new Date(Date.now() - 3 * 24 * 3600 * 1000).toISOString())).toBe('存了 3 天')
  })
})

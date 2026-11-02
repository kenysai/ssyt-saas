import { describe, expect, it, vi } from 'vitest'
import { QueryClient } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { invalidateAssignmentQueries, joinErrorMessage } from './mutations'

const t = ((key: string, opts?: Record<string, string>) => (opts?.project ? `${key}:${opts.project}` : key)) as unknown as TFunction

describe('invalidateAssignmentQueries', () => {
  it('refreshes the allocation, employee and project screens', () => {
    const qc = new QueryClient()
    const spy = vi.spyOn(qc, 'invalidateQueries')
    invalidateAssignmentQueries(qc)
    expect(spy.mock.calls.map((c) => c[0]?.queryKey)).toEqual([['allocations'], ['employees'], ['projects']])
  })
})

describe('joinErrorMessage', () => {
  it('names the ended assignment the new period clashes with', () => {
    const e = { response: { data: { error: { details: { reason: 'overlaps_ended_assignment', project: '甲项目', join_date: '2024-01-01', end_date: '2024-06-30' } } } } }
    expect(joinErrorMessage(e, t)).toBe('allocation.remove.overlapsEnded:甲项目')
  })

  it('falls back to the join failure text for any other error', () => {
    expect(joinErrorMessage(new Error('x'), t)).toBe('allocation.toast.joinFailed')
  })
})

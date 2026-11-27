import { describe, expect, it } from 'vitest'
import type { ApiResponse } from '@/api/types'
import type { CandidateListItem, Page } from './api'
import { EMPTY_BOARD_FILTER, KANBAN_STATUSES, bucketByStatus, filterBoard, withStatus } from './kanbanUtils'

let seq = 0
const cand = (over: Partial<CandidateListItem> = {}): CandidateListItem =>
  ({ id: ++seq, name: `候选人${seq}`, phone: `1380000${String(seq).padStart(4, '0')}`, current_status: '待审', ai_match_score: 0, job_id: 7, project_team_id: 1, ...over }) as CandidateListItem

describe('the stages of the board', () => {
  it('are the pipeline from "to review" to "waiting to start", with rejected candidates off it', () => {
    expect(KANBAN_STATUSES).toEqual(['待审', '待约面', '面试中', '待录用', '待入职'])
  })
})

describe('filterBoard', () => {
  const a = cand({ name: '张三', phone: '13811112222', job_id: 7, project_team_id: 1 })
  const b = cand({ name: '李四', phone: '13933334444', job_id: 8, project_team_id: 2 })
  const c = cand({ name: '王五', phone: '13855556666', job_id: null, project_team_id: null })

  it('lets everyone through without a filter', () => {
    expect(filterBoard([a, b, c], EMPTY_BOARD_FILTER)).toEqual([a, b, c])
  })

  it('narrows to a team, to a vacancy, and to a name or phone number', () => {
    expect(filterBoard([a, b, c], { ...EMPTY_BOARD_FILTER, teamId: '2' })).toEqual([b])
    expect(filterBoard([a, b, c], { ...EMPTY_BOARD_FILTER, jobId: '7' })).toEqual([a])
    expect(filterBoard([a, b, c], { ...EMPTY_BOARD_FILTER, keyword: '李' })).toEqual([b])
    expect(filterBoard([a, b, c], { ...EMPTY_BOARD_FILTER, keyword: ' 5555 ' })).toEqual([c])
  })

  it('applies all of them together, and a candidate without a vacancy or team is not "of" one', () => {
    expect(filterBoard([a, b, c], { teamId: '1', jobId: '7', keyword: '张' })).toEqual([a])
    expect(filterBoard([a, b, c], { teamId: '1', jobId: '8', keyword: '' })).toEqual([])
    expect(filterBoard([c], { ...EMPTY_BOARD_FILTER, jobId: 'null' })).toEqual([]) // "null" is not a vacancy
  })
})

describe('bucketByStatus', () => {
  it('has a bucket for every stage, also an empty one, and leaves other stages off the board', () => {
    const buckets = bucketByStatus([cand({ current_status: '面试中' }), cand({ current_status: '已入职' }), cand({ current_status: '淘汰' }), cand({ current_status: '待入职' })])
    expect(Object.keys(buckets)).toEqual(KANBAN_STATUSES)
    expect(buckets['面试中']).toHaveLength(1)
    expect(buckets['待审']).toEqual([])
    // rejected and hired candidates have no column: they are off the board rather than in one
    expect(buckets['淘汰']).toBeUndefined()
    expect(buckets['待入职']).toHaveLength(1)
    expect(Object.values(buckets).flat()).toHaveLength(2)
  })

  it('orders "to review" by the AI score, highest first, and the others as the server sent them', () => {
    const low = cand({ current_status: '待审', ai_match_score: 40 })
    const high = cand({ current_status: '待审', ai_match_score: 90 })
    const none = cand({ current_status: '待审', ai_match_score: 0 })
    const first = cand({ current_status: '待约面', ai_match_score: 10 })
    const second = cand({ current_status: '待约面', ai_match_score: 99 })
    const buckets = bucketByStatus([low, none, high, first, second])
    expect(buckets['待审']).toEqual([high, low, none])
    expect(buckets['待约面']).toEqual([first, second])
  })
})

describe('withStatus', () => {
  const page = (items: CandidateListItem[]): ApiResponse<Page<CandidateListItem>> => ({ success: true, data: { items, total: items.length, page: 1, page_size: 500 } })

  it('moves one candidate and keeps everything else, without changing the answer it was given', () => {
    const a = cand({ current_status: '待审' })
    const b = cand({ current_status: '待审' })
    const before = page([a, b])
    const after = withStatus(before, a.id, '面试中')!
    expect(after.data.items.map((c) => c.current_status)).toEqual(['面试中', '待审'])
    expect(after.data.total).toBe(2)
    expect(before.data.items[0].current_status).toBe('待审')
  })

  it('leaves what is not a list answer as it is', () => {
    expect(withStatus(undefined, 1, '面试中')).toBeUndefined()
    const failed = { success: false, data: null } as unknown as ApiResponse<Page<CandidateListItem>>
    expect(withStatus(failed, 1, '面试中')).toBe(failed)
    const odd = { success: true, data: { no: 'items' } } as unknown as ApiResponse<Page<CandidateListItem>>
    expect(withStatus(odd, 1, '面试中')).toBe(odd)
  })

  it('does nothing for a candidate that is not in the list', () => {
    const a = cand()
    expect(withStatus(page([a]), 9999, '面试中')!.data.items).toEqual([a])
  })
})

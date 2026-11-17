import type { ApiResponse } from '@/api/types'
import type { CandidateListItem, CandidateStatus, Page } from './api'

// The board shows four stages of the pipeline; the later ones (hired, rejected) are not on it.
// 淘汰 is on the board as a destination of its own: a candidate used to disappear from the board the moment they were
// rejected, and the column is where they land instead. Moving one there needs a reason (see KanbanPage), which is why
// the drop opens the dialog rather than sending the move straight away.
export const KANBAN_STATUSES: CandidateStatus[] = ['待审', '待约面', '面试中', '待录用', '淘汰']
export const KANBAN_PAGE_SIZE = 500

// What the board has been narrowed to (an empty value is "all").
export interface BoardFilter {
  teamId: string
  jobId: string
  keyword: string
}

export const EMPTY_BOARD_FILTER: BoardFilter = { teamId: '', jobId: '', keyword: '' }

// The candidates the filter lets through: of the team, of the vacancy, and whose name or phone number holds the keyword.
export function filterBoard(items: CandidateListItem[], f: BoardFilter): CandidateListItem[] {
  const keyword = f.keyword.trim()
  return items.filter((c) => {
    if (f.jobId && (c.job_id == null || String(c.job_id) !== f.jobId)) return false
    if (f.teamId && (c.project_team_id == null || String(c.project_team_id) !== f.teamId)) return false
    if (keyword && !(c.name.includes(keyword) || (c.phone || '').includes(keyword))) return false
    return true
  })
}

// The candidates by stage. The first stage (to review) is ordered by the AI score, highest first; the others keep the
// order the server sent.
export function bucketByStatus(items: CandidateListItem[]): Record<string, CandidateListItem[]> {
  const buckets: Record<string, CandidateListItem[]> = Object.fromEntries(KANBAN_STATUSES.map((s) => [s, []]))
  for (const c of items) buckets[c.current_status]?.push(c)
  buckets['待审'].sort((a, b) => (b.ai_match_score || 0) - (a.ai_match_score || 0))
  return buckets
}

// The cached list answer with one candidate moved to another stage (the answer itself when it is not a list or the
// candidate is not in it). What the board shows while the server is still being asked.
export function withStatus(res: ApiResponse<Page<CandidateListItem>> | undefined, id: number, status: CandidateStatus): ApiResponse<Page<CandidateListItem>> | undefined {
  if (!res || res.success !== true || !Array.isArray(res.data?.items)) return res
  return { ...res, data: { ...res.data, items: res.data.items.map((c) => (c.id === id ? { ...c, current_status: status } : c)) } }
}

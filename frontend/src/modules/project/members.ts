import type { ProjectAssignment } from '@/modules/allocation/api'

// The team lists every stint, so each group of the table carries the name of its status.
export const MEMBER_STATUSES = ['active', 'planned', 'suspended', 'left'] as const

export const MEMBER_GROUP_LABEL: Record<(typeof MEMBER_STATUSES)[number], string> = {
  active: 'project.members.groupActive',
  planned: 'project.members.groupPlanned',
  suspended: 'project.members.groupSuspended',
  left: 'project.members.groupLeft',
}

// The team reads by 岗位, and inside a 岗位 the TL comes first, then the names. Names sort the Chinese way (by pinyin),
// and a member whose 岗位 is not set falls to the end instead of sorting ahead of everyone as an empty string.
export const POSITION_COLLATOR = new Intl.Collator('zh-Hans', { numeric: true })

export const byPositionThenTLThenName = (a: ProjectAssignment, b: ProjectAssignment) => {
  const positionA = a.employee?.position?.trim() ?? ''
  const positionB = b.employee?.position?.trim() ?? ''
  if (!positionA !== !positionB) return positionA ? -1 : 1
  const byPosition = POSITION_COLLATOR.compare(positionA, positionB)
  if (byPosition !== 0) return byPosition
  if (a.is_tl !== b.is_tl) return a.is_tl ? -1 : 1
  return POSITION_COLLATOR.compare(a.employee?.name ?? '', b.employee?.name ?? '')
}

// groupMembers splits the team by status, keeping the statuses in their fixed order and dropping empty ones.
export function groupMembers(members: ProjectAssignment[]) {
  return MEMBER_STATUSES
    .map((status) => ({ status, rows: members.filter((m) => m.status === status).sort(byPositionThenTLThenName) }))
    .filter((g) => g.rows.length > 0)
}

// positionSummaryOf counts the people of each 岗位 who are on the project today, in one line above the table.
export function positionSummaryOf(activeMembers: ProjectAssignment[], noPosition: string): [string, number][] {
  const counts = new Map<string, number>()
  for (const m of activeMembers) {
    const position = m.employee?.position?.trim() || noPosition
    counts.set(position, (counts.get(position) ?? 0) + 1)
  }
  return [...counts.entries()].sort((a, b) => b[1] - a[1] || POSITION_COLLATOR.compare(a[0], b[0]))
}

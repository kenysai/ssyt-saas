import { dateOnly } from '@/utils/date'

// Where a person stands against the 100% they are expected to be assigned: over it, with nothing at all, or somewhere
// under it. The dashboard counts the same three and links to the allocation page with ?state=.
export const ALLOCATION_STATES = ['over', 'idle', 'under'] as const
export type AllocationState = (typeof ALLOCATION_STATES)[number]

// The state of a total of current assignments; exactly 100 is no state ('ok').
export function allocationStateOf(total: number): AllocationState | 'ok' {
  if (total > 100) return 'over'
  if (total === 0) return 'idle'
  return total < 100 ? 'under' : 'ok'
}

// Whether an assignment is one the person holds today: a project they join later is not an allocation yet, so someone
// whose only assignment starts next year is idle now. The dashboard counts the same on the server.
export function isHeldOn(joinDate: string | null | undefined, today: string): boolean {
  return !joinDate || dateOnly(joinDate) <= today
}

// The state named in a URL parameter; anything else is no filter.
export function parseAllocationState(value: string | null): AllocationState | '' {
  return (ALLOCATION_STATES as readonly string[]).includes(value ?? '') ? (value as AllocationState) : ''
}

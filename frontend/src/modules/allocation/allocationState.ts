// Where a person stands against the 100% they are expected to be assigned: over it, with nothing at all, or somewhere
// under it. The server decides on which day and how (see allocation.StateOf): the dashboard counts the three, and the
// allocation page filters its rows by the state the server sent, so the two cannot disagree.
export const ALLOCATION_STATES = ['over', 'idle', 'under'] as const
export type AllocationState = (typeof ALLOCATION_STATES)[number]

// The state named in a URL parameter; anything else is no filter.
export function parseAllocationState(value: string | null): AllocationState | '' {
  return (ALLOCATION_STATES as readonly string[]).includes(value ?? '') ? (value as AllocationState) : ''
}

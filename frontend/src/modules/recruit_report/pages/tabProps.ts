import type { FunnelStageCode, RangeParams } from '../api'

// What the page hands each of its tabs.
export interface TabProps {
  // Opens a person's record; absent for a user who may not open candidates (names are then plain text).
  onOpenCandidate?: (id: number) => void
  // Opens the list behind a funnel figure; absent for the same user.
  onOpenFunnel?: (stage: FunnelStageCode, loss: boolean, range: RangeParams) => void
}

export type ReportTab = 'overview' | 'team' | 'daily' | 'weekly' | 'monthly' | 'analysis'

// The tabs the user may open: the efficiency table is for who holds recruit:report-hr only, and the daily report lists
// candidates with their phone numbers, so it is for who may view candidates (recruit:view) only.
export function visibleTabs(canHr: boolean, canView = true): ReportTab[] {
  const all: ReportTab[] = ['overview', 'team', 'daily', 'weekly', 'monthly', 'analysis']
  return all.filter((k) => (k !== 'team' || canHr) && (k !== 'daily' || canView))
}

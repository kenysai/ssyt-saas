export type ReportTab = 'overview' | 'team' | 'daily' | 'weekly' | 'monthly' | 'analysis'

// The tabs the user may open: the efficiency table is for who holds recruit:report-hr only.
export function visibleTabs(canHr: boolean): ReportTab[] {
  return canHr ? ['overview', 'team', 'daily', 'weekly', 'monthly', 'analysis'] : ['overview', 'daily', 'weekly', 'monthly', 'analysis']
}


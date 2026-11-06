import type { TFunction } from 'i18next'
import type { AllocationValidationResult } from './api'

type AllocationIssue = AllocationValidationResult['issues'][number]

// The API sends machine-readable issue types and an English message; the UI renders both in the
// active language. Messages fall back to the server text if a future issue type is unknown.
export function issueTypeLabel(t: TFunction, issueType: string): string {
  return issueType === 'over_allocated' || issueType === 'under_allocated'
    ? t(`allocation.issue.type.${issueType}`)
    : issueType
}

export function issueDescription(t: TFunction, issue: AllocationIssue): string {
  if (issue.month_count > 1 && issue.months?.length) {
    return t('allocation.issue.message.abnormal', { abnormal: issue.months.length, total: issue.month_count })
  }
  if (issue.issue_type === 'over_allocated' || issue.issue_type === 'under_allocated') {
    const kind = issue.issue_type === 'over_allocated' ? 'over' : 'under'
    return t(`allocation.issue.message.${kind}`, { pct: issue.total_pct })
  }
  return issue.message
}

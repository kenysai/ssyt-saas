import { describe, expect, it } from 'vitest'
import i18n from 'i18next'
import { issueDescription, issueTypeLabel } from './issueText'

const t = i18n.getFixedT('zh')

const issue = (extra: Record<string, unknown> = {}) => ({
  employee_id: 1,
  employee_name: '程祥',
  total_pct: 200,
  issue_type: 'over_allocated',
  message: 'Over-allocated: 200% (exceeds 100%)',
  month_count: 1,
  ...extra,
})

describe('allocation issue text', () => {
  it('labels the machine-readable issue types in Chinese and leaves unknown ones alone', () => {
    expect(issueTypeLabel(t, 'over_allocated')).toBe('超配')
    expect(issueTypeLabel(t, 'under_allocated')).toBe('不满配')
    expect(issueTypeLabel(t, 'new_issue')).toBe('new_issue')
  })

  it('writes a single-month allocation as a Chinese sentence', () => {
    expect(issueDescription(t, issue())).toBe('超配：200%（超过 100%）')
    expect(issueDescription(t, issue({ issue_type: 'under_allocated', total_pct: 80, message: 'Under-allocated: 80% (below 100%)' })))
      .toBe('不满配：80%（低于 100%）')
  })

  it('counts the abnormal months of a period instead of showing the server sentence', () => {
    expect(issueDescription(t, issue({
      issue_type: 'under_allocated',
      total_pct: 75,
      month_count: 3,
      message: 'Abnormal in 2 of 3 months',
      months: [
        { month: '2026-09', total_pct: 50, issue_type: 'under_allocated' },
        { month: '2026-10', total_pct: 0, issue_type: 'under_allocated' },
      ],
    }))).toBe('3 个月中有 2 个月异常')
  })

  it('falls back to the server text for an issue type it does not know', () => {
    expect(issueDescription(t, issue({ issue_type: 'new_issue', message: 'Something new' }))).toBe('Something new')
  })
})

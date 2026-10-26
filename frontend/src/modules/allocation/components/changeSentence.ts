import type { TFunction } from 'i18next'
import { formatDate, formatMonth } from '@/utils/date'
import type { AssignmentChangeLog } from '../api'

type Values = Record<string, unknown> | null | undefined

const num = (v: unknown): number | undefined => (typeof v === 'number' && Number.isFinite(v) ? v : undefined)
const text = (v: unknown): string | undefined => (typeof v === 'string' && v !== '' ? v : undefined)

// Value of a changed assignment field, as shown after "from" / "to".
function fieldValue(t: TFunction, key: string, v: unknown): string {
  if (v === null || v === undefined || v === '') return t('allocation.label.empty')
  if (key === 'allocation_pct' && typeof v === 'number') return `${v}%`
  if ((key === 'planned_leave' || key === 'planned_cert_date') && typeof v === 'string') return formatDate(v)
  return String(v)
}

// One sentence for one log row, in the user's language. The server stores only the changed values (before/after), so
// every sentence is built here; anything missing (rows rebuilt from older data carry less) just leaves its part out.
export function changeSentence(t: TFunction, row: AssignmentChangeLog): string {
  const before: Values = row.before
  const after: Values = row.after
  const employee = row.employee_name
  const project = row.project_name ?? t('allocation.label.noProject')
  const sep = t('allocation.message.change.separator')
  const date = row.effective_date ? formatDate(row.effective_date) : undefined
  const withParts = (head: string, parts: (string | undefined)[]) => {
    const rest = parts.filter((p): p is string => !!p)
    return rest.length ? head + sep + rest.join(sep) : head
  }

  switch (row.action) {
    case 'join': {
      const pct = num(after?.allocation_pct)
      const role = text(after?.role)
      const plannedLeave = text(after?.planned_leave)
      return withParts(t('allocation.message.change.join', { employee, project }), [
        pct !== undefined ? t('allocation.message.change.joinPct', { pct }) : undefined,
        date ? t('allocation.message.change.joinFrom', { date }) : undefined,
        role ? t('allocation.message.change.joinRole', { role }) : undefined,
        plannedLeave ? t('allocation.message.change.joinPlannedLeave', { date: formatDate(plannedLeave) }) : undefined,
        after?.via === 'employee_create' ? t('allocation.message.change.joinViaEmployee') : undefined,
      ])
    }
    case 'leave': {
      const leaveDate = text(after?.leave_date) ?? row.effective_date ?? undefined
      return withParts(t('allocation.message.change.leave', { employee, project }), [
        leaveDate ? t('allocation.message.change.leaveDate', { date: formatDate(leaveDate) }) : undefined,
      ])
    }
    case 'transfer': {
      const toProject = row.to_project_name ?? t('allocation.label.noProject')
      const pct = num(after?.move_pct)
      const keep = num(after?.keep_pct)
      const sentence = withParts(t('allocation.message.change.transfer', { employee, project, toProject }), [
        pct !== undefined ? t('allocation.message.change.transferPct', { pct }) : undefined,
        date ? t('allocation.message.change.transferFrom', { date }) : undefined,
      ])
      return keep ? sentence + t('allocation.message.change.transferKeep', { project, pct: keep }) : sentence
    }
    case 'withdraw': {
      const pct = num(before?.allocation_pct)
      return withParts(t('allocation.message.change.withdraw', { employee, project }), [
        pct !== undefined ? t('allocation.message.change.withdrawPct', { pct }) : undefined,
      ])
    }
    case 'rebalance': {
      const from = num(before?.allocation_pct)
      const to = num(after?.allocation_pct)
      const head =
        from !== undefined && to !== undefined
          ? t('allocation.message.change.rebalance', { employee, project, from, to })
          : t('allocation.message.change.rebalanceTo', { employee, project, to: to ?? '-' })
      return withParts(head, [
        date ? t('allocation.message.change.rebalanceFrom', { date }) : undefined,
        after?.split ? t('allocation.message.change.rebalanceSplit') : undefined,
      ])
    }
    case 'update': {
      const keys = Array.from(new Set([...Object.keys(before ?? {}), ...Object.keys(after ?? {})]))
      const changes = keys
        .map((key) =>
          t('allocation.message.change.updateField', {
            field: t(`allocation.label.assignmentField.${key}`, { defaultValue: key }),
            from: fieldValue(t, key, before?.[key]),
            to: fieldValue(t, key, after?.[key]),
          }),
        )
        .join(t('allocation.message.change.separator'))
      return t('allocation.message.change.update', { employee, project, changes })
    }
    case 'adjustment_create': {
      const month = formatMonth(text(after?.month) ?? row.effective_date)
      const to = num(after?.pct) ?? '-'
      const from = num(before?.pct)
      return from !== undefined
        ? t('allocation.message.change.adjustmentCreate', { employee, project, month, to, from })
        : t('allocation.message.change.adjustmentCreateNoOriginal', { employee, project, month, to })
    }
    case 'adjustment_approve':
      return t('allocation.message.change.adjustmentApprove', { employee, project, month: formatMonth(text(after?.month) ?? row.effective_date) })
    case 'remark':
      return row.project_name
        ? t('allocation.message.change.remark', { employee, project: row.project_name })
        : t('allocation.message.change.remarkPerson', { employee })
    default:
      return t('allocation.message.change.unknown', { employee, action: String(row.action) })
  }
}

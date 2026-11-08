import { Tag, Tooltip } from 'antd'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem, CandidateStatus } from '../api'
import { formatDateTime, reasonLabel, statusLabel } from '../utils'
import { Text } from '@/ui'

const STATUS_COLORS: Record<CandidateStatus, string> = {
  待审: 'default',
  待约面: 'purple',
  面试中: 'processing',
  待录用: 'blue',
  待入职: 'warning',
  已入职: 'success',
  淘汰: 'error',
}

interface CandidateStatusChipProps {
  candidate: Pick<
    CandidateListItem,
    'current_status' | 'rejection_reason' | 'rejection_note' | 'rejected_by_name' | 'rejected_at'
  >
}

// A candidate's stage. A rejected one also tells, on hover, why, by whom and when.
export function CandidateStatusChip({ candidate }: CandidateStatusChipProps) {
  const { t } = useTranslation()
  const status = candidate.current_status
  const chip = <Tag color={STATUS_COLORS[status] ?? 'default'}>{statusLabel(t, status)}</Tag>
  if (status !== '淘汰' || !candidate.rejection_reason) return chip
  return (
    <Tooltip
      title={
        <>
          <Text variant="caption" component="div">
            {t('recruit.label.rejectionReason', { reason: reasonLabel(t, candidate.rejection_reason) })}
          </Text>
          {candidate.rejection_note && (
            <Text variant="caption" component="div">
              {t('recruit.label.rejectionNote', { note: candidate.rejection_note })}
            </Text>
          )}
          <Text variant="caption" component="div">
            {[candidate.rejected_by_name, formatDateTime(candidate.rejected_at)].filter(Boolean).join(' · ')}
          </Text>
        </>
      }
    >
      {chip}
    </Tooltip>
  )
}

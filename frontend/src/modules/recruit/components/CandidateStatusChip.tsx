import { Tag, Tooltip } from 'antd'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem } from '../api'
import { formatDateTime, reasonLabel, statusLabel } from '../utils'
import { candidateStatusColor } from '../stageColors'
import { Text } from '@/ui'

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
  const chip = <Tag color={candidateStatusColor(status)}>{statusLabel(t, status)}</Tag>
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

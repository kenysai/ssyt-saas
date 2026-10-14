import { Chip, Tooltip, Typography, type ChipProps } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem, CandidateStatus } from '../api'
import { formatDateTime, reasonLabel, statusLabel } from '../utils'

const STATUS_COLORS: Record<CandidateStatus, ChipProps['color']> = {
  待审: 'default',
  待约面: 'secondary',
  面试中: 'info',
  待录用: 'primary',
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
  const chip = <Chip size="small" label={statusLabel(t, status)} color={STATUS_COLORS[status] ?? 'default'} />
  if (status !== '淘汰' || !candidate.rejection_reason) return chip
  return (
    <Tooltip
      title={
        <>
          <Typography variant="caption" component="div">
            {t('recruit.label.rejectionReason', { reason: reasonLabel(t, candidate.rejection_reason) })}
          </Typography>
          {candidate.rejection_note && (
            <Typography variant="caption" component="div">
              {t('recruit.label.rejectionNote', { note: candidate.rejection_note })}
            </Typography>
          )}
          <Typography variant="caption" component="div">
            {[candidate.rejected_by_name, formatDateTime(candidate.rejected_at)].filter(Boolean).join(' · ')}
          </Typography>
        </>
      }
    >
      {chip}
    </Tooltip>
  )
}

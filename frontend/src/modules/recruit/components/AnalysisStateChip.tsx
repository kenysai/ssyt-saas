import { Chip, CircularProgress, Tooltip, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { AnalysisStatus } from '../api'
import { codeMessage, stuckMinutes } from '../analysis'
import { scoreTone } from '../utils'

interface AnalysisStateChipProps {
  status: AnalysisStatus
  score: number
  // When the analysis was started (not when the candidate was entered: a re-analysis of an old candidate is not "stuck").
  startedAt: string | null
  // The code of the last failure (RECRUIT_AI_*), told on hover.
  error?: string | null
  // Puts the candidate back in the analysis queue. Without it the chip is only a label (the user cannot edit).
  onRetry?: () => void
  retrying?: boolean
}

// Where a candidate's AI analysis stands, in one chip: running (turning), stuck (running for minutes, the server restarts
// it by itself when its lease runs out), failed (with a retry), or the score.
export function AnalysisStateChip({ status, score, startedAt, error, onRetry, retrying }: AnalysisStateChipProps) {
  const { t } = useTranslation()

  if (status === 'analyzing') {
    const minutes = stuckMinutes(startedAt)
    if (minutes > 0) {
      return (
        <Tooltip title={t('recruit.intake.chip.stuckHint', { minutes })}>
          <Chip
            size="small"
            color="warning"
            variant="outlined"
            disabled={retrying}
            label={t(onRetry ? 'recruit.intake.chip.stuckRetry' : 'recruit.intake.chip.stuck', { minutes })}
            onClick={onRetry}
          />
        </Tooltip>
      )
    }
    return (
      <Chip
        size="small"
        color="primary"
        variant="outlined"
        icon={<CircularProgress size={12} aria-hidden />}
        label={t('recruit.status.analysisAnalyzing')}
      />
    )
  }

  if (status === 'failed') {
    const why = error ? codeMessage(t, error, '') : ''
    return (
      <Tooltip title={[t(onRetry ? 'recruit.intake.chip.failedHint' : 'recruit.intake.chip.failedHintReadOnly'), why].filter(Boolean).join(' ')}>
        <Chip
          size="small"
          color="error"
          variant="outlined"
          disabled={retrying}
          label={t(onRetry ? 'recruit.intake.chip.failedRetry' : 'recruit.status.analysisFailed')}
          onClick={onRetry}
        />
      </Tooltip>
    )
  }

  if (status === 'none') return <Typography variant="body2" color="text.secondary">-</Typography>

  return <Chip size="small" variant="outlined" color={scoreTone(score)} label={score} />
}

import { Spin, Tag, Tooltip } from 'antd'
import { useTranslation } from 'react-i18next'
import type { AnalysisStatus } from '../api'
import { codeMessage, stuckMinutes } from '../analysis'
import { scoreTone } from '../utils'
import { Text } from '@/ui'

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

const TAG_COLORS: Record<string, string> = {
  success: 'success',
  info: 'processing',
  warning: 'warning',
  error: 'error',
  default: 'default',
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
          <Tag
            color="warning"
            onClick={retrying ? undefined : onRetry}
            aria-disabled={retrying || undefined}
            style={{ cursor: retrying ? 'not-allowed' : undefined, opacity: retrying ? 0.5 : 1 }}
          >
            {t(onRetry ? 'recruit.intake.chip.stuckRetry' : 'recruit.intake.chip.stuck', { minutes })}
          </Tag>
        </Tooltip>
      )
    }
    return (
      <Tag color="processing" icon={<Spin size="small" aria-hidden />}>
        {t('recruit.status.analysisAnalyzing')}
      </Tag>
    )
  }

  if (status === 'failed') {
    const why = error ? codeMessage(t, error, '') : ''
    return (
      <Tooltip title={[t(onRetry ? 'recruit.intake.chip.failedHint' : 'recruit.intake.chip.failedHintReadOnly'), why].filter(Boolean).join(' ')}>
        <Tag
          color="error"
          onClick={retrying ? undefined : onRetry}
          aria-disabled={retrying || undefined}
          style={{ cursor: retrying ? 'not-allowed' : undefined, opacity: retrying ? 0.5 : 1 }}
        >
          {t(onRetry ? 'recruit.intake.chip.failedRetry' : 'recruit.status.analysisFailed')}
        </Tag>
      </Tooltip>
    )
  }

  if (status === 'none') return <Text variant="body2" color="text.secondary">-</Text>

  return <Tag color={TAG_COLORS[scoreTone(score)] ?? 'default'}>{score}</Tag>
}

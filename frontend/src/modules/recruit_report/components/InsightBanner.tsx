import { useState } from 'react'
import { Alert, Box, Button, Card, CardContent, Chip, CircularProgress, Typography } from '@mui/material'
import { AutoAwesome as SparkleIcon, History as HistoryIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { errorBodyMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/date'
import type { InsightPeriod } from '../api'
import { useInsight } from '../hooks'
import { InsightHistoryDialog } from './InsightHistoryDialog'
import { UnverifiedNote } from './UnverifiedNote'

interface InsightBannerProps {
  period: InsightPeriod
  start: string
  end: string
}

// The AI insight of a weekly or monthly report: a button that writes the paragraph and three suggestions about the
// period while the user watches, the versions kept so far, and, for an account that may not have one (its recruitment
// scope is not "all"), the reason instead of a button.
export function InsightBanner({ period, start, end }: InsightBannerProps) {
  const { t } = useTranslation()
  const { state, run, restricted, history, historyData } = useInsight(period, start, end)
  const [showHistory, setShowHistory] = useState(false)
  const running = state.phase === 'running'
  const done = state.phase === 'done'
  const failed = state.phase === 'error'
  const versions = historyData?.items.length ?? 0

  const label = running ? t('recruitReport.insight.generating') : done ? t('recruitReport.insight.regenerate') : failed ? t('recruitReport.action.retry') : t('recruitReport.insight.generate')
  const failure = failed ? (state.errorCode ? errorBodyMessage({ code: state.errorCode, message: '' }, t('recruitReport.insight.failed')) : state.errorMessage || t('recruitReport.insight.failed')) : ''

  return (
    <Card variant="outlined" sx={{ borderLeft: 4, borderLeftColor: 'primary.main' }} data-testid="insight-banner">
      <CardContent sx={{ '&:last-child': { pb: 2 } }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap', mb: 1 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <SparkleIcon color="primary" fontSize="small" />
            <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruitReport.insight.title')}</Typography>
            <Typography variant="caption" color="text.secondary">{t(`recruitReport.insight.period_${period}`)} · {start} → {end}</Typography>
          </Box>
          {!restricted && (
            <Box sx={{ display: 'flex', gap: 1 }}>
              <Button size="small" startIcon={<HistoryIcon />} disabled={versions === 0} onClick={() => setShowHistory(true)}>
                {t('recruitReport.insight.history')}
              </Button>
              <Button
                size="small"
                variant="outlined"
                disabled={running}
                startIcon={running ? <CircularProgress size={14} /> : <SparkleIcon />}
                onClick={() => run(done || (failed && state.forced))}
              >
                {label}
              </Button>
            </Box>
          )}
        </Box>

        {restricted ? (
          <Alert severity="info">{t('recruitReport.insight.restricted')}</Alert>
        ) : state.phase === 'idle' ? (
          <Typography variant="body2" color="text.secondary">{t('recruitReport.insight.idle', { span: t(`recruitReport.insight.span_${period}`) })}</Typography>
        ) : (
          <>
            {running && (
              <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 0.5 }}>
                {t(`recruitReport.insight.stage_${state.stage || 'open'}`, { defaultValue: t('recruitReport.insight.stage_open') })}
              </Typography>
            )}
            {failed ? (
              <Alert severity="error">{failure}</Alert>
            ) : (
              <>
                {state.degradedCode && (
                  <Alert severity="warning" sx={{ mb: 1 }}>{errorBodyMessage({ code: state.degradedCode, message: '' }, t('recruitReport.insight.failed'))}</Alert>
                )}
                <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', lineHeight: 1.9, minHeight: '3rem' }} data-testid="insight-text">
                  {state.text}
                  {running && <Box component="span" sx={{ ml: 0.25, opacity: 0.6 }}>▌</Box>}
                </Typography>
              </>
            )}
            {done && (
              <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', mt: 1 }}>
                <Chip size="small" color={state.usedAI ? 'primary' : 'default'} variant="outlined" label={state.usedAI ? t('recruitReport.insight.sourceAi') : t('recruitReport.insight.sourceLocal')} />
                {state.version !== null && <Typography variant="caption" color="text.secondary">{t('recruitReport.insight.version', { version: state.version })}</Typography>}
                {state.generatedAt && <Typography variant="caption" color="text.secondary">{formatDateTime(state.generatedAt)}</Typography>}
                {state.source === 'cache' && <Typography variant="caption" color="text.secondary">{t('recruitReport.insight.cacheHit')}</Typography>}
              </Box>
            )}
            {done && <UnverifiedNote numbers={state.unverified} />}
          </>
        )}
      </CardContent>
      {showHistory && <InsightHistoryDialog period={period} start={start} end={end} history={history} items={historyData?.items ?? []} onClose={() => setShowHistory(false)} />}
    </Card>
  )
}

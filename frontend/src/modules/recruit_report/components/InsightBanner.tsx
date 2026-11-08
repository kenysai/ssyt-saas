import { useState } from 'react'
import { Alert, Button, Spin, Tag } from 'antd'
import { HistoryOutlined as HistoryIcon, ThunderboltOutlined as SparkleIcon } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import palette from '@/theme/palette'
import { Box, Text } from '@/ui'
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

// The outlined panel of a card, with the theme's accent down its left edge.
const CARD = { border: '1px solid', borderColor: 'divider', borderLeft: 4, borderLeftColor: 'primary.main', borderRadius: '12px', p: 2 }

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
    <Box sx={CARD} data-testid="insight-banner">
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap', mb: 1 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          <SparkleIcon style={{ color: palette.primary.main }} aria-hidden />
          <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruitReport.insight.title')}</Text>
          <Text variant="caption" color="text.secondary">{t(`recruitReport.insight.period_${period}`)} · {start} → {end}</Text>
        </Box>
        {!restricted && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button size="small" icon={<HistoryIcon aria-hidden />} disabled={versions === 0} onClick={() => setShowHistory(true)}>
              {t('recruitReport.insight.history')}
            </Button>
            <Button
              size="small"
              disabled={running}
              icon={running ? <Spin size="small" /> : <SparkleIcon aria-hidden />}
              onClick={() => run(done || (failed && state.forced))}
            >
              {label}
            </Button>
          </Box>
        )}
      </Box>

      {restricted ? (
        <Alert type="info" showIcon title={t('recruitReport.insight.restricted')} />
      ) : state.phase === 'idle' ? (
        <Text variant="body2" color="text.secondary">{t('recruitReport.insight.idle', { span: t(`recruitReport.insight.span_${period}`) })}</Text>
      ) : (
        <>
          {running && (
            <Text variant="caption" color="text.secondary" component="div" sx={{ mb: 0.5 }}>
              {t(`recruitReport.insight.stage_${state.stage || 'open'}`, { defaultValue: t('recruitReport.insight.stage_open') })}
            </Text>
          )}
          {failed ? (
            <Alert type="error" showIcon title={failure} />
          ) : (
            <>
              {state.degradedCode && (
                <Alert type="warning" showIcon style={{ marginBottom: 8 }} title={errorBodyMessage({ code: state.degradedCode, message: '' }, t('recruitReport.insight.failed'))} />
              )}
              <Text variant="body2" sx={{ whiteSpace: 'pre-wrap', lineHeight: 1.9, minHeight: '3rem' }} data-testid="insight-text">
                {state.text}
                {running && <Box component="span" sx={{ ml: 0.25, opacity: 0.6 }}>▌</Box>}
              </Text>
            </>
          )}
          {done && (
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', mt: 1 }}>
              <Tag color={state.usedAI ? 'blue' : 'default'} variant="outlined">{state.usedAI ? t('recruitReport.insight.sourceAi') : t('recruitReport.insight.sourceLocal')}</Tag>
              {state.version !== null && <Text variant="caption" color="text.secondary">{t('recruitReport.insight.version', { version: state.version })}</Text>}
              {state.generatedAt && <Text variant="caption" color="text.secondary">{formatDateTime(state.generatedAt)}</Text>}
              {state.source === 'cache' && <Text variant="caption" color="text.secondary">{t('recruitReport.insight.cacheHit')}</Text>}
            </Box>
          )}
          {done && <UnverifiedNote numbers={state.unverified} />}
        </>
      )}
      {showHistory && <InsightHistoryDialog period={period} start={start} end={end} history={history} items={historyData?.items ?? []} onClose={() => setShowHistory(false)} />}
    </Box>
  )
}

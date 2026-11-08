import { useState } from 'react'
import { Alert, Button, Progress, Spin } from 'antd'
import { useTranslation } from 'react-i18next'
import { stageLabel, streamErrorText, streamPercent, type StreamKind, type StreamState } from '../analysis'
import { Box, Text } from '@/ui'

interface StreamProgressProps {
  kind: StreamKind
  state: StreamState
  // How many characters the model is expected to write; the bar is that share of what has arrived (never full early).
  expectedChars: number
}

// What a running AI stream shows: the stage it is at, a bar, the text the model has written so far (collapsible) and,
// when it ended in failure, why. The state comes from useIntakeStream.
export function StreamProgress({ kind, state, expectedChars }: StreamProgressProps) {
  const { t } = useTranslation()
  const [showText, setShowText] = useState(true)
  if (!state.busy && !state.stage) return null
  const percent = streamPercent(state, expectedChars)

  return (
    <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 2, mb: 1 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0 }}>
          {state.busy && <Spin size="small" aria-hidden />}
          <Text variant="body2" sx={{ fontWeight: 600 }} role="status">{stageLabel(t, kind, state)}</Text>
        </Box>
        <Text variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>
          {state.textLength > 0 && `${t('recruit.intake.progress.textLength', { count: state.textLength })} · `}
          {t('recruit.intake.progress.received', { count: state.totalLen })}
        </Text>
      </Box>
      <Progress percent={percent} size="small" status={state.failed ? 'exception' : 'active'} />
      {state.warnCode && <Alert type="warning" style={{ marginTop: 8 }} title={t('recruit.message.aiCleanFailed')} />}
      {state.failed && <Alert type="error" style={{ marginTop: 8 }} title={streamErrorText(t, state)} />}
      {(state.delta || state.busy) && (
        <Box sx={{ mt: 1 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <Text variant="caption" color="text.secondary">{t('recruit.intake.progress.liveOutput')}</Text>
            <Button size="small" onClick={() => setShowText((v) => !v)}>{t(showText ? 'recruit.intake.progress.collapse' : 'recruit.intake.progress.expand')}</Button>
          </Box>
          {showText && (
            <pre
              data-testid="stream-text"
              style={{
                margin: '4px 0 0',
                padding: 12,
                maxHeight: 176,
                overflow: 'auto',
                whiteSpace: 'pre-wrap',
                wordBreak: 'break-all',
                background: '#18181B',
                color: '#D1FAE5',
                fontSize: 11,
                lineHeight: 1.6,
                borderRadius: 6,
                fontFamily: 'monospace',
              }}
            >
              {state.delta || '...'}
            </pre>
          )}
        </Box>
      )}
    </Box>
  )
}

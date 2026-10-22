import { useState } from 'react'
import { Alert, Box, Button, CircularProgress, LinearProgress, Paper, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { stageLabel, streamErrorText, streamPercent, type StreamKind, type StreamState } from '../analysis'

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
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 2, mb: 1 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0 }}>
          {state.busy && <CircularProgress size={14} aria-hidden />}
          <Typography variant="body2" sx={{ fontWeight: 600 }} role="status">{stageLabel(t, kind, state)}</Typography>
        </Box>
        <Typography variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>
          {state.textLength > 0 && `${t('recruit.intake.progress.textLength', { count: state.textLength })} · `}
          {t('recruit.intake.progress.received', { count: state.totalLen })}
        </Typography>
      </Box>
      <LinearProgress variant="determinate" value={percent} color={state.failed ? 'error' : 'primary'} aria-label={t('recruit.intake.progress.bar')} />
      {state.warnCode && <Alert severity="warning" sx={{ mt: 1 }}>{t('recruit.message.aiCleanFailed')}</Alert>}
      {state.failed && <Alert severity="error" sx={{ mt: 1 }}>{streamErrorText(t, state)}</Alert>}
      {(state.delta || state.busy) && (
        <Box sx={{ mt: 1 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <Typography variant="caption" color="text.secondary">{t('recruit.intake.progress.liveOutput')}</Typography>
            <Button size="small" onClick={() => setShowText((v) => !v)}>{t(showText ? 'recruit.intake.progress.collapse' : 'recruit.intake.progress.expand')}</Button>
          </Box>
          {showText && (
            <Box component="pre" data-testid="stream-text" sx={{ m: 0, mt: 0.5, p: 1.5, maxHeight: 176, overflow: 'auto', whiteSpace: 'pre-wrap', wordBreak: 'break-all', bgcolor: 'grey.900', color: 'success.light', fontSize: 11, lineHeight: 1.6, borderRadius: 1, fontFamily: 'monospace' }}>
              {state.delta || '...'}
            </Box>
          )}
        </Box>
      )}
    </Paper>
  )
}

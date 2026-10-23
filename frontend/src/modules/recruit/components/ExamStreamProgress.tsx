import { useState } from 'react'
import { Alert, Box, Button, CircularProgress, LinearProgress, Paper, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { streamErrorText, streamPercent, type StreamState } from '../analysis'
import { EXPECTED_CHARS, examStageLabel, type ExamStreamKind } from '../examUtils'

interface ExamStreamProgressProps {
  kind: ExamStreamKind
  state: StreamState
}

// What a running exam stream (writing the paper, grading it) shows: the stage, a bar, the text the model has written so far
// (collapsible) and, when it ended in failure, why. The state comes from useIntakeStream.
export function ExamStreamProgress({ kind, state }: ExamStreamProgressProps) {
  const { t } = useTranslation()
  const [showText, setShowText] = useState(true)
  if (!state.busy && !state.stage) return null

  return (
    <Paper variant="outlined" sx={{ p: 2 }} data-testid="exam-stream">
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 2, mb: 1 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0 }}>
          {state.busy && <CircularProgress size={14} aria-hidden />}
          <Typography variant="body2" sx={{ fontWeight: 600 }} role="status">{examStageLabel(t, kind, state.stage, state.model)}</Typography>
        </Box>
        {state.totalLen > 0 && <Typography variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>{t('recruit.intake.progress.received', { count: state.totalLen })}</Typography>}
      </Box>
      <LinearProgress variant="determinate" value={streamPercent(state, EXPECTED_CHARS[kind])} color={state.failed ? 'error' : 'primary'} aria-label={t('recruit.intake.progress.bar')} />
      {state.failed && <Alert severity="error" sx={{ mt: 1 }}>{streamErrorText(t, state)}</Alert>}
      {(state.delta || state.busy) && (
        <Box sx={{ mt: 1 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <Typography variant="caption" color="text.secondary">{t('recruit.intake.progress.liveOutput')}</Typography>
            <Button size="small" onClick={() => setShowText((v) => !v)}>{t(showText ? 'recruit.intake.progress.collapse' : 'recruit.intake.progress.expand')}</Button>
          </Box>
          {showText && (
            <Box component="pre" data-testid="exam-stream-text" sx={{ m: 0, mt: 0.5, p: 1.5, maxHeight: 160, overflow: 'auto', whiteSpace: 'pre-wrap', wordBreak: 'break-all', bgcolor: 'grey.900', color: 'success.light', fontSize: 11, lineHeight: 1.6, borderRadius: 1, fontFamily: 'monospace' }}>
              {state.delta || '...'}
            </Box>
          )}
        </Box>
      )}
    </Paper>
  )
}

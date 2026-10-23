import { Alert, Box, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { Signal } from '../api'
import { signalNumbers } from '../utils'

// What the code found unusual in the period (a rate clearly worse than before), worded here from the signal's code
// and numbers. Nothing found says only that: a period with too few people is not judged, so it is not called normal.
export function SignalList({ signals }: { signals: Signal[] }) {
  const { t } = useTranslation()
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }} data-testid="signal-list">
      <Typography variant="subtitle2">{t('recruitReport.signal.title')}</Typography>
      {signals.length === 0 ? (
        <Typography variant="body2" color="text.secondary">{t('recruitReport.signal.none')}</Typography>
      ) : (
        signals.map((s) => (
          <Alert key={s.code} severity="warning" icon={false}>
            {t(`recruitReport.signal.${s.code}`, { ...signalNumbers(s), curN: s.cur_n, baseN: s.base_n })}
          </Alert>
        ))
      )}
    </Box>
  )
}

import { Alert } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import type { Signal } from '../api'
import { signalNumbers } from '../utils'

// What the code found unusual in the period (a rate clearly worse than before), worded here from the signal's code
// and numbers. Nothing found says only that: a period with too few people is not judged, so it is not called normal.
export function SignalList({ signals }: { signals: Signal[] }) {
  const { t } = useTranslation()
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }} data-testid="signal-list">
      <Text variant="subtitle2">{t('recruitReport.signal.title')}</Text>
      {signals.length === 0 ? (
        <Text variant="body2" color="text.secondary">{t('recruitReport.signal.none')}</Text>
      ) : (
        signals.map((s) => (
          <Alert key={s.code} type="warning" title={t(`recruitReport.signal.${s.code}`, { ...signalNumbers(s), curN: s.cur_n, baseN: s.base_n })} />
        ))
      )}
    </Box>
  )
}

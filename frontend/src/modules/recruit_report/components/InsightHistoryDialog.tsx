import { useState } from 'react'
import { Alert, Box, Button, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, Typography } from '@mui/material'
import { Close as CloseIcon } from '@mui/icons-material'
import type { UseQueryResult } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { formatDateTime } from '@/utils/date'
import type { InsightPeriod, InsightVersion } from '../api'
import { UnverifiedNote } from './UnverifiedNote'

interface InsightHistoryDialogProps {
  period: InsightPeriod
  start: string
  end: string
  history: Pick<UseQueryResult, 'isLoading' | 'isError' | 'refetch'>
  items: InsightVersion[]
  onClose: () => void
}

// The versions kept of one period's insight, newest first: a list, and one version's text opened from it. The
// states are loading, failed, empty, the list and the detail.
export function InsightHistoryDialog({ period, start, end, history, items, onClose }: InsightHistoryDialogProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState<number | null>(null)
  const detail = open === null ? undefined : items.find((v) => v.version === open)

  const sourceChip = (v: InsightVersion) => (
    <Chip size="small" variant="outlined" color={v.source === 'ai' ? 'primary' : 'default'} label={v.source === 'ai' ? t('recruitReport.insight.sourceAi') : t('recruitReport.insight.sourceLocal')} />
  )

  return (
    <Dialog open onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', pr: 1 }}>
        <Box>
          {detail ? t('recruitReport.insight.historyDetail', { version: detail.version }) : t('recruitReport.insight.history')}
          <Typography variant="caption" color="text.secondary" component="div">{t(`recruitReport.insight.period_${period}`)} · {start} → {end}</Typography>
        </Box>
        <IconButton onClick={onClose} aria-label={t('common.action.close')}><CloseIcon /></IconButton>
      </DialogTitle>
      <DialogContent>
        {detail ? (
          <>
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', mb: 1.5 }}>
              {sourceChip(detail)}
              <Typography variant="caption" color="text.secondary">{formatDateTime(detail.generated_at)}</Typography>
            </Box>
            <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', lineHeight: 1.9 }}>{detail.summary}</Typography>
            <UnverifiedNote numbers={detail.numbers_unverified ?? []} />
          </>
        ) : history.isLoading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}><CircularProgress size={28} /></Box>
        ) : history.isError ? (
          <Alert severity="error" action={<Button color="inherit" size="small" onClick={() => void history.refetch()}>{t('recruitReport.action.retry')}</Button>}>
            {t('recruitReport.insight.historyFailed')}
          </Alert>
        ) : items.length === 0 ? (
          <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>{t('recruitReport.insight.historyEmpty')}</Typography>
        ) : (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            {items.map((v) => (
              <Box
                key={v.version}
                component="button"
                type="button"
                onClick={() => setOpen(v.version)}
                aria-label={t('recruitReport.insight.version', { version: v.version })}
                sx={{ textAlign: 'left', cursor: 'pointer', border: 1, borderColor: v.is_current ? 'primary.main' : 'divider', borderRadius: 2, p: 1.5, bgcolor: 'background.paper', font: 'inherit', color: 'inherit', '&:hover': { borderColor: 'primary.main' } }}
              >
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                  <Typography variant="subtitle2">{t('recruitReport.insight.version', { version: v.version })}</Typography>
                  {v.is_current && <Chip size="small" color="primary" label={t('recruitReport.insight.current')} />}
                  {sourceChip(v)}
                </Box>
                <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr 1fr', sm: 'repeat(3, 1fr)' }, gap: 1 }}>
                  <Box><Typography variant="caption" color="text.secondary" component="div">{t('recruitReport.insight.model')}</Typography><Typography variant="caption">{v.model_name || '—'}</Typography></Box>
                  <Box><Typography variant="caption" color="text.secondary" component="div">{t('recruitReport.insight.generatedBy')}</Typography><Typography variant="caption">{v.generated_by || t('recruitReport.insight.system')}</Typography></Box>
                  <Box><Typography variant="caption" color="text.secondary" component="div">{t('recruitReport.insight.generatedAt')}</Typography><Typography variant="caption">{formatDateTime(v.generated_at)}</Typography></Box>
                </Box>
              </Box>
            ))}
          </Box>
        )}
      </DialogContent>
      <DialogActions>
        {detail && <Button onClick={() => setOpen(null)}>{t('recruitReport.insight.backToList')}</Button>}
        <Button onClick={onClose}>{t('common.action.close')}</Button>
      </DialogActions>
    </Dialog>
  )
}

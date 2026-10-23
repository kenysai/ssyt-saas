import { Box, Link, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { FUNNEL_STAGES, type FunnelStage, type FunnelStageCode } from '../api'
import { barWidth, funnelIsEmpty } from '../utils'

// The bars' colours, one per level (the theme's, so they follow it).
const COLORS = ['grey.500', 'info.main', 'secondary.main', 'success.main']

interface FunnelBarsProps {
  funnel: FunnelStage[]
  // The list of the people behind a figure: who got to the level (loss false) or who was lost on the way to it.
  // Without it the figures are plain text (a user who may not open candidates).
  onOpen?: (stage: FunnelStageCode, loss: boolean) => void
}

// The four levels of the recruitment funnel, each the people who EVER got there. The bar is drawn against the first
// level; under each level after the first, how many got there and how many were lost on the way.
export function FunnelBars({ funnel, onOpen }: FunnelBarsProps) {
  const { t } = useTranslation()
  if (funnelIsEmpty(funnel)) {
    return <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>{t('recruitReport.empty.funnel')}</Typography>
  }
  const total = funnel[0]?.count ?? 0
  const open = (stage: FunnelStageCode, loss: boolean, text: string) =>
    onOpen ? (
      <Link component="button" type="button" underline="hover" variant="caption" onClick={() => onOpen(stage, loss)} sx={{ color: loss ? 'error.main' : 'success.dark', textAlign: 'left' }}>
        {text}
      </Link>
    ) : (
      <Typography variant="caption" sx={{ color: loss ? 'error.main' : 'success.dark' }}>{text}</Typography>
    )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }} data-testid="funnel-bars">
      {funnel.map((f, i) => {
        const stage = FUNNEL_STAGES[i] ?? f.stage
        return (
          <Box key={f.stage}>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', mb: 0.5 }}>
              <Typography variant="body2" sx={{ fontWeight: 600 }}>{t(`recruitReport.stage.${f.stage}`)}</Typography>
              <Typography variant="caption" color="text.secondary">
                {t('recruitReport.funnel.share', { count: f.count, rate: f.rate_pct.toFixed(1) })}
              </Typography>
            </Box>
            <Box sx={{ height: 28, borderRadius: 1, bgcolor: 'action.hover', overflow: 'hidden' }}>
              <Box
                role="img"
                aria-label={`${t(`recruitReport.stage.${f.stage}`)} ${f.count}`}
                sx={{ height: '100%', width: `${f.count > 0 ? Math.max(barWidth(f.count, total), 4) : 0}%`, bgcolor: COLORS[i] ?? COLORS[COLORS.length - 1], display: 'flex', alignItems: 'center', px: 1.25, color: 'common.white', fontSize: 12, fontWeight: 600 }}
              >
                {f.count > 0 && f.count}
              </Box>
            </Box>
            <Box sx={{ display: 'flex', gap: 2, mt: 0.5, minHeight: 20 }}>
              {i === 0 ? (
                open(stage, false, t('recruitReport.funnel.viewList'))
              ) : (
                <>
                  {open(stage, false, t('recruitReport.funnel.reached', { count: f.count }))}
                  {f.lost > 0 ? (
                    open(stage, true, t('recruitReport.funnel.lost', { count: f.lost, label: t(`recruitReport.funnel.lossLabel_${f.stage}`), pct: f.lost_pct.toFixed(1) }))
                  ) : (
                    <Typography variant="caption" color="text.disabled">{t('recruitReport.funnel.noLoss')}</Typography>
                  )}
                </>
              )}
            </Box>
          </Box>
        )
      })}
      <Typography variant="caption" color="text.secondary" sx={{ pt: 1, borderTop: 1, borderColor: 'divider' }}>
        {t('recruitReport.funnel.note')}
      </Typography>
    </Box>
  )
}

import { Button } from 'antd'
import { useTranslation } from 'react-i18next'
import palette from '@/theme/palette'
import { Box, Text } from '@/ui'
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

// A figure that opens the list behind it: a button that reads as a link, in the colour of the level's outcome.
const OPEN_LINK = { fontSize: 12, lineHeight: 1.4, height: 'auto', padding: 0, textAlign: 'left' } as const

// The four levels of the recruitment funnel, each the people who EVER got there. The bar is drawn against the first
// level; under each level after the first, how many got there and how many were lost on the way.
export function FunnelBars({ funnel, onOpen }: FunnelBarsProps) {
  const { t } = useTranslation()
  if (funnelIsEmpty(funnel)) {
    return <Text color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>{t('recruitReport.empty.funnel')}</Text>
  }
  const total = funnel[0]?.count ?? 0
  const open = (stage: FunnelStageCode, loss: boolean, text: string) =>
    onOpen ? (
      <Button
        type="link"
        onClick={() => onOpen(stage, loss)}
        style={{ ...OPEN_LINK, color: loss ? palette.error.main : palette.success.dark }}
      >
        {text}
      </Button>
    ) : (
      <Text variant="caption" sx={{ color: loss ? 'error.main' : 'success.dark' }}>{text}</Text>
    )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }} data-testid="funnel-bars">
      {funnel.map((f, i) => {
        const stage = FUNNEL_STAGES[i] ?? f.stage
        return (
          <Box key={f.stage}>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', mb: 0.25 }}>
              <Text variant="body2" sx={{ fontWeight: 600 }}>{t(`recruitReport.stage.${f.stage}`)}</Text>
              <Box sx={{ display: 'flex', alignItems: 'baseline', gap: 0.75 }}>
                <Text variant="caption" color="text.secondary">
                  {t('recruitReport.funnel.share', { count: f.count, rate: f.rate_pct.toFixed(1) })}
                </Text>
                {/* How much of the level above this one came through: the share beside it is of the first level, which
                    says how far the funnel has come, not where it is losing people. */}
                {i > 0 && (funnel[i - 1]?.count ?? 0) > 0 && (
                  <Text variant="caption" color="text.secondary">
                    {t('recruitReport.funnel.step', { pct: ((f.count / funnel[i - 1].count) * 100).toFixed(1) })}
                  </Text>
                )}
              </Box>
            </Box>
            <Box sx={{ height: 20, borderRadius: 1, bgcolor: 'action.hover', overflow: 'hidden' }}>
              <Box
                role="img"
                aria-label={`${t(`recruitReport.stage.${f.stage}`)} ${f.count}`}
                sx={{ height: '100%', width: `${f.count > 0 ? Math.max(barWidth(f.count, total), 4) : 0}%`, bgcolor: COLORS[i] ?? COLORS[COLORS.length - 1], display: 'flex', alignItems: 'center', px: 1.25, color: 'common.white', fontSize: 12, fontWeight: 600 }}
              >
                {f.count > 0 && f.count}
              </Box>
            </Box>
            <Box sx={{ display: 'flex', gap: 1.5, mt: 0.25, minHeight: 18 }}>
              {i === 0 ? (
                open(stage, false, t('recruitReport.funnel.viewList'))
              ) : (
                <>
                  {open(stage, false, t('recruitReport.funnel.reached', { count: f.count }))}
                  {f.lost > 0 ? (
                    open(stage, true, t('recruitReport.funnel.lost', { count: f.lost, label: t(`recruitReport.funnel.lossLabel_${f.stage}`), pct: f.lost_pct.toFixed(1) }))
                  ) : (
                    <Text variant="caption" color="text.disabled">{t('recruitReport.funnel.noLoss')}</Text>
                  )}
                </>
              )}
            </Box>
          </Box>
        )
      })}
      <Text variant="caption" color="text.secondary" sx={{ pt: 1, borderTop: 1, borderColor: 'divider' }}>
        {t('recruitReport.funnel.note')}
      </Text>
    </Box>
  )
}

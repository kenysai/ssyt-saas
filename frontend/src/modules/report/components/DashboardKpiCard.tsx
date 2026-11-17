import type { ReactNode } from 'react'
import { ICON_SIZE, TrendingDownIcon, TrendingUpIcon } from '@/ui/icons'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'

interface DashboardKpiCardProps {
  label: string
  value: number
  icon: ReactNode
  // Change against last month; left out when there is no history for the figure.
  delta?: number
  // The page that lists what the figure counts.
  onOpen: () => void
}

// The outlined panel the theme gave MUI's cards, with the padding its content had.
const CARD = {
  height: '100%',
  border: '1px solid',
  borderColor: 'divider',
  borderRadius: '12px',
  bgcolor: 'background.paper',
  overflow: 'hidden',
} as const
// The whole card is the button, as MUI's card action area was: the same hover tint and the content filling it.
const ACTION = {
  width: '100%',
  height: '100%',
  display: 'flex',
  alignItems: 'flex-start',
  p: 2,
  border: 'none',
  bgcolor: 'transparent',
  color: 'inherit',
  font: 'inherit',
  textAlign: 'left',
  cursor: 'pointer',
  '&:hover': { bgcolor: 'rgba(0, 0, 0, 0.04)' },
} as const
const CONTENT = { width: '100%' } as const

// One headline figure of the dashboard. The number wears the text colour and the icon the one accent: no colour per
// card, and a rise is not painted good or bad (more staff is not better in itself).
export function DashboardKpiCard({ label, value, icon, delta, onOpen }: DashboardKpiCardProps) {
  const { t } = useTranslation()
  return (
    <Box sx={CARD}>
      <Box component="button" type="button" onClick={onOpen} aria-label={label} sx={ACTION}>
        <Box sx={CONTENT}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary', mb: 1 }}>
            <Box sx={{ display: 'flex', color: 'primary.main' }}>{icon}</Box>
            <Text variant="body2">{label}</Text>
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'baseline', flexWrap: 'wrap', columnGap: 1.5 }}>
            <Text variant="h2" component="div" sx={{ fontSize: '1.75rem', lineHeight: 1.2 }}>{value}</Text>
            {delta != null && (
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, color: 'text.secondary' }}>
                {delta > 0 && <TrendingUpIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} />}
                {delta < 0 && <TrendingDownIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} />}
                <Text variant="caption">
                  {delta === 0 ? t('report.dashboard.flat') : t('report.dashboard.vsLastMonth', { delta: `${delta > 0 ? '+' : ''}${delta}` })}
                </Text>
              </Box>
            )}
          </Box>
        </Box>
      </Box>
    </Box>
  )
}

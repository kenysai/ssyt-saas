import type { ReactNode } from 'react'
import { Box, Card, CardActionArea, CardContent, Typography } from '@mui/material'
import { TrendingDown as TrendingDownIcon, TrendingUp as TrendingUpIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'

interface DashboardKpiCardProps {
  label: string
  value: number
  icon: ReactNode
  // Change against last month; left out when there is no history for the figure.
  delta?: number
  // The page that lists what the figure counts.
  onOpen: () => void
}

// One headline figure of the dashboard. The number wears the text colour and the icon the one accent: no colour per
// card, and a rise is not painted good or bad (more staff is not better in itself).
export function DashboardKpiCard({ label, value, icon, delta, onOpen }: DashboardKpiCardProps) {
  const { t } = useTranslation()
  return (
    <Card sx={{ height: '100%' }}>
      <CardActionArea onClick={onOpen} sx={{ height: '100%', display: 'flex', alignItems: 'flex-start' }} aria-label={label}>
        <CardContent sx={{ width: '100%' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary', mb: 1 }}>
            <Box sx={{ display: 'flex', color: 'primary.main' }}>{icon}</Box>
            <Typography variant="body2">{label}</Typography>
          </Box>
          <Typography variant="h2" component="div" sx={{ fontSize: '1.75rem', lineHeight: 1.2 }}>{value}</Typography>
          {delta != null && (
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mt: 0.5, color: 'text.secondary' }}>
              {delta > 0 && <TrendingUpIcon sx={{ fontSize: '1rem' }} />}
              {delta < 0 && <TrendingDownIcon sx={{ fontSize: '1rem' }} />}
              <Typography variant="caption">
                {delta === 0 ? t('report.dashboard.flat') : t('report.dashboard.vsLastMonth', { delta: `${delta > 0 ? '+' : ''}${delta}` })}
              </Typography>
            </Box>
          )}
        </CardContent>
      </CardActionArea>
    </Card>
  )
}

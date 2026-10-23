import { Box, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { TrendDay } from '../api'
import { barWidth } from '../utils'

// The seven days of a week as columns: the count above, the weekday and the date below. The weekday is worked out
// from the date's text, not from the browser's time zone.
export function TrendBars({ trend, today }: { trend: TrendDay[]; today: string }) {
  const { t } = useTranslation()
  const max = Math.max(...trend.map((d) => d.count), 0)
  return (
    <Box sx={{ display: 'grid', gridTemplateColumns: `repeat(${Math.max(trend.length, 1)}, 1fr)`, gap: 1 }} data-testid="trend-bars">
      {trend.map((d) => {
        const weekday = (new Date(`${d.date}T00:00:00Z`).getUTCDay() + 6) % 7
        return (
          <Box key={d.date} sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center' }}>
            <Typography variant="caption" sx={{ fontWeight: 600, height: 18 }} color={d.count > 0 ? 'text.primary' : 'text.disabled'}>{d.count}</Typography>
            <Box sx={{ position: 'relative', width: '100%', height: 120, bgcolor: 'action.hover', borderRadius: 1.5, overflow: 'hidden' }}>
              <Box sx={{ position: 'absolute', bottom: 0, left: 0, right: 0, height: `${d.count > 0 ? Math.max(barWidth(d.count, max), 6) : 3}%`, bgcolor: d.count > 0 ? 'primary.main' : 'grey.300' }} />
            </Box>
            <Typography variant="caption" sx={{ mt: 0.5, fontWeight: 500 }} color={d.date === today ? 'primary.main' : 'text.secondary'}>
              {t(`recruitReport.label.weekday_${weekday}`)}
            </Typography>
            <Typography variant="caption" color="text.disabled" sx={{ fontFamily: 'monospace', fontSize: 10 }}>{d.date.slice(5).replace('-', '/')}</Typography>
          </Box>
        )
      })}
    </Box>
  )
}

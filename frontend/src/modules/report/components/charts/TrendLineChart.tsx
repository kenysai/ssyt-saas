import { LineChart } from '@mui/x-charts/LineChart'
import { Box, Typography, useTheme } from '@mui/material'
import { useTranslation } from 'react-i18next'

interface TrendPoint {
  month: string
  value: number
}

interface TrendLineChartProps {
  data: TrendPoint[]
  height?: number
}

export function TrendLineChart({ data, height = 260 }: TrendLineChartProps) {
  const theme = useTheme()
  const { t } = useTranslation()

  if (!data.length) {
    return (
      <Box sx={{ height, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 0.75, color: 'text.disabled' }}>
        <Box component="svg" viewBox="0 0 36 36" fill="none" aria-hidden="true" sx={{ width: 28, height: 28, color: 'grey.300' }}>
          <path d="M5 25L13 17L20 22L31 11" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" />
        </Box>
        <Typography variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Typography>
      </Box>
    )
  }

  return (
    <LineChart
      height={height}
      series={[{ data: data.map(d => d.value), area: true, color: theme.palette.primary.main, curve: 'monotoneX' }]}
      xAxis={[{ scaleType: 'point', data: data.map(d => d.month) }]}
      margin={{ top: 16, right: 16, bottom: 24, left: 40 }}
      grid={{ horizontal: true }}
      sx={{
        '& .MuiAreaElement-root': { fill: `${theme.palette.primary.main}1A` },
        '& .MuiChartsAxis-line, & .MuiChartsAxis-tick': { stroke: theme.palette.grey[200] },
        '& .MuiChartsAxis-tickLabel': { fill: theme.palette.text.secondary, fontSize: '0.75rem', fontVariantNumeric: 'tabular-nums' },
        '& .MuiChartsGrid-line': { stroke: theme.palette.grey[100], strokeDasharray: '4 4' },
      }}
    />
  )
}

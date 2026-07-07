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
      <Box sx={{ height, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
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
        '& .MuiChartsAxis-line, & .MuiChartsAxis-tick': { stroke: theme.palette.divider },
        '& .MuiChartsGrid-line': { stroke: theme.palette.divider, strokeDasharray: '3 3' },
      }}
    />
  )
}

import { BarChart } from '@mui/x-charts/BarChart'
import { Box, Typography, useTheme } from '@mui/material'
import { useTranslation } from 'react-i18next'

interface BarPoint {
  name: string
  value: number
}

interface CategoryBarChartProps {
  data: BarPoint[]
  height?: number
  horizontal?: boolean
  color?: string
}

export function CategoryBarChart({ data, height = 260, horizontal = false, color }: CategoryBarChartProps) {
  const theme = useTheme()
  const { t } = useTranslation()

  if (!data.length) {
    return (
      <Box sx={{ height, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 0.75, color: 'text.disabled' }}>
        <Box component="svg" viewBox="0 0 36 36" fill="none" aria-hidden="true" sx={{ width: 28, height: 28, color: 'grey.300' }}>
          <rect x="6" y="18" width="5" height="12" rx="1.5" stroke="currentColor" strokeWidth="1.5" />
          <rect x="15.5" y="10" width="5" height="20" rx="1.5" stroke="currentColor" strokeWidth="1.5" />
          <rect x="25" y="14" width="5" height="16" rx="1.5" stroke="currentColor" strokeWidth="1.5" />
        </Box>
        <Typography variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Typography>
      </Box>
    )
  }

  const barColor = color ?? theme.palette.primary.main
  const categoryAxis = { scaleType: 'band' as const, data: data.map(d => d.name) }
  const values = [{ data: data.map(d => d.value), color: barColor }]

  return (
    <BarChart
      height={height}
      layout={horizontal ? 'horizontal' : 'vertical'}
      series={values}
      xAxis={horizontal ? [{ tickMinStep: 1 }] : [categoryAxis]}
      yAxis={horizontal ? [categoryAxis] : [{ tickMinStep: 1 }]}
      margin={{ top: 16, right: 16, bottom: 24, left: horizontal ? 110 : 40 }}
      grid={horizontal ? { vertical: true } : { horizontal: true }}
      borderRadius={6}
      sx={{
        '& .MuiChartsAxis-line, & .MuiChartsAxis-tick': { stroke: theme.palette.grey[200] },
        '& .MuiChartsAxis-tickLabel': { fill: theme.palette.text.secondary, fontSize: '0.75rem', fontVariantNumeric: 'tabular-nums' },
        '& .MuiChartsGrid-line': { stroke: theme.palette.grey[100], strokeDasharray: '4 4' },
      }}
    />
  )
}

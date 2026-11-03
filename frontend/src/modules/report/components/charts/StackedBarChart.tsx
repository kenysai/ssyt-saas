import { BarChart } from '@mui/x-charts/BarChart'
import { Box, Typography, useTheme } from '@mui/material'
import { useTranslation } from 'react-i18next'

export interface StackedBarSeries {
  label: string
  values: number[]
  color: string
}

interface StackedBarChartProps {
  categories: string[]
  series: StackedBarSeries[]
}

const ROW_HEIGHT = 30

// Horizontal bars, one row per category, each split into the series (one segment per series, same order for all).
export function StackedBarChart({ categories, series }: StackedBarChartProps) {
  const theme = useTheme()
  const { t } = useTranslation()

  if (!categories.length) {
    return (
      <Box sx={{ height: 260, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Typography variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Typography>
      </Box>
    )
  }

  return (
    <BarChart
      height={Math.max(260, categories.length * ROW_HEIGHT + 70)}
      layout="horizontal"
      series={series.map((s) => ({ data: s.values, label: s.label, color: s.color, stack: 'total' }))}
      xAxis={[{ tickMinStep: 1 }]}
      yAxis={[{ scaleType: 'band' as const, data: categories }]}
      margin={{ top: 16, right: 16, bottom: 24, left: 110 }}
      grid={{ vertical: true }}
      sx={{
        '& .MuiChartsAxis-line, & .MuiChartsAxis-tick': { stroke: theme.palette.grey[200] },
        '& .MuiChartsAxis-tickLabel': { fill: theme.palette.text.secondary, fontSize: '0.75rem', fontVariantNumeric: 'tabular-nums' },
        '& .MuiChartsGrid-line': { stroke: theme.palette.grey[100], strokeDasharray: '4 4' },
      }}
    />
  )
}

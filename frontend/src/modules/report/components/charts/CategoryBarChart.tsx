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
      <Box sx={{ height, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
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
      xAxis={horizontal ? undefined : [categoryAxis]}
      yAxis={horizontal ? [categoryAxis] : undefined}
      margin={{ top: 16, right: 16, bottom: 24, left: horizontal ? 80 : 40 }}
      grid={horizontal ? { vertical: true } : { horizontal: true }}
      borderRadius={6}
      sx={{
        '& .MuiChartsAxis-line, & .MuiChartsAxis-tick': { stroke: theme.palette.divider },
        '& .MuiChartsGrid-line': { stroke: theme.palette.divider, strokeDasharray: '3 3' },
      }}
    />
  )
}

import { PieChart } from '@mui/x-charts/PieChart'
import { Box, Typography, useTheme } from '@mui/material'
import { useTranslation } from 'react-i18next'

interface PieSlice {
  label: string
  value: number
}

interface StatusPieChartProps {
  data: PieSlice[]
  height?: number
}

export function StatusPieChart({ data, height = 260 }: StatusPieChartProps) {
  const theme = useTheme()
  const { t } = useTranslation()

  if (!data.length) {
    return (
      <Box sx={{ height, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Typography variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Typography>
      </Box>
    )
  }

  const colors = [
    theme.palette.primary.main,
    theme.palette.success.main,
    theme.palette.warning.main,
    theme.palette.info.main,
    theme.palette.secondary.main,
    theme.palette.error.main,
  ]

  return (
    <PieChart
      height={height}
      colors={colors}
      series={[
        {
          data: data.map((d, i) => ({ id: i, label: d.label, value: d.value })),
          innerRadius: 55,
          paddingAngle: 2,
          cornerRadius: 4,
          highlightScope: { fade: 'global', highlight: 'item' },
        },
      ]}
      margin={{ top: 8, right: 8, bottom: 8, left: 8 }}
    />
  )
}

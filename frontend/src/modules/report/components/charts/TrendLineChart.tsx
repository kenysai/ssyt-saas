import { useTranslation } from 'react-i18next'
import { Line } from '@ant-design/charts'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

interface TrendPoint {
  month: string
  value: number
}

interface TrendLineChartProps {
  data: TrendPoint[]
  height?: number
}

export function TrendLineChart({ data, height = 260 }: TrendLineChartProps) {
  const { t } = useTranslation()

  if (!data.length) {
    return (
      <Box sx={{ height, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 0.75, color: 'text.disabled' }}>
        <Box component="svg" viewBox="0 0 36 36" fill="none" aria-hidden="true" sx={{ width: 28, height: 28, color: 'grey.300' }}>
          <path d="M5 25L13 17L20 22L31 11" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" />
        </Box>
        <Text variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Text>
      </Box>
    )
  }

  return (
    // The area under the line is the same ink at a tenth of the strength, as it was on the MUI chart.
    <Line
      height={height}
      autoFit
      animate={false}
      data={data}
      xField="month"
      yField="value"
      shapeField="smooth"
      style={{ fill: `${palette.primary.main}1A`, stroke: palette.primary.main, lineWidth: 2 }}
      axis={{
        x: { line: false, tick: false, labelFill: palette.text.secondary, labelFontSize: 12 },
        y: { line: false, tick: false, labelFill: palette.text.secondary, labelFontSize: 12, grid: true, gridStroke: palette.grey[100], gridLineDash: [4, 4] },
      }}
    />
  )
}

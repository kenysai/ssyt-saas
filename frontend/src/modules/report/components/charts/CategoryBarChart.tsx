import { useTranslation } from 'react-i18next'
import { Column } from '@ant-design/charts'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

interface BarPoint {
  name: string
  value: number
}

interface CategoryBarChartProps {
  data: BarPoint[]
  height?: number
  horizontal?: boolean
  color?: string
  /** writes each value at the end of its bar, so the number is readable without the axis */
  valueLabel?: (value: number) => string
}

export function CategoryBarChart({ data, height = 260, horizontal = false, color, valueLabel }: CategoryBarChartProps) {
  const { t } = useTranslation()

  if (!data.length) {
    return (
      <Box sx={{ height, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 0.75, color: 'text.disabled' }}>
        <Box component="svg" viewBox="0 0 36 36" fill="none" aria-hidden="true" sx={{ width: 28, height: 28, color: 'grey.300' }}>
          <rect x="6" y="18" width="5" height="12" rx="1.5" stroke="currentColor" strokeWidth="1.5" />
          <rect x="15.5" y="10" width="5" height="20" rx="1.5" stroke="currentColor" strokeWidth="1.5" />
          <rect x="25" y="14" width="5" height="16" rx="1.5" stroke="currentColor" strokeWidth="1.5" />
        </Box>
        <Text variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Text>
      </Box>
    )
  }

  // the category axis is the one the bars grow along, whichever way round the chart is
  const categoryAxis = { line: false, tick: false, labelFill: palette.text.secondary, labelFontSize: 12 }
  const valueAxis = { ...categoryAxis, grid: true, gridStroke: palette.grey[100], gridLineDash: [4, 4] }
  const common = {
    height,
    autoFit: true,
    animate: false,
    data,
    style: { fill: color ?? palette.primary.main, radius: 6, maxWidth: 24 },
    // the label sits outside the bar, so both directions need room for it past the value axis
    ...(valueLabel
      ? {
          label: {
            text: (d: BarPoint) => valueLabel(d.value),
            position: horizontal ? 'right' : 'top',
            style: { fill: palette.text.secondary, fontSize: 12 },
          },
          insetRight: 36,
        }
      : {}),
  }

  return horizontal ? (
    <Column {...common} xField="name" yField="value" coordinate={{ transform: [{ type: 'transpose' }] }} axis={{ x: categoryAxis, y: valueAxis }} />
  ) : (
    <Column {...common} xField="name" yField="value" axis={{ x: categoryAxis, y: valueAxis }} />
  )
}

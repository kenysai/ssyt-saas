import { useTranslation } from 'react-i18next'
import { Line } from '@ant-design/charts'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { CHART_FITS_ITS_BOX, useRefitOnResize } from './useRefitOnResize'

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
  const refit = useRefitOnResize()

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

  // The names of the months and the values on the axis are read at a glance, so they are drawn in the text colour:
  // the theme's own label fill is a pale grey.
  const value = { line: false, tick: false, label: { style: { fill: palette.text.secondary, fontSize: 12 } } }

  return (
    <Line
      onReady={refit}
      className={CHART_FITS_ITS_BOX}
      height={height}
      autoFit
      animate={false}
      data={data}
      xField="month"
      yField="value"
      // The segments are straight, with no smoothing: there is one reading per month, and a curve between two of them
      // is a value that was never measured (a count that went 0, 0, 5 became a steady climb).
      style={{ stroke: palette.primary.main, lineWidth: 2 }}
      // The reading written at each point, lifted clear of the line, so the figures can be read without the grid.
      label={{ text: (d: TrendPoint) => d.value.toLocaleString(), position: 'top', style: { fill: palette.text.secondary, fontSize: 12, dy: -10 } }}
      axis={{
        x: value,
        y: { ...value, grid: true, gridStroke: palette.grey[100], gridLineDash: [4, 4] },
      }}
    />
  )
}

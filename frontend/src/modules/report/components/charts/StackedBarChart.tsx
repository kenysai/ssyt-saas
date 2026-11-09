import { useTranslation } from 'react-i18next'
import { Column } from '@ant-design/charts'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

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
  const { t } = useTranslation()

  if (!categories.length) {
    return (
      <Box sx={{ height: 260, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Text variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Text>
      </Box>
    )
  }

  // one row per segment: the bar stacks the rows that share a category, coloured by the series they came from
  const data = categories.flatMap((category, i) =>
    series.map((s) => ({ category, series: s.label, value: s.values[i] ?? 0 })),
  )
  // the names are read at a glance, so they are drawn in the text colour: the theme's own label fill is a pale grey
  const categoryAxis = { line: false, tick: false, label: { style: { fill: palette.text.secondary, fontSize: 12 } } }

  return (
    // Columns turned on their side rather than the Bar chart: Bar passes `style.maxWidth` through a
    // path that ignores it once the bars are stacked, so a single category would come out full height.
    <Column
      height={Math.max(260, categories.length * ROW_HEIGHT + 70)}
      autoFit
      animate={false}
      data={data}
      xField="category"
      yField="value"
      colorField="series"
      stack
      coordinate={{ transform: [{ type: 'transpose' }] }}
      style={{ maxWidth: ROW_HEIGHT - 8 }}
      // the series keep the colours the caller gave them, in the order it gave them
      scale={{ color: { domain: series.map((s) => s.label), range: series.map((s) => s.color) } }}
      axis={{
        x: categoryAxis,
        y: { ...categoryAxis, grid: true, gridStroke: palette.grey[100], gridLineDash: [4, 4] },
      }}
    />
  )
}

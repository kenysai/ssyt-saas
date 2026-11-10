import { useTranslation } from 'react-i18next'
import { Pie } from '@ant-design/charts'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { CHART_FITS_ITS_BOX_SQUARE, useRefitOnResize } from './useRefitOnResize'

interface Slice {
  name: string
  value: number
}

interface DonutChartProps {
  data: Slice[]
  height?: number
  /** writes a value, in whatever unit the caller counts in */
  valueLabel: (value: number) => string
  /** what the figure in the middle counts, e.g. 全职当量 */
  centerCaption: string
}

// The ring takes rather than is given its size: as tall as the card has room for, and as wide as the list beside
// it leaves. A ring of a fixed size inside a taller card leaves bands of empty card above and below it, which is
// what a card of four hundred pixels around a two-hundred-pixel ring looks like.
const RING_MIN = 140

// The list takes a column of a fixed width rather than one sized by its longest name, so that two rings in the same
// row — the two cards of a row are the same width — come out the same size. 200px is what the widest entry needs:
// a name, its figure and its share, and a longer name ellipsises (its title has the whole of it).
const LIST_WIDTH = 200

// The hues, furthest apart first: the app's indigo and violet sit too close to tell apart in a ring, so a slice
// never gets violet next to indigo. The caller does not have to pick colours per slice.
const HUE = [palette.primary.main, palette.info.main, palette.success.main, palette.warning.main, palette.error.main]

// A share of a tenth or more is read as a whole number, anything smaller keeps a decimal: rounding 0.2% to
// "0%" would say the client has nobody on it.
function shareText(value: number, total: number): string {
  const pct = total > 0 ? (value / total) * 100 : 0
  return `${pct === 0 || pct >= 10 ? Math.round(pct) : pct.toFixed(1)}%`
}

export function DonutChart({ data, height = 260, valueLabel, centerCaption }: DonutChartProps) {
  const { t } = useTranslation()
  const refit = useRefitOnResize()

  if (!data.length) {
    return (
      <Box sx={{ height, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 0.75, color: 'text.disabled' }}>
        <Box component="svg" viewBox="0 0 36 36" fill="none" aria-hidden="true" sx={{ width: 28, height: 28, color: 'grey.300' }}>
          <circle cx="18" cy="18" r="11" stroke="currentColor" strokeWidth="1.5" />
          <circle cx="18" cy="18" r="4.5" stroke="currentColor" strokeWidth="1.5" />
          <path d="M18 7v6.5" stroke="currentColor" strokeWidth="1.5" />
        </Box>
        <Text variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Text>
      </Box>
    )
  }

  const total = data.reduce((n, d) => n + d.value, 0)
  // the callers put the lumped-together part last, and it reads as "the rest" in grey
  const otherLabel = t('report.chart.other_group')
  const colors = data.map((d, i) => (d.name === otherLabel ? palette.grey[400] : HUE[i % HUE.length]))

  return (
    <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 2, height }}>
      <Box
        data-testid="donut-ring"
        sx={{
          position: 'relative',
          // the ring takes what the list does not need, and stops at the height of the card so it stays a circle
          flex: '1 1 0',
          minWidth: RING_MIN,
          maxWidth: height,
          aspectRatio: '1 / 1',
        }}
      >
        {/* the chart is taken out of the flow so the box's height follows its width: a chart in the flow reports
            its own height, which would stretch the box past the square the ring has to be drawn in */}
        <Box sx={{ position: 'absolute', inset: 0 }}>
          <Pie
            onReady={refit}
            className={CHART_FITS_ITS_BOX_SQUARE}
            autoFit
            // the chart is told to fill its box rather than to keep the height it would otherwise ask for (480px,
            // which would hang out of the card), so the ring is drawn in the square the box has
            containerStyle={{ height: '100%', width: '100%' }}
            animate={false}
            data={data}
            angleField="value"
            colorField="name"
            innerRadius={0.62}
            // the parts are named in the list beside the ring, which also carries their numbers, so the ring
            // spends none of its room on callout lines that would cross each other on the smaller slices
            label={false}
            legend={false}
            style={{ stroke: palette.background.paper, lineWidth: 2 }}
            scale={{ color: { domain: data.map((d) => d.name), range: colors } }}
          />
        </Box>
        {/* the ring leaves a hole, so what the parts add up to is written in it */}
        <Box sx={{ position: 'absolute', inset: 0, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', pointerEvents: 'none' }}>
          <Text variant="h5">{valueLabel(total)}</Text>
          <Text variant="caption" color="text.secondary">{centerCaption}</Text>
        </Box>
      </Box>
      <Box component="ul" sx={{ flex: `0 1 ${LIST_WIDTH}px`, minWidth: 0, m: 0, p: 0, listStyle: 'none', display: 'flex', flexDirection: 'column', gap: 0.75 }}>
        {data.map((d, i) => (
          <Box component="li" key={d.name} sx={{ display: 'grid', gridTemplateColumns: 'auto 1fr auto auto', alignItems: 'center', columnGap: 1 }}>
            <Box sx={{ width: 8, height: 8, borderRadius: '50%', bgcolor: colors[i] }} />
            <Text variant="caption" noWrap title={d.name}>{d.name}</Text>
            <Text variant="caption" sx={{ fontVariantNumeric: 'tabular-nums', color: 'text.secondary' }}>{valueLabel(d.value)}</Text>
            <Text variant="caption" sx={{ fontVariantNumeric: 'tabular-nums', color: 'text.secondary', minWidth: 36, textAlign: 'right' }}>{shareText(d.value, total)}</Text>
          </Box>
        ))}
      </Box>
    </Box>
  )
}

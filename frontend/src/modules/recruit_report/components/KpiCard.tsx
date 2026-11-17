import type { ReactNode } from 'react'
import palette from '@/theme/palette'
import { Box, Text, mergeSx, type Sx } from '@/ui'

interface KpiCardProps {
  label: string
  value: ReactNode
  // the small line under the figure
  hint?: ReactNode
  color: string // a theme palette path, e.g. 'info.main'
  icon: ReactNode
  testId?: string
  sx?: Sx // where the card sits in the dashboard's grid
}

// A card is a wash of its own colour: the icon in white on the left, the figure in white on the right, and one line
// of description under them. The border went the way of the plate the icon used to sit on — the fill is the card now.
const CARD = { borderRadius: '12px', color: '#fff' } as const
const CONTENT = { flex: 1, display: 'flex', flexDirection: 'column', gap: 1, justifyContent: 'center', minWidth: 0, p: 1.5 } as const

// The two ends of a card's wash, taken from the palette's own tones so white type keeps its contrast: the family's
// deepest, `.text`, down to its `.dark`. The `.main` tone is too light to carry white — warning is 3.2:1 on it.
//
// The wash runs left to right, not corner to corner: the label sits at the left, on the deep end, where every family
// clears 4.5:1 (the shallowest is warning at 5.0). On a diagonal the label landed in the middle of the fade, and
// three of the seven families came out under 4.5:1 there — warning 3.19, success 3.77, info 4.10. The figure is at
// the right, on the light end, and it is 24px bold, so 3:1 is its threshold and 3.19 is enough.
const GREY_WASH = `linear-gradient(90deg, ${palette.grey[700]} 0%, ${palette.grey[600]} 100%)`

// The light end has to be a step off the deep one. primary and secondary keep `text` and `dark` at the same value, so
// their wash came out flat: two identical stops are not a gradient. `.main` is the next tone along for those.
const stepOff = (deep: string, ...rest: (string | undefined)[]): string => rest.find((tone) => tone && tone !== deep) ?? deep

function wash(color: string): string {
  const family = color.split('.')[0]
  const group = (palette as unknown as Record<string, Record<string, string>>)[family]
  if (family === 'text' || !group) return GREY_WASH
  const deep = group.text ?? group.dark ?? group.main
  if (!deep) return GREY_WASH
  return `linear-gradient(90deg, ${deep} 0%, ${stepOff(deep, group.dark, group.main)} 100%)`
}

// One figure of a dashboard: an icon, the figure and what it counts. Dashboards use these (the "no big stat cards"
// rule is for the tables above a list).
// A column, so the content stays centred when the dashboard makes every card of a row the same height.
export function KpiCard({ label, value, hint, color, icon, testId, sx }: KpiCardProps) {
  return (
    <Box data-testid={testId} sx={mergeSx(CARD, { display: 'flex', flexDirection: 'column', background: wash(color) }, sx)}>
      <Box sx={CONTENT}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, minWidth: 0 }}>
          <Box sx={{ display: 'flex', fontSize: 20, color: '#fff', flexShrink: 0 }}>{icon}</Box>
          <Text sx={{ fontSize: '1.5rem', fontWeight: 700, lineHeight: 1.1, color: '#fff' }}>{value}</Text>
        </Box>
        {/* One line, however much the card has to say: the note and its link ride along the label instead of dropping
            to a line of their own. The label keeps its own element, so it is still found by its own name. */}
        <Box sx={{ display: 'flex', alignItems: 'baseline', gap: 0.5, minWidth: 0, whiteSpace: 'nowrap', overflow: 'hidden' }}>
          <Text sx={{ fontSize: 13, lineHeight: 1.4, color: 'rgba(255,255,255,0.92)' }}>{label}</Text>
          {hint && (
            <>
              {/* its own element: the label and the note each keep the text they are read by */}
              <Text aria-hidden sx={{ fontSize: 13, lineHeight: 1.4, color: 'rgba(255,255,255,0.92)', flexShrink: 0 }}>·</Text>
              <Text sx={{ fontSize: 13, lineHeight: 1.4, color: 'rgba(255,255,255,0.92)', overflow: 'hidden', textOverflow: 'ellipsis' }}>{hint}</Text>
            </>
          )}
        </Box>
      </Box>
    </Box>
  )
}

// A row of cards that wraps by the width of the screen.
export function KpiRow({ children }: { children: ReactNode }) {
  return <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(4, 1fr)', xl: 'repeat(auto-fit, minmax(190px, 1fr))' }, gap: 2 }}>{children}</Box>
}

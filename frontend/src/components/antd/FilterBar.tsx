import type { ReactNode } from 'react'
import { Box } from '@/ui'

// One height for every control in a filter row: the theme's own controlHeight (see theme/antdTheme.ts), so a filter
// row and a form row are the same height. The override exists only to stop a size="small" child from sitting 4px
// lower than the rest of its row.
export const CONTROL_HEIGHT = 32

// Only the box that draws a control's frame is sized here. An input inside an affix wrapper takes its height from
// the wrapper: forcing that inner input to 32px as well made it 38.6px inside a 32px wrapper, which poked 1.3px out
// of the filter strip (see e2e/layout-padding.spec.ts).
const CONTROL_HEIGHT_RULES = {
  '& .ant-input, & .ant-input-affix-wrapper, & .ant-select-selector, & .ant-picker': { height: CONTROL_HEIGHT },
  '& .ant-input-affix-wrapper .ant-input': { height: 'auto' },
  '& .ant-btn': { height: CONTROL_HEIGHT, whiteSpace: 'nowrap', flexShrink: 0 },
} as const

interface FilterBarProps {
  filters?: ReactNode
  actions?: ReactNode
}

// The one filter row of the app: the filters on the left, the actions on the right. Every list page, report and
// audit panel reads its filters through here, so the spacing, the wrapping and the height of a control are decided
// once instead of once per list shell.
export function FilterBar({ filters, actions }: FilterBarProps) {
  return (
    <Box
      data-testid="list-page-header"
      sx={{
        flexShrink: 0,
        p: 0,
        pb: 1.5,
        display: 'flex',
        gap: 1.5,
        flexWrap: 'wrap',
        alignItems: 'center',
        ...CONTROL_HEIGHT_RULES,
      }}
    >
      <Box
        data-testid="list-page-filters"
        sx={{
          flex: 1,
          // room for the wrapped second line of filters
          minWidth: 260,
          display: 'flex',
          gap: 1.5,
          // A filter carries its own name inside the control (see FilterControls.tsx), so the row needs more room
          // than it did: it wraps, and the controls that no longer fit continue on the next line. The strip used to
          // clip and scroll sideways with an invisible scrollbar, which would have hidden a filter entirely.
          flexWrap: 'wrap',
          alignItems: 'center',
          '& > *': { flexShrink: 0 },
        }}
      >
        {filters}
      </Box>
      {actions && (
        <Box sx={{ display: 'flex', gap: 1, flexShrink: 0, alignItems: 'center' }}>{actions}</Box>
      )}
    </Box>
  )
}

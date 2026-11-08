import type { ReactNode } from 'react'
import { Box } from '@/ui'

// One height for every toolbar control (search fields, filters, buttons). It is the theme's own
// controlHeight, so a filter row and a form row are the same height; the override exists only to stop
// a size="small" child from sitting 4px lower than the rest of its row.
export const CONTROL_HEIGHT = 32

// antd controls that must line up in a toolbar row, whatever their type.
const CONTROL_HEIGHT_RULES = {
  '& .ant-input-affix-wrapper, & .ant-input, & .ant-select-selector, & .ant-picker': {
    height: CONTROL_HEIGHT,
  },
  '& .ant-btn': { height: CONTROL_HEIGHT, whiteSpace: 'nowrap', flexShrink: 0 },
} as const

interface PageToolbarProps {
  filters?: ReactNode // left side: search field + filter selects
  actions?: ReactNode // right side: action buttons
}

// Standardized content-area toolbar row: filters left, actions right, all
// controls forced to CONTROL_HEIGHT regardless of their size/variant.
export function PageToolbar({ filters, actions }: PageToolbarProps) {
  return (
    <Box
      data-testid="page-toolbar"
      sx={{
        display: 'flex',
        gap: 1.25,
        mb: 1.5,
        flexWrap: 'nowrap',
        alignItems: 'center',
        whiteSpace: 'nowrap',
        ...CONTROL_HEIGHT_RULES,
      }}
    >
      <Box
        data-testid="page-toolbar-filters"
        sx={{
          flex: 1,
          minWidth: 0,
          display: 'flex',
          gap: 1.25,
          flexWrap: 'nowrap',
          alignItems: 'center',
          overflowX: 'auto',
          '& > *': { flexShrink: 0 },
          // the strip clips its padding box: leave room for focus rings and never let them be cut
          pt: '3px',
          mt: '-3px',
          pb: '3px',
          mb: '-3px',
          px: '3px',
          mx: '-3px',
          scrollbarWidth: 'none',
          '&::-webkit-scrollbar': { display: 'none' },
        }}
      >
        {filters}
      </Box>
      {actions && <Box sx={{ display: 'flex', gap: 1, flexShrink: 0, alignItems: 'center' }}>{actions}</Box>}
    </Box>
  )
}

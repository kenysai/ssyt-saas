import type { ReactNode } from 'react'
import { Box } from '@mui/material'

// Unified height for all toolbar controls (search fields, filters, buttons).
// Sits between the theme's default button (~35px) and small input (~37px).
export const CONTROL_HEIGHT = 36

interface PageToolbarProps {
  filters?: ReactNode // left side: search field + filter selects
  actions?: ReactNode // right side: action buttons
}

// Standardized content-area toolbar row: filters left, actions right, all
// controls forced to CONTROL_HEIGHT regardless of their size/variant.
export function PageToolbar({ filters, actions }: PageToolbarProps) {
  return (
    <Box
      sx={{
        display: 'flex',
        gap: 1.25,
        mb: 1.5,
        flexWrap: 'nowrap',
        alignItems: 'center',
        whiteSpace: 'nowrap',
        '& .MuiOutlinedInput-root': { height: CONTROL_HEIGHT },
        '& .MuiButton-root': { height: CONTROL_HEIGHT, whiteSpace: 'nowrap', flexShrink: 0 },
        '& .MuiIconButton-root': { width: CONTROL_HEIGHT, height: CONTROL_HEIGHT, flexShrink: 0 },
      }}
    >
      <Box
        sx={{
          flex: 1,
          minWidth: 0,
          display: 'flex',
          gap: 1.25,
          flexWrap: 'nowrap',
          alignItems: 'center',
          overflowX: 'auto',
          '& > *': { flexShrink: 0 },
          pt: '9px',
          mt: '-9px',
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

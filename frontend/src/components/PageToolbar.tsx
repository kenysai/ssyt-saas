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
        gap: 1,
        mb: 2,
        flexWrap: 'wrap',
        alignItems: 'center',
        '& .MuiOutlinedInput-root': { height: CONTROL_HEIGHT },
        '& .MuiButton-root': { height: CONTROL_HEIGHT },
      }}
    >
      {filters}
      <Box sx={{ flexGrow: 1 }} />
      {actions}
    </Box>
  )
}

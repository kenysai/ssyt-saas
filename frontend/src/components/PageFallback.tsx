import { Box, CircularProgress } from '@mui/material'

// Suspense fallback for lazily loaded route pages.
export function PageFallback() {
  return (
    <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100%', minHeight: 200 }}>
      <CircularProgress />
    </Box>
  )
}

import type { ReactNode } from 'react'
import { Box, Container, Typography } from '@mui/material'

interface PublicLayoutProps {
  children: ReactNode
  // The width of the content column in px; a phone gets the whole screen.
  width?: number
}

// The frame of a page a person opens from a link, with no login and none of the app's menu: the brand mark, then
// the page in a narrow column that is made for a phone first. The pages behind such links (the interviewer's
// feedback, later the candidate's offer) are put in it instead of building a frame of their own.
export function PublicLayout({ children, width = 672 }: PublicLayoutProps) {
  return (
    <Box sx={{ minHeight: '100vh', bgcolor: 'background.default', py: { xs: 2, sm: 4 } }}>
      <Container maxWidth={false} disableGutters sx={{ maxWidth: width, px: { xs: 1.5, sm: 2 } }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 1.5, mb: 3 }}>
          <Box
            sx={{
              width: 32,
              height: 32,
              borderRadius: '10px',
              bgcolor: 'primary.main',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              boxShadow: '0 4px 12px rgba(79,70,229,0.35)',
            }}
          >
            <Typography sx={{ color: '#fff', fontSize: '0.9375rem', fontWeight: 700, lineHeight: 1 }}>D</Typography>
          </Box>
          <Typography sx={{ fontWeight: 700, fontSize: '1.0625rem', color: 'text.primary', letterSpacing: '-0.02em' }}>DGT SaaS</Typography>
        </Box>
        {children}
      </Container>
    </Box>
  )
}

import type { ReactNode } from 'react'
import { Box, Container } from '@mui/material'
import logoColor from '@/assets/logo-color.png'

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
        <Box sx={{ display: 'flex', justifyContent: 'center', mb: 3 }}>
          <Box component="img" src={logoColor} alt="盛世云图" sx={{ height: 40, width: 'auto' }} />
        </Box>
        {children}
      </Container>
    </Box>
  )
}

import { Box, Card, CardContent } from '@mui/material'

interface PublicLayoutProps {
  children: React.ReactNode
}

// Layout for unauthenticated, token-based candidate/interviewer-facing pages
// (offer self-service, interview feedback, exam taking). Same centered-card
// structure as AuthLayout, but wider (these pages show more content than a
// login form) and with no auth-state dependency.
export function PublicLayout({ children }: PublicLayoutProps) {
  return (
    <Box
      sx={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        bgcolor: 'background.default',
        p: 2,
      }}
    >
      <Card sx={{ maxWidth: 720, width: '100%' }}>
        <CardContent sx={{ p: 4 }}>{children}</CardContent>
      </Card>
    </Box>
  )
}

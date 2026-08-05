import { Box, Card, CardContent, Typography } from '@mui/material'

interface AuthLayoutProps {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  return (
    <Box
      sx={{
        minHeight: '100vh',
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        bgcolor: 'background.default',
        gap: 2,
      }}
    >
      {/* Brand mark */}
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
        <Box
          sx={{
            width: 36,
            height: 36,
            borderRadius: '10px',
            bgcolor: 'primary.main',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            boxShadow: '0 4px 12px rgba(79,70,229,0.35)',
          }}
        >
          <Typography sx={{ color: '#fff', fontSize: '1rem', fontWeight: 700, lineHeight: 1 }}>D</Typography>
        </Box>
        <Typography sx={{ fontWeight: 700, fontSize: '1.125rem', color: 'text.primary', letterSpacing: '-0.02em' }}>
          DGT SaaS
        </Typography>
      </Box>

      <Card sx={{ width: 400, maxWidth: '90vw' }}>
        <CardContent sx={{ p: 4 }}>{children}</CardContent>
      </Card>
    </Box>
  )
}

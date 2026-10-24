import { Box, Card, CardContent } from '@mui/material'
import logoColor from '@/assets/logo-color.png'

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
      <Box component="img" src={logoColor} alt="盛世云图" sx={{ height: 44, width: 'auto' }} />

      <Card sx={{ width: 400, maxWidth: '90vw' }}>
        <CardContent sx={{ p: 4 }}>{children}</CardContent>
      </Card>
    </Box>
  )
}

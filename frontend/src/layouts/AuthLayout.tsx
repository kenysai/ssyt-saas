import { Box } from '@/ui'
import { BrandLogo } from '@/components/BrandLogo'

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
      <BrandLogo height={44} />

      <Box
        sx={{
          width: 400,
          maxWidth: '90vw',
          bgcolor: 'background.paper',
          borderRadius: 1,
          boxShadow: '0px 1px 3px rgba(0,0,0,0.12), 0px 1px 2px rgba(0,0,0,0.24)',
          p: 4,
        }}
      >
        {children}
      </Box>
    </Box>
  )
}

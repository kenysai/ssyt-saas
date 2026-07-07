import { useEffect, useMemo } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { ThemeProvider, CssBaseline, createTheme } from '@mui/material'
import { zhCN, enUS } from '@mui/material/locale'
import { useTranslation } from 'react-i18next'
import dayjs from 'dayjs'
import 'dayjs/locale/zh-cn'
import 'dayjs/locale/en'
import { ToastProvider } from '@/components/ToastProvider'
import baseTheme from '@/theme/theme'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
})

interface ProvidersProps {
  children: React.ReactNode
}

function ThemeAndLocaleProvider({ children }: ProvidersProps) {
  const { i18n } = useTranslation()
  const lang = i18n.language

  useEffect(() => {
    dayjs.locale(lang === 'zh' ? 'zh-cn' : 'en')
  }, [lang])

  const theme = useMemo(
    () => createTheme(baseTheme, lang === 'zh' ? zhCN : enUS),
    [lang],
  )

  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <ToastProvider>{children}</ToastProvider>
    </ThemeProvider>
  )
}

export function Providers({ children }: ProvidersProps) {
  return (
    <QueryClientProvider client={queryClient}>
      <ThemeAndLocaleProvider>{children}</ThemeAndLocaleProvider>
    </QueryClientProvider>
  )
}

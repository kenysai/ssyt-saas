import { useEffect } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import dayjs from 'dayjs'
import 'dayjs/locale/zh-cn'
import 'dayjs/locale/en'
import { ConfigProvider } from 'antd'
import zhCNantd from 'antd/locale/zh_CN'
import enUSantd from 'antd/locale/en_US'
import { ToastProvider } from '@/components/ToastProvider'
import antdTheme from '@/theme/antdTheme'
import { formConfig } from '@/theme/formConfig'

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

  return (
    // autoInsertSpace is off so a two-character label stays one word ("删除", not "删 除").
    // form carries what every form in the app agrees on: the required mark as a span, not generated content.
    // The shape language of HeroUI: controls are a soft fill with no resting outline, and buttons
    // are filled rather than drawn as rectangles. Set once here rather than on every call site.
    <ConfigProvider
      theme={antdTheme}
      locale={lang === 'zh' ? zhCNantd : enUSantd}
      button={{ autoInsertSpace: false, variant: 'filled' }}
      input={{ variant: 'filled' }}
      select={{ variant: 'filled' }}
      cascader={{ variant: 'filled' }}
      modal={{ mask: { blur: true } }}
      drawer={{ mask: { blur: true } }}
      form={formConfig}
    >
      <ToastProvider>{children}</ToastProvider>
    </ConfigProvider>
  )
}

export function Providers({ children }: ProvidersProps) {
  return (
    <QueryClientProvider client={queryClient}>
      <ThemeAndLocaleProvider>{children}</ThemeAndLocaleProvider>
    </QueryClientProvider>
  )
}

import type { ReactElement } from 'react'
import { render } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ThemeProvider } from '@mui/material'
import { ConfigProvider } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import antdTheme from '@/theme/antdTheme'
import { ToastProvider } from '@/components/ToastProvider'
import theme from '@/theme/theme'

// jsdom never fires transitionend, so an overlay that is closing would stay in the DOM for good.
// Turning antd's motion off in tests makes a closed dialog or drawer go away at once, as MUI did.
const testAntdTheme = { ...antdTheme, token: { ...antdTheme.token, motion: false } }

export function renderWithProviders(ui: ReactElement, { route = '/' }: { route?: string } = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <ThemeProvider theme={theme}>
          <ConfigProvider theme={testAntdTheme} locale={zhCN} button={{ autoInsertSpace: false }}>
            <ToastProvider>{ui}</ToastProvider>
          </ConfigProvider>
        </ThemeProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

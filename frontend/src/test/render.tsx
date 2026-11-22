import type { ReactElement } from 'react'
import { render } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ConfigProvider } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import antdTheme from '@/theme/antdTheme'
import { formConfig } from '@/theme/formConfig'
import { ToastProvider } from '@/components/ToastProvider'

// jsdom never fires transitionend, so an overlay that is closing would stay in the DOM for good.
// Turning antd's motion off in tests makes a closed dialog or drawer go away at once, as MUI did.
const testAntdTheme = { ...antdTheme, token: { ...antdTheme.token, motion: false } }

export function renderWithProviders(ui: ReactElement, { route = '/' }: { route?: string } = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <ConfigProvider
          theme={testAntdTheme}
          locale={zhCN}
          button={{ autoInsertSpace: false }}
          input={{ variant: 'filled' }}
          select={{ variant: 'filled' }}
          cascader={{ variant: 'filled' }}
          form={formConfig}
        >
          <ToastProvider>{ui}</ToastProvider>
        </ConfigProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

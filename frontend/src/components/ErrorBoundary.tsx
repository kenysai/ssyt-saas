import { Component, type ErrorInfo, type ReactNode } from 'react'
import { Alert, Button } from 'antd'
import { Translation } from 'react-i18next'
import { Box } from '@/ui'

interface ErrorBoundaryProps {
  children: ReactNode
  resetKey?: string // when it changes (the route did), a shown error is cleared and the children are tried again
}

// Keeps an error thrown while rendering a page inside the layout: the menu stays usable and the user is told, instead
// of the whole application going white.
export class ErrorBoundary extends Component<ErrorBoundaryProps, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Page render failed', error, info.componentStack)
  }

  componentDidUpdate(prev: ErrorBoundaryProps) {
    if (this.state.failed && prev.resetKey !== this.props.resetKey) this.setState({ failed: false })
  }

  render() {
    if (!this.state.failed) return this.props.children
    return (
      <Translation>
        {(t) => (
          <Box sx={{ p: 3 }}>
            <Alert
              type="error"
              showIcon
              title={
                <>
                  <strong>{t('common.message.pageErrorTitle')}</strong> {t('common.message.pageError')}
                </>
              }
              action={<Button size="small" onClick={() => window.location.reload()}>{t('common.action.reload')}</Button>}
            />
          </Box>
        )}
      </Translation>
    )
  }
}

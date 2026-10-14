import { Component, type ErrorInfo, type ReactNode } from 'react'
import { Alert, Box, Button } from '@mui/material'
import { useTranslation } from 'react-i18next'

function ErrorFallback() {
  const { t } = useTranslation()
  return (
    <Box sx={{ p: 3 }}>
      <Alert severity="error" action={<Button color="inherit" size="small" onClick={() => window.location.reload()}>{t('common.action.reload')}</Button>}>
        <strong>{t('common.message.pageErrorTitle')}</strong> {t('common.message.pageError')}
      </Alert>
    </Box>
  )
}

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
    return this.state.failed ? <ErrorFallback /> : this.props.children
  }
}

import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Alert, Button } from 'antd'
import { CloseOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box } from '@/ui'
import { ToastContext, type ToastContextType, type ToastSeverity } from './useToast'

const TOAST_MS = 4000

interface VisibleToast {
  id: number
  message: string
  severity: ToastSeverity
}

// One toast at a time, in the top-right corner. It replaces the previous message
// instead of stacking, and a click elsewhere never dismisses it: the click that
// raises a toast would otherwise close it at once.
export function ToastProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation()
  const [toast, setToast] = useState<VisibleToast | null>(null)

  // Stable context value (only uses state setters), so consumers can safely
  // list `toast` in hook dependency arrays.
  const value = useMemo<ToastContextType>(() => {
    let nextId = 0
    const showToast = (message: string, severity: ToastSeverity = 'info') => {
      nextId += 1
      setToast({ id: nextId, message, severity })
    }
    return {
      showToast,
      success: (message) => showToast(message, 'success'),
      error: (message) => showToast(message, 'error'),
      warning: (message) => showToast(message, 'warning'),
      info: (message) => showToast(message, 'info'),
    }
  }, [])

  useEffect(() => {
    if (!toast) return
    const timer = setTimeout(() => setToast((current) => (current?.id === toast.id ? null : current)), TOAST_MS)
    return () => clearTimeout(timer)
  }, [toast])

  return (
    <ToastContext.Provider value={value}>
      {children}
      {/* The toast lives outside the app tree and only while there is one, so a screen that renders
          nothing leaves no DOM behind */}
      {toast &&
        createPortal(
          <Box
            data-testid="toast-region"
            sx={{
              position: 'fixed',
              top: 16,
              right: 16,
              zIndex: 2000,
              display: 'flex',
              flexDirection: 'column',
              gap: 1,
              maxWidth: 420,
              pointerEvents: 'none',
            }}
          >
            <Alert
              type={toast.severity}
              title={toast.message}
              showIcon
              style={{ pointerEvents: 'auto', boxShadow: '0 8px 24px -8px rgba(24, 24, 27, 0.18)' }}
              action={
                <Button
                  type="text"
                  size="small"
                  aria-label={t('common.action.close')}
                  icon={<CloseOutlined aria-hidden />}
                  onClick={() => setToast(null)}
                />
              }
            />
          </Box>,
          document.body,
        )}
    </ToastContext.Provider>
  )
}

import { useState, useMemo, ReactNode } from 'react'
import { Snackbar, Alert, AlertColor } from '@mui/material'
import { ToastContext, type ToastContextType } from './useToast'

export function ToastProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false)
  const [message, setMessage] = useState('')
  const [severity, setSeverity] = useState<AlertColor>('info')

  // Stable context value (only uses state setters), so consumers can safely
  // list `toast` in hook dependency arrays.
  const value = useMemo<ToastContextType>(() => {
    const showToast = (msg: string, sev: AlertColor = 'info') => {
      setMessage(msg)
      setSeverity(sev)
      setOpen(true)
    }
    return {
      showToast,
      success: (msg) => showToast(msg, 'success'),
      error: (msg) => showToast(msg, 'error'),
      warning: (msg) => showToast(msg, 'warning'),
      info: (msg) => showToast(msg, 'info'),
    }
  }, [])

  // A click elsewhere must not dismiss the message: the click that raises a new toast would dismiss it at once.
  const handleClose = (_event?: unknown, reason?: string) => {
    if (reason === 'clickaway') return
    setOpen(false)
  }

  return (
    <ToastContext.Provider value={value}>
      {children}
      <Snackbar
        open={open}
        autoHideDuration={4000}
        onClose={handleClose}
        anchorOrigin={{ vertical: 'top', horizontal: 'right' }}
      >
        <Alert onClose={handleClose} severity={severity} sx={{ width: '100%' }}>
          {message}
        </Alert>
      </Snackbar>
    </ToastContext.Provider>
  )
}

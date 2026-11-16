import { createContext, useContext } from 'react'

export type ToastSeverity = 'success' | 'error' | 'warning' | 'info'

export interface ToastContextType {
  showToast: (message: string, severity?: ToastSeverity) => void
  success: (message: string) => void
  error: (message: string) => void
  warning: (message: string) => void
  info: (message: string) => void
}

export const ToastContext = createContext<ToastContextType | undefined>(undefined)

export function useToast() {
  const context = useContext(ToastContext)
  if (!context) {
    throw new Error('useToast must be used within a ToastProvider')
  }
  return context
}

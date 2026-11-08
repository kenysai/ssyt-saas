import { useTranslation } from 'react-i18next'
import { Modal } from 'antd'

interface ConfirmDialogProps {
  open: boolean
  title: string
  message: string
  onConfirm: () => void
  onCancel: () => void
  confirmText?: string
  cancelText?: string
  confirmColor?: 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'
  loading?: boolean
}

// `confirmColor="error"` marks a destructive action; anything else confirms normally.
const DANGER = new Set<ConfirmDialogProps['confirmColor']>(['error', 'warning'])

export function ConfirmDialog({
  open,
  title,
  message,
  onConfirm,
  onCancel,
  confirmText,
  cancelText,
  confirmColor = 'primary',
  loading = false,
}: ConfirmDialogProps) {
  const { t } = useTranslation()
  const resolvedConfirmText = confirmText ?? t('common.action.confirm')
  const resolvedCancelText = cancelText ?? t('common.action.cancel')

  return (
    <Modal
      open={open}
      title={title}
      onOk={onConfirm}
      onCancel={onCancel}
      okText={resolvedConfirmText}
      cancelText={resolvedCancelText}
      confirmLoading={loading}
      okButtonProps={{ danger: DANGER.has(confirmColor) }}
      mask={{ closable: false }}
      destroyOnHidden
    >
      {message}
    </Modal>
  )
}

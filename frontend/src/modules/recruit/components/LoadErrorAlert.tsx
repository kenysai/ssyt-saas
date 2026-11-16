import { Alert, Button } from 'antd'
import { useTranslation } from 'react-i18next'

// What a recruitment page shows in place of its data when the data could not be loaded.
export function LoadErrorAlert({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <Alert
      type="error"
      style={{ flexShrink: 0 }}
      title={t('recruit.message.loadFailed')}
      action={<Button size="small" onClick={onRetry}>{t('recruit.action.retry')}</Button>}
    />
  )
}

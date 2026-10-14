import { Alert, Button } from '@mui/material'
import { useTranslation } from 'react-i18next'

// What a recruitment page shows in place of its data when the data could not be loaded.
export function LoadErrorAlert({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <Alert severity="error" sx={{ flexShrink: 0 }} action={<Button color="inherit" size="small" onClick={onRetry}>{t('recruit.action.retry')}</Button>}>
      {t('recruit.message.loadFailed')}
    </Alert>
  )
}

import { Alert } from '@mui/material'
import { useTranslation } from 'react-i18next'

// The numbers a text states that could not be found in the data it was made from (it only warns: a total the model
// worked out itself is listed too).
export function UnverifiedNote({ numbers }: { numbers: string[] }) {
  const { t } = useTranslation()
  if (numbers.length === 0) return null
  return <Alert severity="warning" sx={{ mt: 1 }}>{t('recruitReport.insight.unverified', { numbers: numbers.join('、') })}</Alert>
}

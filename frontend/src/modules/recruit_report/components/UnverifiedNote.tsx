import { Alert } from 'antd'
import { useTranslation } from 'react-i18next'
import { listJoin } from '@/utils/list'

// The numbers a text states that could not be found in the data it was made from (it only warns: a total the model
// worked out itself is listed too).
export function UnverifiedNote({ numbers }: { numbers: string[] }) {
  const { t } = useTranslation()
  if (numbers.length === 0) return null
  return <Alert type="warning" style={{ marginTop: 8 }} title={t('recruitReport.insight.unverified', { numbers: listJoin(numbers) })} />
}

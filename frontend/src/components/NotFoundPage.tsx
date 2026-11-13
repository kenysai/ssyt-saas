import { Button, Result } from 'antd'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'

/**
 * The screen for an address the app does not know. Without it, a mistyped or stale link rendered the frame
 * with nothing inside it: no word, no way back.
 */
export function NotFoundPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  return (
    <Result
      status="404"
      title={t('common.error.notFound')}
      subTitle={t('common.error.notFoundDetail')}
      extra={<Button type="primary" onClick={() => navigate('/')}>{t('common.error.backHome')}</Button>}
    />
  )
}

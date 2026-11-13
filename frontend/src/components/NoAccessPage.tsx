import { Result } from 'antd'
import { useTranslation } from 'react-i18next'

/**
 * The screen shown when a page's own permission check refuses the user.
 *
 * Every page that asks for a permission of its own (the menu entry is only a convenience there) drew its own
 * "no access" notice: a hand-placed heading and a paragraph, six times over. They now share one screen, which
 * is the same mark antd puts on a refused request.
 */
export function NoAccessPage() {
  const { t } = useTranslation()
  return (
    <Result
      status="403"
      title={t('common.error.noAccess')}
      subTitle={t('common.error.noAccessDetail')}
    />
  )
}

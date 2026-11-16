import { Spin } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box } from './Box'
import type { Sx } from './css'

interface LoadingProps {
  size?: 'small' | 'default' | 'large'
  // Where the spinner sits, when the default centre is wrong: an inline caption, a padded panel.
  sx?: Sx
}

/**
 * The one "still fetching" mark.
 *
 * Pages used to write the word 加载中… in a `Text`, so the loading state looked like the content it stood
 * for — and every page picked its own padding and alignment around it. A spinner says it in one glance, and
 * a screen reader hears the same name everywhere.
 */
export function Loading({ size = 'default', sx }: LoadingProps) {
  const { t } = useTranslation()
  return (
    <Box
      role="progressbar"
      aria-label={t('common.message.loading')}
      sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', ...sx }}
    >
      <Spin size={size} />
    </Box>
  )
}

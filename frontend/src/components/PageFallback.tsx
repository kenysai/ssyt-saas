import { Spin } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box } from '@/ui'

// Suspense fallback for lazily loaded route pages. The progressbar role is what the E2E settle
// helpers wait on, so it stays even though antd's Spin has no role of its own.
export function PageFallback() {
  const { t } = useTranslation()
  return (
    <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100%', minHeight: 200 }}>
      <Box role="progressbar" aria-label={t('common.label.loading')}>
        <Spin />
      </Box>
    </Box>
  )
}

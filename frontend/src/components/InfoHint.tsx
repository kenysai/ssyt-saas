import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { InfoOutlined } from '@mui/icons-material'
import { Tooltip } from '@mui/material'

// A quiet ⓘ beside a heading: the explanation lives in a tooltip instead of a permanent banner.
export function InfoHint({ title }: { title: ReactNode }) {
  const { t } = useTranslation()
  return (
    <Tooltip title={title} describeChild>
      <InfoOutlined
        data-testid="info-hint"
        aria-label={t('common.label.hint')}
        sx={{ fontSize: 16, color: 'text.secondary', ml: 0.5, verticalAlign: 'middle', cursor: 'help' }}
      />
    </Tooltip>
  )
}

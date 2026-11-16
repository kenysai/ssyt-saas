import { Tag, Tooltip } from 'antd'
import { FailIcon, PassIcon } from '@/ui/icons'
import { useTranslation } from 'react-i18next'
import type { Mandatory } from '../api'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

// The verdict on the job's must-have conditions: a badge whose hover lists every condition with the evidence for it.
// Nothing is shown without conditions (the job named none, or the analysis predates the verdict).
export function MandatoryBadge({ mandatory }: { mandatory: Mandatory }) {
  const { t } = useTranslation()
  if (mandatory.items.length === 0) return null
  const passed = mandatory.passed

  return (
    <Tooltip
      styles={{ root: { maxWidth: 360 } }}
      title={
        <Box>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, mb: 0.5 }}>
            <Text variant="caption" sx={{ fontWeight: 600 }}>{t('recruit.intake.mandatory.title')}</Text>
            <Text variant="caption">{t(passed ? 'recruit.intake.mandatory.allMet' : 'recruit.intake.mandatory.notMet')}</Text>
          </Box>
          {mandatory.items.map((it, i) => (
            <Box key={i} sx={{ borderTop: 1, borderColor: 'divider', pt: 0.5, mt: 0.5 }}>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2 }}>
                <Text variant="caption">{it.requirement}</Text>
                <Text variant="caption" sx={{ flexShrink: 0 }}>
                  {t(it.met ? 'recruit.intake.mandatory.met' : 'recruit.intake.mandatory.unmet')}
                </Text>
              </Box>
              {it.evidence && <Text variant="caption" component="div" sx={{ opacity: 0.8 }}>{t('recruit.intake.mandatory.evidence', { text: it.evidence })}</Text>}
            </Box>
          ))}
          {mandatory.summary && <Text variant="caption" component="div" sx={{ mt: 0.5 }}>{mandatory.summary}</Text>}
          {!passed && <Text variant="caption" component="div" sx={{ mt: 0.5, fontWeight: 600 }}>{t('recruit.intake.mandatory.advice')}</Text>}
        </Box>
      }
    >
      <Tag
        icon={passed ? <PassIcon aria-hidden /> : <FailIcon aria-hidden />}
        tabIndex={0}
        style={{ color: passed ? palette.success.text : palette.error.text, borderColor: 'currentColor' }}
      >
        {t(passed ? 'recruit.intake.mandatory.badgePass' : 'recruit.intake.mandatory.badgeFail')}
      </Tag>
    </Tooltip>
  )
}

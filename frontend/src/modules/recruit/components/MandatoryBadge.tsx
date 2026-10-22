import { Box, Chip, Tooltip, Typography } from '@mui/material'
import { CheckCircle as PassIcon, Cancel as FailIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import type { Mandatory } from '../api'

// The verdict on the job's must-have conditions: a badge whose hover lists every condition with the evidence for it.
// Nothing is shown without conditions (the job named none, or the analysis predates the verdict).
export function MandatoryBadge({ mandatory }: { mandatory: Mandatory }) {
  const { t } = useTranslation()
  if (mandatory.items.length === 0) return null
  const passed = mandatory.passed
  const tone = passed ? 'success.main' : 'error.main'

  return (
    <Tooltip
      slotProps={{ tooltip: { sx: { maxWidth: 360, p: 1.5 } } }}
      title={
        <Box>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, mb: 0.5 }}>
            <Typography variant="caption" sx={{ fontWeight: 600 }}>{t('recruit.intake.mandatory.title')}</Typography>
            <Typography variant="caption">{t(passed ? 'recruit.intake.mandatory.allMet' : 'recruit.intake.mandatory.notMet')}</Typography>
          </Box>
          {mandatory.items.map((it, i) => (
            <Box key={i} sx={{ borderTop: 1, borderColor: 'divider', pt: 0.5, mt: 0.5 }}>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2 }}>
                <Typography variant="caption">{it.requirement}</Typography>
                <Typography variant="caption" sx={{ flexShrink: 0 }}>{t(it.met ? 'recruit.intake.mandatory.met' : 'recruit.intake.mandatory.unmet')}</Typography>
              </Box>
              {it.evidence && <Typography variant="caption" component="div" sx={{ opacity: 0.8 }}>{t('recruit.intake.mandatory.evidence', { text: it.evidence })}</Typography>}
            </Box>
          ))}
          {mandatory.summary && <Typography variant="caption" component="div" sx={{ mt: 0.5 }}>{mandatory.summary}</Typography>}
          {!passed && <Typography variant="caption" component="div" sx={{ mt: 0.5, fontWeight: 600 }}>{t('recruit.intake.mandatory.advice')}</Typography>}
        </Box>
      }
    >
      <Chip
        size="small"
        variant="outlined"
        icon={passed ? <PassIcon /> : <FailIcon />}
        label={t(passed ? 'recruit.intake.mandatory.badgePass' : 'recruit.intake.mandatory.badgeFail')}
        sx={{ color: tone, borderColor: tone, '& .MuiChip-icon': { color: tone } }}
        tabIndex={0}
      />
    </Tooltip>
  )
}

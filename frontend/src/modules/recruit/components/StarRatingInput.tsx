import { Box, IconButton, Typography } from '@mui/material'
import { Star as StarIcon, StarBorder as StarBorderIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { toggleRating } from '../interviewUtils'

interface StarRatingInputProps {
  label: string
  value: number | null
  onChange: (value: number | null) => void
  disabled?: boolean
}

// One rating from 1 to 5 stars, or none: clicking the star that is already the rating takes it back.
export function StarRatingInput({ label, value, onChange, disabled }: StarRatingInputProps) {
  const { t } = useTranslation()
  return (
    <Box role="group" aria-label={label} sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
      <Typography variant="body2" color="text.secondary" sx={{ width: 72, flexShrink: 0 }}>{label}</Typography>
      <Box sx={{ display: 'flex' }}>
        {[1, 2, 3, 4, 5].map((n) => (
          <IconButton
            key={n}
            size="small"
            disabled={disabled}
            aria-label={t('recruit.label.stars', { count: n })}
            aria-pressed={value === n}
            onClick={() => onChange(toggleRating(value, n))}
            sx={{ p: 0.25, color: n <= (value ?? 0) ? 'warning.main' : 'action.disabled' }}
          >
            {n <= (value ?? 0) ? <StarIcon /> : <StarBorderIcon />}
          </IconButton>
        ))}
      </Box>
      {value != null && <Typography variant="caption" color="text.secondary">{t('recruit.label.ratingOutOf', { count: value })}</Typography>}
    </Box>
  )
}

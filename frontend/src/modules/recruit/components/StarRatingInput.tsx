import { Button } from 'antd'
import { StarFilled, StarOutlined } from '@/ui/icons'
import { useTranslation } from 'react-i18next'
import { toggleRating } from '../interviewUtils'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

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
      <Text variant="body2" color="text.secondary" sx={{ width: 72, flexShrink: 0 }}>{label}</Text>
      <Box sx={{ display: 'flex' }}>
        {[1, 2, 3, 4, 5].map((n) => (
          <Button
            key={n}
            type="text"
            size="small"
            disabled={disabled}
            aria-label={t('recruit.label.stars', { count: n })}
            aria-pressed={value === n}
            onClick={() => onChange(toggleRating(value, n))}
            style={{ padding: 2, color: n <= (value ?? 0) ? palette.warning.main : palette.grey[400] }}
            icon={n <= (value ?? 0) ? <StarFilled aria-hidden /> : <StarOutlined aria-hidden />}
          />
        ))}
      </Box>
      {value != null && <Text variant="caption" color="text.secondary">{t('recruit.label.ratingOutOf', { count: value })}</Text>}
    </Box>
  )
}

import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Button, Chip, IconButton, Popover, TextField, Typography } from '@mui/material'
import { ChevronLeft as PrevIcon, ChevronRight as NextIcon } from '@mui/icons-material'

export interface MonthRange {
  start: string // 'YYYY-MM'
  end: string // 'YYYY-MM'
}

interface MonthRangePickerProps {
  value: MonthRange
  onChange: (range: MonthRange) => void
  label?: string
  size?: 'small' | 'medium'
  minWidth?: number
  maxMonths?: number
  disabled?: boolean
}

// 'YYYY-MM' <-> absolute month index
const toIndex = (v: string) => {
  const [y, m] = v.split('-').map(Number)
  return y * 12 + (m - 1)
}
const fromIndex = (i: number) => `${Math.floor(i / 12)}-${String((i % 12) + 1).padStart(2, '0')}`

const PRESETS = [1, 3, 6, 12]

// One end of the range in the summary at the top of the popover. The end being chosen is outlined,
// so it is clear which month the next click sets.
function RangeEnd({ label, value, active, muted }: { label: string; value: string; active: boolean; muted?: boolean }) {
  return (
    <Box sx={{ flex: 1, px: 1, py: 0.5, borderRadius: 1, border: 1, borderColor: active ? 'primary.main' : 'divider' }}>
      <Typography variant="caption" color="text.secondary" sx={{ display: 'block', lineHeight: 1.2 }}>{label}</Typography>
      <Typography variant="body2" color={muted ? 'text.disabled' : 'text.primary'}>{value}</Typography>
    </Box>
  )
}

export function MonthRangePicker({ value, onChange, label, size = 'small', minWidth, maxMonths = 12, disabled }: MonthRangePickerProps) {
  const { t, i18n } = useTranslation()
  const [anchor, setAnchor] = useState<HTMLElement | null>(null)
  const [pendingStart, setPendingStart] = useState<number | null>(null)
  const [hover, setHover] = useState<number | null>(null)
  const [year, setYear] = useState(() => Number(value.start.slice(0, 4)))

  const isSingleMonth = value.start === value.end
  const text = isSingleMonth ? value.start : `${value.start} ~ ${value.end}`
  const resolvedWidth = minWidth ?? (isSingleMonth ? 120 : 185)
  const monthName = (m: number) => new Date(2000, m, 1).toLocaleString(i18n.language?.startsWith('zh') ? 'zh-CN' : 'en-US', { month: 'short' })

  const open = (el: HTMLElement) => {
    setPendingStart(null)
    setHover(null)
    setYear(Number(value.start.slice(0, 4)))
    setAnchor(el)
  }
  const close = () => {
    setAnchor(null)
    setPendingStart(null)
    setHover(null)
  }
  const emit = (a: number, b: number) => {
    onChange({ start: fromIndex(Math.min(a, b)), end: fromIndex(Math.max(a, b)) })
    close()
  }

  const pick = (idx: number) => {
    if (pendingStart === null) setPendingStart(idx)
    else emit(pendingStart, idx)
  }

  const applyPreset = (n: number) => {
    const now = new Date()
    const cur = now.getFullYear() * 12 + now.getMonth()
    emit(cur - (n - 1), cur)
  }

  // while choosing, preview the span between the start and the hovered month
  const rangeA = pendingStart ?? toIndex(value.start)
  const rangeB = pendingStart !== null ? (hover ?? pendingStart) : toIndex(value.end)
  const lo = Math.min(rangeA, rangeB)
  const hi = Math.max(rangeA, rangeB)
  // The summary: before the first click it shows the current range; after it, the picked start and
  // the month under the pointer as the end (none yet until the pointer is over a month).
  const choosing = pendingStart !== null
  const startText = fromIndex(lo)
  const endText = choosing && hover === null ? null : fromIndex(hi)

  return (
    <>
      <TextField
        label={label}
        size={size}
        value={text}
        disabled={disabled}
        onClick={(e) => !disabled && open(e.currentTarget)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            if (!disabled) open(e.currentTarget)
          }
        }}
        slotProps={{ input: { readOnly: true, sx: { cursor: 'pointer' } }, htmlInput: { sx: { cursor: 'pointer', minWidth: 0 } } }}
        sx={{ width: resolvedWidth, minWidth: resolvedWidth }}
      />
      <Popover
        open={!!anchor}
        anchorEl={anchor}
        onClose={close}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
      >
        <Box sx={{ p: 2, width: 280 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
            <RangeEnd label={t('common.monthRange.start')} value={startText} active={!choosing} />
            <Typography color="text.secondary" aria-hidden>→</Typography>
            <RangeEnd label={t('common.monthRange.end')} value={endText ?? t('common.monthRange.pickEnd')} active={choosing} muted={endText === null} />
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, my: 1, minHeight: 28 }}>
            <Typography variant="caption" color="text.secondary">
              {choosing ? t('common.monthRange.hintEnd') : t('common.monthRange.hintStart')}
            </Typography>
            {choosing && (
              <Button size="small" sx={{ flexShrink: 0 }} onClick={() => emit(pendingStart, pendingStart)}>
                {t('common.monthRange.onlyThisMonth')}
              </Button>
            )}
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
            <IconButton size="small" aria-label={t('common.monthRange.prevYear')} onClick={() => setYear((y) => y - 1)}>
              <PrevIcon fontSize="small" />
            </IconButton>
            <Typography variant="subtitle2">{year}</Typography>
            <IconButton size="small" aria-label={t('common.monthRange.nextYear')} onClick={() => setYear((y) => y + 1)}>
              <NextIcon fontSize="small" />
            </IconButton>
          </Box>
          <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 0.5 }}>
            {Array.from({ length: 12 }, (_, m) => {
              const idx = year * 12 + m
              const tooFar = pendingStart !== null && Math.abs(idx - pendingStart) >= maxMonths
              const inRange = idx >= lo && idx <= hi
              const isEdge = idx === lo || idx === hi
              return (
                <Button
                  key={m}
                  size="small"
                  disabled={tooFar}
                  variant={isEdge ? 'contained' : 'text'}
                  color={inRange ? 'primary' : 'inherit'}
                  sx={inRange && !isEdge ? { bgcolor: 'action.selected' } : undefined}
                  onClick={() => pick(idx)}
                  onMouseEnter={() => setHover(idx)}
                >
                  {monthName(m)}
                </Button>
              )
            })}
          </Box>
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 1 }}>
            {t('common.monthRange.maxHint', { count: maxMonths })}
          </Typography>
          <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 1 }}>
            {PRESETS.filter((n) => n <= maxMonths).map((n) => (
              <Chip key={n} size="small" clickable label={t(`common.monthRange.preset.m${n}`)} onClick={() => applyPreset(n)} />
            ))}
          </Box>
        </Box>
      </Popover>
    </>
  )
}

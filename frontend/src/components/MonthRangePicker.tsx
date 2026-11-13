import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Input, Popover, Tag } from 'antd'
import { LeftOutlined as PrevIcon, RightOutlined as NextIcon } from '@ant-design/icons'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

export interface MonthRange {
  start: string // 'YYYY-MM'
  end: string // 'YYYY-MM'
}

interface MonthRangePickerProps {
  value: MonthRange
  onChange: (range: MonthRange) => void
  label?: string
  // The name shown inside the box. It defaults to `label`, so a picker that is named at all names itself on
  // screen as well as to a screen reader: a box reading 2026-11 alone does not say which month it is.
  prefix?: string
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
    <Box
      sx={{
        flex: 1,
        px: 1,
        py: 0.5,
        borderRadius: 1,
        border: '1px solid',
        borderColor: active ? palette.primary.main : palette.divider,
      }}
    >
      <Text variant="caption" color="text.secondary" sx={{ display: 'block', lineHeight: 1.2 }}>{label}</Text>
      <Text variant="body2" color={muted ? 'text.disabled' : 'text.primary'}>{value}</Text>
    </Box>
  )
}

export function MonthRangePicker({ value, onChange, label, prefix, size = 'small', minWidth, maxMonths = 12, disabled }: MonthRangePickerProps) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const [pendingStart, setPendingStart] = useState<number | null>(null)
  const [hover, setHover] = useState<number | null>(null)
  const [year, setYear] = useState(() => Number(value.start.slice(0, 4)))

  const isSingleMonth = value.start === value.end
  const text = isSingleMonth ? value.start : `${value.start} ~ ${value.end}`
  const name = prefix ?? label
  // The box holds the name and the value, so it grows by the name: a CJK character is about 13px at this size,
  // a latin one about 8.
  const nameWidth = name ? [...name].reduce((w, ch) => w + (ch.charCodeAt(0) > 0x2e80 ? 13 : 8), 0) + 10 : 0
  const resolvedWidth = minWidth ?? (isSingleMonth ? 120 : 185) + nameWidth
  const monthName = (m: number) => new Date(2000, m, 1).toLocaleString(i18n.language?.startsWith('zh') ? 'zh-CN' : 'en-US', { month: 'short' })

  const resetAndOpen = () => {
    setPendingStart(null)
    setHover(null)
    setYear(Number(value.start.slice(0, 4)))
    setOpen(true)
  }
  const close = () => {
    setOpen(false)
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
    <Popover
      open={open}
      onOpenChange={(next) => (next ? resetAndOpen() : close())}
      trigger="click"
      placement="bottomLeft"
      content={
        <Box
          role="presentation"
          onKeyDown={(event) => {
            if (event.key === 'Escape') close()
          }}
          sx={{ p: 2, width: 280 }}
        >
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
            <RangeEnd label={t('common.monthRange.start')} value={startText} active={!choosing} />
            <Text color="text.secondary" aria-hidden>→</Text>
            <RangeEnd label={t('common.monthRange.end')} value={endText ?? t('common.monthRange.pickEnd')} active={choosing} muted={endText === null} />
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, my: 1, minHeight: 28 }}>
            <Text variant="caption" color="text.secondary">
              {choosing ? t('common.monthRange.hintEnd') : t('common.monthRange.hintStart')}
            </Text>
            {choosing && (
              <Button size="small" onClick={() => emit(pendingStart, pendingStart)}>
                {t('common.monthRange.onlyThisMonth')}
              </Button>
            )}
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
            <Button type="text" size="small" aria-label={t('common.monthRange.prevYear')} icon={<PrevIcon aria-hidden />} onClick={() => setYear((y) => y - 1)} />
            <Text variant="subtitle2">{year}</Text>
            <Button type="text" size="small" aria-label={t('common.monthRange.nextYear')} icon={<NextIcon aria-hidden />} onClick={() => setYear((y) => y + 1)} />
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
                  type={isEdge ? 'primary' : 'text'}
                  style={inRange && !isEdge ? { backgroundColor: 'rgba(79, 70, 229, 0.10)' } : undefined}
                  onClick={() => pick(idx)}
                  onMouseEnter={() => setHover(idx)}
                >
                  {monthName(m)}
                </Button>
              )
            })}
          </Box>
          <Text variant="caption" color="text.secondary" sx={{ display: 'block', mt: 1 }}>
            {t('common.monthRange.maxHint', { count: maxMonths })}
          </Text>
          <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 1 }}>
            {PRESETS.filter((n) => n <= maxMonths).map((n) => (
              <Tag key={n} style={{ cursor: 'pointer', marginInlineEnd: 0 }} onClick={() => applyPreset(n)}>
                {t(`common.monthRange.preset.m${n}`)}
              </Tag>
            ))}
          </Box>
        </Box>
      }
    >
      <Input
        aria-label={label}
        prefix={name}
        size={size === 'small' ? 'small' : 'middle'}
        value={text}
        disabled={disabled}
        readOnly
        style={{ width: resolvedWidth, minWidth: resolvedWidth, cursor: 'pointer' }}
      />
    </Popover>
  )
}

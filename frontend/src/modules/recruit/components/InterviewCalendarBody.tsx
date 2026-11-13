import { useMemo } from 'react'
import { Tag } from 'antd'
import { ClockCircleOutlined as PendingIcon, ThunderboltOutlined as SparkleIcon } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import type { CalendarItem } from '../api'
import {
  addDays, dayKey, hourMinute, isSameDay, layoutOverlaps, resultChipColor, resultLabel, resultTone, startOfMonth, startOfWeek, weekdayLabel, type CalendarView, type ResultTone,
} from '../interviewUtils'
import { CandidateStatusChip } from './CandidateStatusChip'

const DAY_START_HOUR = 9
const DAY_END_HOUR = 22
const HOUR_PX = 72 // the height of one hour; a card is as tall, so an interview an hour after another starts where the card above ends
const MAX_PER_MONTH_CELL = 3
const HOURS = Array.from({ length: DAY_END_HOUR - DAY_START_HOUR + 1 }, (_, i) => DAY_START_HOUR + i)
const GRID_HEIGHT = (DAY_END_HOUR - DAY_START_HOUR) * HOUR_PX + 24

// The colour of the bar at the left of an event: the result of the interview.
const BAR_COLOR: Record<ResultTone, string> = { default: 'grey.400', success: 'success.main', error: 'error.main', warning: 'warning.main', orange: '#fb923c' }

// The result tag of an event takes the semantic colour of the result.
const RESULT_TAG_COLORS: Record<string, string> = { default: 'default', success: 'success', error: 'error', warning: 'warning' }

const WEEKDAY_ORDER = [1, 2, 3, 4, 5, 6, 0] // Monday first

// An event is a button of its own: the browser's button look is reset, as MUI's ButtonBase did.
const BUTTON = { appearance: 'none', font: 'inherit', color: 'inherit', cursor: 'pointer', textAlign: 'left', padding: 0, margin: 0, minWidth: 0 } as const

// The lift of an interview that has a result (the first of MUI's shadows, which the theme kept).
const CARD_SHADOW = '0px 1px 3px 0px rgba(0,0,0,0.12), 0px 1px 1px 0px rgba(0,0,0,0.14), 0px 2px 1px -1px rgba(0,0,0,0.2)'

const groupByDay = (events: CalendarItem[]): Map<string, CalendarItem[]> => {
  const map = new Map<string, CalendarItem[]>()
  for (const e of events) {
    const d = new Date(e.appointment_time)
    if (Number.isNaN(d.getTime())) continue
    const key = dayKey(d)
    map.set(key, [...(map.get(key) ?? []), e])
  }
  return map
}

const statusOf = (e: CalendarItem) => ({ current_status: e.candidate_current_status, rejection_reason: null, rejection_note: null, rejected_by_name: null, rejected_at: null })

interface BodyProps {
  view: CalendarView
  cursor: Date
  events: CalendarItem[]
  onPick: (event: CalendarItem) => void
}

// The month, the week or the day of interviews. Times are the viewer's own.
export function InterviewCalendarBody({ view, cursor, events, onPick }: BodyProps) {
  if (view === 'month') return <MonthGrid cursor={cursor} events={events} onPick={onPick} />
  return <TimeGrid days={view === 'week' ? Array.from({ length: 7 }, (_, i) => addDays(startOfWeek(cursor), i)) : [cursor]} events={events} onPick={onPick} />
}

function MonthGrid({ cursor, events, onPick }: Omit<BodyProps, 'view'>) {
  const { t } = useTranslation()
  const byDay = useMemo(() => groupByDay(events), [events])
  const first = startOfWeek(startOfMonth(cursor))
  const cells = Array.from({ length: 42 }, (_, i) => addDays(first, i))
  const today = new Date()
  return (
    <Box>
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)', bgcolor: 'action.hover', borderBottom: 1, borderColor: 'divider' }}>
        {WEEKDAY_ORDER.map((w) => <Text key={w} variant="caption" color="text.secondary" sx={{ py: 1, textAlign: 'center' }}>{weekdayLabel(t, w)}</Text>)}
      </Box>
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)' }}>
        {cells.map((d) => {
          const inMonth = d.getMonth() === cursor.getMonth()
          const dayEvents = byDay.get(dayKey(d)) ?? []
          return (
            <Box key={dayKey(d)} data-testid="calendar-day" sx={{ minHeight: 110, p: 0.75, borderRight: 1, borderBottom: 1, borderColor: 'divider', bgcolor: inMonth ? 'background.paper' : 'action.hover' }}>
              <Text
                variant="caption"
                sx={isSameDay(d, today)
                  ? { display: 'inline-flex', width: 20, height: 20, alignItems: 'center', justifyContent: 'center', borderRadius: '50%', bgcolor: 'primary.main', color: '#fff', fontWeight: 600 }
                  : { color: inMonth ? 'text.secondary' : 'text.disabled' }}
              >
                {d.getDate()}
              </Text>
              <Box sx={{ mt: 0.5, display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                {dayEvents.slice(0, MAX_PER_MONTH_CELL).map((e) => <MonthEventBar key={e.id} event={e} onClick={() => onPick(e)} />)}
                {dayEvents.length > MAX_PER_MONTH_CELL && (
                  <Text variant="caption" color="text.secondary" sx={{ pl: 0.5 }}>{t('recruit.label.moreEvents', { count: dayEvents.length - MAX_PER_MONTH_CELL })}</Text>
                )}
              </Box>
            </Box>
          )
        })}
      </Box>
    </Box>
  )
}

function MonthEventBar({ event: e, onClick }: { event: CalendarItem; onClick: () => void }) {
  const { t } = useTranslation()
  const waiting = e.result === '待面试'
  const time = hourMinute(new Date(e.appointment_time))
  return (
    <Box
      component="button"
      type="button"
      data-testid="calendar-event"
      onClick={onClick}
      title={t('recruit.label.eventTitle', { time, name: e.candidate_name, result: resultLabel(t, e.result), interviewer: e.interviewer_name })}
      sx={{
        ...BUTTON, width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'flex-start', gap: 0.5, px: 0.5, py: 0.25, borderRadius: 0.5,
        fontSize: 11, lineHeight: 1.4, bgcolor: waiting ? 'background.paper' : 'action.selected', border: 1, borderStyle: waiting ? 'dashed' : 'solid',
        borderColor: waiting ? 'divider' : 'transparent',
      }}
    >
      <Box sx={{ width: 4, height: 12, borderRadius: 2, flexShrink: 0, bgcolor: BAR_COLOR[resultTone(e.result)] }} />
      <span style={{ fontFamily: 'monospace' }}>{time}</span>
      <Box component="span" sx={{ fontWeight: 600, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', flex: 1, minWidth: 0 }}>{e.candidate_name}</Box>
      {waiting && <PendingIcon style={{ fontSize: 10, color: palette.text.disabled }} aria-hidden />}
      <Box component="span" sx={{ fontSize: 10, opacity: 0.6, flexShrink: 0 }}>{t('recruit.label.roundShort', { n: e.round_number })}</Box>
    </Box>
  )
}

// The week (seven columns) and the day (one) share the hour grid: the events of a day stand side by side when they overlap.
function TimeGrid({ days, events, onPick }: { days: Date[]; events: CalendarItem[]; onPick: (event: CalendarItem) => void }) {
  const { t } = useTranslation()
  const byDay = useMemo(() => groupByDay(events), [events])
  const today = new Date()
  const single = days.length === 1
  const columns = `${single ? 80 : 64}px repeat(${days.length}, 1fr)`
  return (
    <Box>
      {!single && (
        <Box sx={{ display: 'grid', gridTemplateColumns: columns, bgcolor: 'action.hover', borderBottom: 1, borderColor: 'divider', position: 'sticky', top: 0, zIndex: 10 }}>
          <div />
          {days.map((d) => (
            <Box key={dayKey(d)} sx={{ textAlign: 'center', py: 1, borderLeft: 1, borderColor: 'divider' }}>
              <Text variant="caption" color="text.secondary" component="div">{weekdayLabel(t, d.getDay())}</Text>
              <Text sx={{ fontWeight: 600, color: isSameDay(d, today) ? 'primary.main' : 'text.primary' }}>{d.getMonth() + 1}/{d.getDate()}</Text>
            </Box>
          ))}
        </Box>
      )}
      <Box sx={{ display: 'grid', gridTemplateColumns: columns, height: GRID_HEIGHT }}>
        <Box sx={{ borderRight: 1, borderColor: 'divider' }}>
          {HOURS.map((h) => (
            <Text key={h} variant="caption" color="text.disabled" component="div" sx={{ height: HOUR_PX, pl: 0.5, pt: 0.5, borderBottom: 1, borderColor: 'divider' }}>
              {String(h).padStart(2, '0')}:00
            </Text>
          ))}
        </Box>
        {days.map((d) => <DayColumn key={dayKey(d)} events={byDay.get(dayKey(d)) ?? []} onPick={onPick} expanded={single} />)}
      </Box>
    </Box>
  )
}

function DayColumn({ events, onPick, expanded }: { events: CalendarItem[]; onPick: (event: CalendarItem) => void; expanded: boolean }) {
  const laidOut = useMemo(() => layoutOverlaps(events), [events])
  const cap = (DAY_END_HOUR - DAY_START_HOUR) * 60 - 30
  return (
    <Box sx={{ position: 'relative', borderLeft: 1, borderColor: 'divider' }}>
      {HOURS.map((h) => <Box key={h} sx={{ height: HOUR_PX, borderBottom: 1, borderColor: 'divider' }} />)}
      {laidOut.map(({ item, col, colCount }) => {
        const at = new Date(item.appointment_time)
        // an interview outside the hours shown sits at the edge of the grid
        const minutes = Math.max(0, (at.getHours() - DAY_START_HOUR) * 60 + at.getMinutes())
        return <EventCard key={item.id} event={item} top={Math.min(cap, minutes) * (HOUR_PX / 60)} col={col} colCount={colCount} expanded={expanded} onClick={() => onPick(item)} />
      })}
    </Box>
  )
}

function EventCard({ event: e, top, col, colCount, expanded, onClick }: { event: CalendarItem; top: number; col: number; colCount: number; expanded: boolean; onClick: () => void }) {
  const { t } = useTranslation()
  const waiting = e.result === '待面试'
  const width = 100 / colCount
  return (
    <Box
      component="button"
      type="button"
      data-testid="calendar-event"
      onClick={onClick}
      sx={{
        ...BUTTON,
        position: 'absolute', top, height: HOUR_PX - 2, left: `calc(${width * col}% + 2px)`, width: `calc(${width}% - 4px)`, zIndex: col + 1,
        display: 'flex', alignItems: 'stretch', justifyContent: 'flex-start', overflow: 'hidden', borderRadius: 1, bgcolor: 'background.paper',
        border: 1, borderStyle: waiting ? 'dashed' : 'solid', borderColor: 'divider', boxShadow: waiting ? 'none' : CARD_SHADOW,
      }}
    >
      <Box sx={{ width: 4, flexShrink: 0, bgcolor: BAR_COLOR[resultTone(e.result)] }} />
      <Box sx={{ flex: 1, minWidth: 0, px: 1, py: 0.75, display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 0.5, minWidth: 0 }}>
          <Text noWrap sx={{ fontSize: 13, fontWeight: 600, minWidth: 0 }}>
            {e.candidate_name}
            {e.job_title && <Text component="span" color="text.disabled" sx={{ fontSize: 13, fontWeight: 400 }}> · {e.job_title}</Text>}
          </Text>
          <Text component="span" color="warning.main" sx={{ fontSize: 10, display: 'inline-flex', alignItems: 'center', gap: 0.25, flexShrink: 0 }}>
            <SparkleIcon style={{ fontSize: 10 }} aria-hidden />{e.candidate_ai_score}
          </Text>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, '& .ant-tag': { height: 18, fontSize: 10, marginInlineEnd: 0 } }}>
          <Text component="span" sx={{ fontFamily: 'monospace', fontSize: 10, fontWeight: 600 }}>{hourMinute(new Date(e.appointment_time))}</Text>
          <Tag color={RESULT_TAG_COLORS[resultChipColor(e.result)]}>{resultLabel(t, e.result)}</Tag>
          <CandidateStatusChip candidate={statusOf(e)} />
        </Box>
        <Text noWrap color="text.secondary" sx={{ fontSize: 10 }}>
          {t('recruit.label.roundShort', { n: e.round_number })} · {e.interviewer_name}
          {expanded && e.candidate_phone && <span style={{ marginLeft: 8 }}>{e.candidate_phone}</span>}
        </Text>
      </Box>
    </Box>
  )
}

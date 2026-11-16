import { useMemo, useState } from 'react'
import { Button, Tooltip } from 'antd'
import { LeftOutlined as PrevIcon, RightOutlined as NextIcon, ReloadOutlined as RefreshIcon } from '@ant-design/icons'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ListPageShell } from '@/components'
import { Box, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { interviewApi, type CalendarItem } from '../api'
import { CandidateDetailDrawer } from '../components/CandidateDetailDrawer'
import { CreatorFilter } from '../components/CreatorFilter'
import { InterviewCalendarBody } from '../components/InterviewCalendarBody'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { QuickInterviewEditDialog } from '../components/QuickInterviewEditDialog'
import { calendarRange, calendarTitle, shiftCursor, toRfc3339, type CalendarView } from '../interviewUtils'
import { isBrokenResponse, listOf } from '../utils'

const VIEWS: CalendarView[] = ['month', 'week', 'day']
const VIEW_KEYS: Record<CalendarView, string> = { month: 'viewMonth', week: 'viewWeek', day: 'viewDay' }

// The interviews of everyone the viewer may see, by month, week (the default) or day, with a quick entry of the
// result and comment on a click.
export function InterviewCalendarPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))
  const [view, setView] = useState<CalendarView>('week')
  const [cursor, setCursor] = useState(() => new Date())
  const [creatorIds, setCreatorIds] = useState<string[]>([])
  const [quick, setQuick] = useState<CalendarItem | null>(null)
  const [fullId, setFullId] = useState<number | null>(null)

  const { start, end } = useMemo(() => calendarRange(view, cursor), [view, cursor])
  const startIso = toRfc3339(start)
  const endIso = toRfc3339(end)
  const { data, isLoading, isError } = useQuery({
    queryKey: ['interviews', 'range', startIso, endIso, creatorIds],
    queryFn: () => interviewApi.range(startIso, endIso, creatorIds.join(',')),
    placeholderData: keepPreviousData,
  })
  const events = listOf<CalendarItem>(data)
  const loadFailed = isError || isBrokenResponse(data, 'list')
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['interviews'] })
  // Someone who may only view gets the record (which they cannot change) instead of the quick entry.
  const pick = (e: CalendarItem) => (canEdit ? setQuick(e) : setFullId(e.candidate_id))

  return (
    <ListPageShell
      filters={
        <>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <Tooltip title={t('recruit.action.calPrev')}>
              <Button
                size="small"
                icon={<PrevIcon aria-hidden />}
                aria-label={t('recruit.action.calPrev')}
                onClick={() => setCursor((c) => shiftCursor(view, c, -1))}
              />
            </Tooltip>
            <Button size="small" onClick={() => setCursor(new Date())}>{t('recruit.action.today')}</Button>
            <Tooltip title={t('recruit.action.calNext')}>
              <Button
                size="small"
                icon={<NextIcon aria-hidden />}
                aria-label={t('recruit.action.calNext')}
                onClick={() => setCursor((c) => shiftCursor(view, c, 1))}
              />
            </Tooltip>
          </Box>
          <Text variant="subtitle1" component="h2" sx={{ fontWeight: 600 }}>{calendarTitle(t, view, cursor)}</Text>
          <CreatorFilter value={creatorIds} onChange={setCreatorIds} />
        </>
      }
      actions={
        <>
          <Box role="group" aria-label={t('recruit.label.calView')} sx={{ display: 'flex', gap: 0.5 }}>
            {VIEWS.map((v) => (
              <Button
                key={v}
                size="small"
                type={view === v ? 'primary' : 'default'}
                aria-pressed={view === v}
                style={{ paddingInline: 16 }}
                onClick={() => setView(v)}
              >
                {t(`recruit.label.${VIEW_KEYS[v]}`)}
              </Button>
            ))}
          </Box>
          <Tooltip title={t('common.action.refresh')}>
            <Button
              size="small"
              type="text"
              icon={<RefreshIcon aria-hidden />}
              aria-label={t('common.action.refresh')}
              onClick={refresh}
            />
          </Tooltip>
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && !isLoading && <LoadErrorAlert onRetry={refresh} />}
        <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto', border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
          {!loadFailed && <InterviewCalendarBody view={view} cursor={cursor} events={events} onPick={pick} />}
        </Box>
      </Box>

      {quick && (
        <QuickInterviewEditDialog
          key={quick.id}
          event={quick}
          onClose={() => setQuick(null)}
          onSaved={() => setQuick(null)}
          onOpenFullDetail={() => { setFullId(quick.candidate_id); setQuick(null) }}
        />
      )}
      <CandidateDetailDrawer candidateId={fullId} onClose={() => setFullId(null)} />
    </ListPageShell>
  )
}

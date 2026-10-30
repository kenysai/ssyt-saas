import { useMemo, useState } from 'react'
import { Alert, Box, Button, CircularProgress, IconButton, InputAdornment, MenuItem, TextField, Tooltip } from '@mui/material'
import { Refresh as RefreshIcon, Search as SearchIcon } from '@mui/icons-material'
import {
  DndContext, DragOverlay, KeyboardSensor, PointerSensor, pointerWithin, rectIntersection, useSensor, useSensors, type Announcements, type CollisionDetection, type DragEndEvent, type DragStartEvent,
} from '@dnd-kit/core'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ListPageShell, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, jobApi, teamApi, type CandidateListItem, type CandidateStatus, type Job, type ProjectTeam } from '../api'
import { CandidateDetailDrawer } from '../components/CandidateDetailDrawer'
import { CreatorFilter } from '../components/CreatorFilter'
import { KanbanCardOverlay } from '../components/KanbanCard'
import { KanbanColumn } from '../components/KanbanColumn'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { EMPTY_BOARD_FILTER, KANBAN_PAGE_SIZE, KANBAN_STATUSES, bucketByStatus, filterBoard, withStatus, type BoardFilter } from '../kanbanUtils'
import { errorMessage, isBrokenResponse, listOf, pageOf, statusLabel } from '../utils'

// The pointer decides while there is one; a keyboard drag has none, so the rectangles decide.
const detectColumn: CollisionDetection = (args) => {
  const hits = pointerWithin(args)
  return hits.length ? hits : rectIntersection(args)
}

// Moving into these stages opens the record on the interviews, where the next interview is scheduled.
const OPENS_RECORD: CandidateStatus[] = ['待约面', '面试中']

// The candidates in the pipeline from "to review" to "pending offer", one column a stage. A card dragged to another
// column moves the candidate there (shown at once, taken back if the server refuses).
export function KanbanPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))
  const [filter, setFilter] = useState<BoardFilter>(EMPTY_BOARD_FILTER)
  const [creatorIds, setCreatorIds] = useState<string[]>([])
  const [openId, setOpenId] = useState<number | null>(null)
  const [dragId, setDragId] = useState<number | null>(null)

  const boardKey = ['candidates', 'kanban', creatorIds]
  const { data, isLoading, isError } = useQuery({
    queryKey: boardKey,
    queryFn: () => candidateApi.list({ status_in: KANBAN_STATUSES.join(','), light: true, page_size: KANBAN_PAGE_SIZE, creator_ids: creatorIds.join(',') }),
    placeholderData: keepPreviousData,
  })
  const { items, total } = pageOf<CandidateListItem>(data)
  const loadFailed = isError || isBrokenResponse(data, 'page')

  const { data: teamsRes } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const teams = listOf<ProjectTeam>(teamsRes)
  // Only the vacancies still hiring, and of the team picked when there is one.
  const jobs = listOf<Job>(jobsRes).filter((j) => !filter.teamId || String(j.project_team_id) === filter.teamId)

  const buckets = useMemo(() => bucketByStatus(filterBoard(items, filter)), [items, filter])
  const dragged = dragId == null ? undefined : items.find((c) => c.id === dragId)
  const filtered = !!(filter.teamId || filter.jobId || filter.keyword)

  const move = useMutation({
    // key is the board the card was dragged on: the filter may change before the server answers, and a refusal
    // must put the card back on that board, not on the one shown by then.
    mutationFn: ({ id, status }: { id: number; status: CandidateStatus; from: CandidateStatus; key: typeof boardKey }) => candidateApi.changeStatus(id, { status }),
    // The card is in its new column at once; what was there is kept to put it back.
    onMutate: async ({ id, status, key }) => {
      await queryClient.cancelQueries({ queryKey: ['candidates', 'kanban'] })
      queryClient.setQueryData(key, (old: Parameters<typeof withStatus>[0]) => withStatus(old, id, status))
    },
    onSuccess: (_, { id, status }) => {
      // the other views of the candidates and the timeline learn of it; the board already shows it, so it is not asked again
      queryClient.invalidateQueries({ queryKey: ['candidates'], predicate: (q) => q.queryKey[1] !== 'kanban' })
      queryClient.invalidateQueries({ queryKey: ['candidate-timeline', id] })
      if (OPENS_RECORD.includes(status)) setOpenId(id)
    },
    onError: (err, { id, from, key }) => {
      queryClient.setQueryData(key, (old: Parameters<typeof withStatus>[0]) => withStatus(old, id, from))
      toast.error(`${t('recruit.toast.moveFailed')}${errorMessage(t, err, t('recruit.message.pleaseRetry'))}`)
    },
  })

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }), useSensor(KeyboardSensor))

  const onDragEnd = ({ active, over }: DragEndEvent) => {
    setDragId(null)
    if (!canEdit) return // moving a candidate is editing
    const c = items.find((x) => x.id === active.id)
    const status = over?.id as CandidateStatus | undefined
    if (!c || !status || !KANBAN_STATUSES.includes(status) || c.current_status === status) return
    move.mutate({ id: c.id, status, from: c.current_status, key: boardKey })
  }

  const nameOf = (id: unknown) => items.find((c) => c.id === id)?.name ?? ''
  const columnOf = (id: unknown) => (typeof id === 'string' ? statusLabel(t, id) : '')
  const announcements: Announcements = {
    onDragStart: ({ active }) => t('recruit.label.kanbanPickedUp', { name: nameOf(active.id) }),
    onDragOver: ({ active, over }) => (over ? t('recruit.label.kanbanOver', { name: nameOf(active.id), column: columnOf(over.id) }) : undefined),
    onDragEnd: ({ active, over }) => (over ? t('recruit.label.kanbanDropped', { name: nameOf(active.id), column: columnOf(over.id) }) : t('recruit.label.kanbanCancelled', { name: nameOf(active.id) })),
    onDragCancel: ({ active }) => t('recruit.label.kanbanCancelled', { name: nameOf(active.id) }),
  }

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['candidates'] })

  return (
    <ListPageShell
      filters={
        <>
          <TextField
            select
            size="small"
            sx={{ minWidth: 180 }}
            label={t('recruit.filter.team')}
            value={filter.teamId}
            onChange={(e) => setFilter((f) => ({ ...f, teamId: e.target.value, jobId: '' }))}
          >
            <MenuItem value="">{t('recruit.filter.allTeams')}</MenuItem>
            {teams.map((team) => <MenuItem key={team.id} value={String(team.id)}>{team.name}</MenuItem>)}
          </TextField>
          <TextField select size="small" sx={{ minWidth: 180 }} label={t('recruit.filter.job')} value={filter.jobId} onChange={(e) => setFilter((f) => ({ ...f, jobId: e.target.value }))}>
            <MenuItem value="">{t('recruit.filter.allJobs')}</MenuItem>
            {jobs.map((j) => <MenuItem key={j.id} value={String(j.id)}>{j.title}</MenuItem>)}
          </TextField>
          <TextField
            size="small"
            sx={{ minWidth: 220 }}
            placeholder={t('recruit.filter.searchKeyword')}
            value={filter.keyword}
            onChange={(e) => setFilter((f) => ({ ...f, keyword: e.target.value }))}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon fontSize="small" /></InputAdornment> }, htmlInput: { 'aria-label': t('recruit.filter.searchKeyword') } }}
          />
          <CreatorFilter value={creatorIds} onChange={setCreatorIds} />
          <Button size="small" variant="outlined" disabled={!filtered} onClick={() => setFilter(EMPTY_BOARD_FILTER)}>{t('recruit.action.clearFilter')}</Button>
        </>
      }
      actions={
        <Tooltip title={t('common.action.refresh')}>
          <IconButton size="small" onClick={refresh} aria-label={t('common.action.refresh')}>
            <RefreshIcon fontSize="small" />
          </IconButton>
        </Tooltip>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && !isLoading && <LoadErrorAlert onRetry={refresh} />}
        {!loadFailed && total > KANBAN_PAGE_SIZE && <Alert severity="info" sx={{ flexShrink: 0 }}>{t('recruit.message.kanbanTruncated', { count: KANBAN_PAGE_SIZE })}</Alert>}
        {isLoading ? (
          <Box sx={{ flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 1, color: 'text.secondary' }}>
            <CircularProgress size={20} /> {t('recruit.message.kanbanLoading')}
          </Box>
        ) : (
          !loadFailed && (
            <DndContext
              sensors={sensors}
              collisionDetection={detectColumn}
              accessibility={{ announcements, screenReaderInstructions: { draggable: t('recruit.label.kanbanDragHint') } }}
              onDragStart={({ active }: DragStartEvent) => setDragId(active.id as number)}
              onDragEnd={onDragEnd}
              onDragCancel={() => setDragId(null)}
            >
              <Box sx={{ flex: 1, minHeight: 0, display: 'flex', gap: 2, overflowX: 'auto', pb: 0.5 }}>
                {KANBAN_STATUSES.map((s) => <KanbanColumn key={s} status={s} candidates={buckets[s] ?? []} canDrag={canEdit} onOpen={setOpenId} />)}
              </Box>
              <DragOverlay>{dragged ? <KanbanCardOverlay candidate={dragged} /> : null}</DragOverlay>
            </DndContext>
          )
        )}
      </Box>
      <CandidateDetailDrawer candidateId={openId} onClose={() => setOpenId(null)} initialTab="interviews" />
    </ListPageShell>
  )
}

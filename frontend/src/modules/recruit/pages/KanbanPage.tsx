import { useMemo, useState } from 'react'
import { Alert, Button, Spin, Tooltip } from 'antd'
import { RefreshIcon } from '@/ui/icons'
import {
  DndContext, DragOverlay, KeyboardSensor, PointerSensor, pointerWithin, rectIntersection, useSensor, useSensors, type Announcements, type CollisionDetection, type DragEndEvent, type DragStartEvent,
} from '@dnd-kit/core'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ListPageShell, useToast } from '@/components'
import { RejectDialog } from '../components/RejectDialog'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box } from '@/ui'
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
  // the candidate whose card was dropped on 淘汰: the move waits for a reason
  const [rejecting, setRejecting] = useState<{ id: number; from: CandidateStatus } | null>(null)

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
    mutationFn: async ({ id, status, reason, note, alsoToPool }: { id: number; status: CandidateStatus; from: CandidateStatus; key: typeof boardKey; reason?: string; note?: string; alsoToPool?: boolean }) => {
      await candidateApi.changeStatus(id, { status, reason, note })
      // the pool is a second call, as it is in the drawer: a rejection stands even when the pool refuses
      if (alsoToPool) {
        try {
          await candidateApi.toPool(id, { reason: '暂无合适岗位', direction: '', tags: [], note: note ?? '' })
        } catch (err) {
          toast.error(`${t('recruit.toast.rejectedButPoolFailed')}${errorMessage(t, err, '')}`)
        }
      }
    },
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
    // 淘汰 asks why first: the server refuses the move without a reason, so the card stays put until one is given
    if (status === '淘汰') {
      setRejecting({ id: c.id, from: c.current_status })
      return
    }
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
          <FilterSelect style={{ width: 150 }}
            label={t('recruit.filter.team')}
            value={filter.teamId}
            onChange={(teamId: string) => setFilter((f) => ({ ...f, teamId, jobId: '' }))}
            options={[{ value: '', label: t('recruit.filter.allTeams') }, ...teams.map((team) => ({ value: String(team.id), label: team.name }))]}
          />
          <FilterSelect style={{ width: 150 }}
            label={t('recruit.filter.job')}
            value={filter.jobId}
            onChange={(jobId: string) => setFilter((f) => ({ ...f, jobId }))}
            options={[{ value: '', label: t('recruit.filter.allJobs') }, ...jobs.map((j) => ({ value: String(j.id), label: j.title }))]}
          />
          <FilterInput
            label={t('recruit.filter.searchKeyword')}
            value={filter.keyword}
            onChange={(e) => setFilter((f) => ({ ...f, keyword: e.target.value }))}
            style={{ width: 190 }}
          />
          <CreatorFilter value={creatorIds} onChange={setCreatorIds} />
          <Button size="small" disabled={!filtered} onClick={() => setFilter(EMPTY_BOARD_FILTER)}>{t('recruit.action.clearFilter')}</Button>
        </>
      }
      actions={
        <Tooltip title={t('common.action.refresh')}>
          <Button type="text" size="small" onClick={refresh} icon={<RefreshIcon aria-hidden />} aria-label={t('common.action.refresh')} />
        </Tooltip>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && !isLoading && <LoadErrorAlert onRetry={refresh} />}
        {!loadFailed && total > KANBAN_PAGE_SIZE && <Alert type="info" style={{ flexShrink: 0 }} title={t('recruit.message.kanbanTruncated', { count: KANBAN_PAGE_SIZE })} />}
        {isLoading ? (
          <Box sx={{ flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 1, color: 'text.secondary' }}>
            <Spin size="small" /> {t('recruit.message.kanbanLoading')}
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
      {rejecting && (
        <RejectDialog
          busy={move.isPending}
          onClose={() => setRejecting(null)}
          onConfirm={(reason, note, alsoToPool) => {
            const id = rejecting.id
            const from = rejecting.from
            setRejecting(null)
            move.mutate({ id, status: '淘汰', from, key: boardKey, reason, note, alsoToPool })
          }}
        />
      )}
    </ListPageShell>
  )
}

import { useMemo } from 'react'
import { Box, Card, CardContent, Typography, Chip, Avatar, Stack, Button, Alert } from '@mui/material'
import { Refresh as RefreshIcon, ViewList as ViewListIcon } from '@mui/icons-material'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import {
  DndContext,
  closestCenter,
  PointerSensor,
  useSensor,
  useSensors,
  useDroppable,
  useDraggable,
  type DragEndEvent,
} from '@dnd-kit/core'
import { candidateApi, type Candidate } from '../api'
import { useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'

// Backend clamps page_size to this; the board needs the full candidate set.
const KANBAN_PAGE_SIZE = 1000

// Kanban columns, in workflow order. Terminal states (rejected/withdrawn)
// are intentionally excluded from the board - they're not "in progress"
// stages and would otherwise accumulate indefinitely as an ever-growing column.
const KANBAN_STAGES = [
  'resume_uploaded',
  'screening',
  'hr_intview',
  'internal_intview',
  'project_intview',
  'offer',
  'onboarding_confirmed',
  'hired',
] as const

const stageColors: Record<string, 'default' | 'primary' | 'warning' | 'success'> = {
  resume_uploaded: 'default',
  screening: 'primary',
  hr_intview: 'primary',
  internal_intview: 'primary',
  project_intview: 'primary',
  offer: 'warning',
  onboarding_confirmed: 'warning',
  hired: 'success',
}

function CandidateCard({ candidate, draggable }: { candidate: Candidate; draggable: boolean }) {
  const { attributes, listeners, setNodeRef, transform, isDragging } = useDraggable({
    id: String(candidate.id),
    disabled: !draggable,
  })

  const style = {
    transform: transform ? `translate3d(${transform.x}px, ${transform.y}px, 0)` : undefined,
    // No transition while dragging so the card tracks the pointer; on release it eases back/into place.
    transition: isDragging ? 'none' : 'transform 200ms cubic-bezier(0.23, 1, 0.32, 1)',
    zIndex: isDragging ? 10 : 'auto',
  }

  return (
    <Card
      ref={setNodeRef}
      {...listeners}
      {...attributes}
      variant="outlined"
      sx={{
        mb: 1,
        cursor: draggable ? 'grab' : 'default',
        opacity: isDragging ? 0.5 : 1,
        boxShadow: isDragging ? 4 : undefined,
        transition: 'box-shadow 160ms ease, opacity 160ms ease',
        '&:hover': { boxShadow: 2 },
      }}
      style={style}
    >
      <CardContent sx={{ p: 1.5, '&:last-child': { pb: 1.5 } }}>
        <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
          <Avatar sx={{ width: 28, height: 28, fontSize: 14 }}>{candidate.name.slice(0, 1)}</Avatar>
          <Box sx={{ minWidth: 0, flex: 1 }}>
            <Typography variant="body2" noWrap sx={{ fontWeight: 600 }}>
              {candidate.name}
            </Typography>
            {candidate.current_title && (
              <Typography variant="caption" color="text.secondary" noWrap component="div">
                {candidate.current_title}
              </Typography>
            )}
          </Box>
          {candidate.ai_match_score != null && (
            <Chip size="small" label={`${candidate.ai_match_score}`} color={candidate.ai_match_score >= 70 ? 'success' : 'default'} />
          )}
        </Stack>
      </CardContent>
    </Card>
  )
}

function KanbanColumn({ stage, label, candidates, draggable }: { stage: string; label: string; candidates: Candidate[]; draggable: boolean }) {
  const { setNodeRef, isOver } = useDroppable({ id: stage })

  return (
    <Box
      ref={setNodeRef}
      sx={{
        width: 260,
        flexShrink: 0,
        display: 'flex',
        flexDirection: 'column',
        height: '100%',
        bgcolor: isOver ? 'action.hover' : 'background.default',
        borderRadius: 1,
        border: 1,
        borderColor: 'divider',
      }}
    >
      <Box sx={{ p: 1.5, borderBottom: 1, borderColor: 'divider', flexShrink: 0 }}>
        <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
          <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>
            {label}
          </Typography>
          <Chip size="small" label={candidates.length} color={stageColors[stage] || 'default'} />
        </Stack>
      </Box>
      <Box sx={{ flex: 1, overflowY: 'auto', p: 1, minHeight: 0 }}>
        {candidates.map((c) => (
          <CandidateCard key={c.id} candidate={c} draggable={draggable} />
        ))}
      </Box>
    </Box>
  )
}

export function CandidateKanbanPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  // Dragging a card changes the candidate's stage, so it needs hr:edit.
  const canEditHr = useAuthStore(s => s.hasPermission)('hr:edit')

  const stageLabels: Record<string, string> = {
    resume_uploaded: t('hr.candidate.status.resume_uploaded'),
    screening: t('hr.candidate.status.screening'),
    hr_intview: t('hr.candidate.status.hr_intview'),
    internal_intview: t('hr.candidate.status.internal_intview'),
    project_intview: t('hr.candidate.status.project_intview'),
    offer: t('hr.candidate.status.offer'),
    onboarding_confirmed: t('hr.candidate.status.onboarding_confirmed'),
    hired: t('hr.candidate.status.hired'),
  }

  const { data, isLoading } = useQuery({
    queryKey: ['candidates', 'kanban'],
    queryFn: () => candidateApi.list({ page_size: KANBAN_PAGE_SIZE }),
  })
  const loadedCount = data?.data?.items.length ?? 0
  const totalCount = data?.data?.total ?? 0

  const candidatesByStage = useMemo(() => {
    const grouped: Record<string, Candidate[]> = {}
    for (const stage of KANBAN_STAGES) grouped[stage] = []
    for (const c of data?.data?.items || []) {
      if (grouped[c.status]) grouped[c.status].push(c)
    }
    return grouped
  }, [data])

  const changeStageMutation = useMutation({
    mutationFn: ({ id, toStage }: { id: number; toStage: string }) =>
      candidateApi.changeStage(id, { to_stage: toStage }),
    onSuccess: (res) => {
      if (res.success) {
        queryClient.invalidateQueries({ queryKey: ['candidates'] })
      } else {
        toast.error(res.error?.message || t('hr.candidate.toast.stageFailed'))
      }
    },
    onError: () => {
      toast.error(t('hr.candidate.toast.stageFailed'))
    },
  })

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 8 } }))

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event
    if (!over) return

    const candidateId = Number(active.id)
    const toStage = String(over.id)
    const candidate = data?.data?.items.find((c) => c.id === candidateId)
    if (!candidate || candidate.status === toStage) return

    changeStageMutation.mutate({ id: candidateId, toStage })
  }

  if (isLoading) {
    return null
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1, p: 2, pb: 1, flexShrink: 0 }}>
        <Button startIcon={<ViewListIcon />} onClick={() => navigate('/hr/candidates')}>
          {t('common.action.listView')}
        </Button>
        <Button startIcon={<RefreshIcon />} onClick={() => queryClient.invalidateQueries({ queryKey: ['candidates'] })}>
          {t('common.action.refresh')}
        </Button>
      </Box>
      {totalCount > loadedCount && (
        <Alert severity="warning" sx={{ mx: 2, mb: 1, flexShrink: 0 }}>
          {t('common.message.dataTruncated', { shown: loadedCount, total: totalCount })}
        </Alert>
      )}
      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
        <Box sx={{ display: 'flex', gap: 2, flex: 1, minHeight: 0, overflowX: 'auto', px: 2, pb: 2 }}>
          {KANBAN_STAGES.map((stage) => (
            <KanbanColumn key={stage} stage={stage} label={stageLabels[stage]} candidates={candidatesByStage[stage]} draggable={canEditHr} />
          ))}
        </Box>
      </DndContext>
    </Box>
  )
}

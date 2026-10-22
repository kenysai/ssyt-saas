import { Box, Paper, Typography } from '@mui/material'
import { useDroppable } from '@dnd-kit/core'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem, CandidateStatus } from '../api'
import { statusLabel } from '../utils'
import { KanbanCard } from './KanbanCard'

const HEADER_COLORS: Record<string, string> = { 待审: 'grey.600', 待约面: 'secondary.main', 面试中: 'info.main', 待录用: 'success.main' }

interface KanbanColumnProps {
  status: CandidateStatus
  candidates: CandidateListItem[]
  canDrag: boolean
  onOpen: (id: number) => void
}

// One stage of the board: the cards in it, scrolling on their own under a header that stays, and the place to drop
// a card to move the candidate here.
export function KanbanColumn({ status, candidates, canDrag, onOpen }: KanbanColumnProps) {
  const { t } = useTranslation()
  const { setNodeRef, isOver } = useDroppable({ id: status })
  return (
    <Paper
      variant="outlined"
      role="region"
      aria-label={statusLabel(t, status)}
      data-testid={`kanban-column-${status}`}
      sx={{ flex: '1 1 0', minWidth: 260, display: 'flex', flexDirection: 'column', minHeight: 0, overflow: 'hidden', borderColor: isOver ? 'primary.main' : 'divider', bgcolor: isOver ? 'action.hover' : 'background.paper' }}
    >
      <Box sx={{ flexShrink: 0, px: 1.5, py: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between', color: '#fff', bgcolor: HEADER_COLORS[status] ?? 'grey.600' }}>
        <Typography variant="subtitle2">{statusLabel(t, status)}</Typography>
        <Box component="span" sx={{ bgcolor: 'rgba(255,255,255,0.25)', px: 1, borderRadius: 4, typography: 'caption' }}>{candidates.length}</Box>
      </Box>
      <Box ref={setNodeRef} sx={{ flex: 1, minHeight: 0, overflowY: 'auto', p: 1, display: 'flex', flexDirection: 'column', gap: 1 }}>
        {candidates.length === 0 && (
          <Typography variant="caption" color="text.secondary" align="center" sx={{ py: 3 }}>{t('recruit.message.kanbanDropHere')}</Typography>
        )}
        {candidates.map((c) => <KanbanCard key={c.id} candidate={c} canDrag={canDrag} onOpen={() => onOpen(c.id)} />)}
      </Box>
    </Paper>
  )
}

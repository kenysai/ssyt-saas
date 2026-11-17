import { useDroppable } from '@dnd-kit/core'
import { Tag } from 'antd'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem, CandidateStatus } from '../api'
import { statusLabel } from '../utils'
import { candidateStatusColor } from '../stageColors'
import { KanbanCard } from './KanbanCard'
import { Box, Text } from '@/ui'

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
    <Box
      role="region"
      aria-label={statusLabel(t, status)}
      data-testid={`kanban-column-${status}`}
      sx={{ flex: '1 1 260px', minWidth: 260, maxWidth: 320, display: 'flex', flexDirection: 'column', minHeight: 0,
        // 16px is the panel radius the rest of the app uses; the sx scale (1 = 6px) predates the restyle.
        overflow: 'hidden', border: '1px solid', borderColor: isOver ? 'primary.main' : 'divider', borderRadius: '16px',
        bgcolor: isOver ? 'action.hover' : 'background.paper' }}
    >
      {/* The stage reads the same way it does on the list: a light chip. A band of solid colour over every column
          pulled the eye off the cards, and it painted the same stage a different colour from the chip. */}
      <Box sx={{ flexShrink: 0, px: 1.5, py: 0.75, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, borderBottom: '1px solid', borderColor: 'divider', bgcolor: 'action.hover' }}>
        <Tag color={candidateStatusColor(status)} style={{ marginInlineEnd: 0 }}>{statusLabel(t, status)}</Tag>
        <Text variant="caption" color="text.secondary">{candidates.length}</Text>
      </Box>
      <Box ref={setNodeRef} sx={{ flex: 1, minHeight: 0, overflowY: 'auto', p: 1, display: 'flex', flexDirection: 'column', gap: 1 }}>
        {candidates.length === 0 && (
          <Text variant="caption" color="text.secondary" align="center" sx={{ py: 3 }}>{t('recruit.message.kanbanDropHere')}</Text>
        )}
        {candidates.map((c) => <KanbanCard key={c.id} candidate={c} canDrag={canDrag} onOpen={() => onOpen(c.id)} />)}
      </Box>
    </Box>
  )
}

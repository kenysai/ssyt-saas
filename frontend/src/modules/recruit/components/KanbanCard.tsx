import { forwardRef, type HTMLAttributes } from 'react'
import { Box, Chip, Paper, Typography } from '@mui/material'
import { AutoAwesome as SparkleIcon, BusinessCenter as JobIcon, Paid as SalaryIcon, Phone as PhoneIcon, Place as PlaceIcon } from '@mui/icons-material'
import { useDraggable } from '@dnd-kit/core'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem } from '../api'
import { scoreTone } from '../utils'

interface CardBodyProps extends HTMLAttributes<HTMLDivElement> {
  candidate: CandidateListItem
  dragging?: boolean
  overlay?: boolean
  draggable?: boolean // false for someone who may only view: the card opens the record and cannot be moved
}

// What a card shows of a candidate: the name and the AI score, the vacancy, base and team, the phone, the expected
// salary and how many interview rounds are recorded.
const CardBody = forwardRef<HTMLDivElement, CardBodyProps>(function CardBody({ candidate: c, dragging, overlay, draggable = true, ...rest }, ref) {
  const { t } = useTranslation()
  return (
    <Paper
      ref={ref}
      variant="outlined"
      data-testid="kanban-card"
      {...rest}
      sx={{ p: 1.5, cursor: overlay ? 'grabbing' : draggable ? 'grab' : 'pointer', opacity: dragging ? 0.35 : 1, boxShadow: overlay ? 6 : 0, touchAction: 'none', '&:hover': { borderColor: 'primary.main' } }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, mb: 1 }}>
        <Typography variant="body2" sx={{ fontWeight: 600 }} noWrap>{c.name}</Typography>
        <Chip size="small" variant="outlined" color={scoreTone(c.ai_match_score)} icon={<SparkleIcon />} label={c.ai_match_score} />
      </Box>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, color: 'text.secondary', typography: 'caption' }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, minWidth: 0 }}>
          <JobIcon sx={{ fontSize: 14 }} /> <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{c.job_title || t('recruit.label.noJob')}</span>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, minWidth: 0 }}>
          <PlaceIcon sx={{ fontSize: 14 }} /> <span>{c.base_city}</span> <span>·</span> <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{c.project_team_name || '-'}</span>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
          <PhoneIcon sx={{ fontSize: 14 }} /> <span>{c.phone}</span>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
          <SalaryIcon sx={{ fontSize: 14 }} />
          <Box component="span" sx={c.expected_salary ? { color: 'warning.dark', fontWeight: 600 } : { color: 'text.disabled' }}>{c.expected_salary || t('recruit.label.salaryUnset')}</Box>
        </Box>
      </Box>
      {c.interview_count > 0 && (
        <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 1, pt: 1, borderTop: 1, borderColor: 'divider' }}>
          {t('recruit.label.interviewRecorded', { count: c.interview_count })}
        </Typography>
      )}
    </Paper>
  )
})

interface KanbanCardProps {
  candidate: CandidateListItem
  canDrag: boolean
  onOpen: () => void
}

// A candidate's card on the board: draggable to another stage, a click opens the record.
export function KanbanCard({ candidate, canDrag, onOpen }: KanbanCardProps) {
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({ id: candidate.id, disabled: !canDrag })
  return <CardBody ref={setNodeRef} candidate={candidate} dragging={isDragging} draggable={canDrag} onClick={onOpen} {...attributes} {...listeners} />
}

// The copy of a card that follows the pointer while it is dragged.
export function KanbanCardOverlay({ candidate }: { candidate: CandidateListItem }) {
  return <CardBody candidate={candidate} overlay />
}

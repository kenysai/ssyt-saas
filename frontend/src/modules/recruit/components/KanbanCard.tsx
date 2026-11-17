import { forwardRef, type HTMLAttributes } from 'react'
import { Tag } from 'antd'
import { ICON_SIZE, JobIcon, PhoneIcon, PlaceIcon, SalaryIcon, SparkleIcon } from '@/ui/icons'
import { useDraggable } from '@dnd-kit/core'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem } from '../api'
import { scoreTone } from '../utils'
import { Box, Text } from '@/ui'
import { CityName } from '@/components'

interface CardBodyProps extends HTMLAttributes<HTMLDivElement> {
  candidate: CandidateListItem
  dragging?: boolean
  overlay?: boolean
  draggable?: boolean // false for someone who may only view: the card opens the record and cannot be moved
}

// The tone of the score as a tag colour: antd has no `info`, only `processing`.
const SCORE_TAG_COLORS: Record<string, string> = { success: 'success', info: 'processing', warning: 'warning', error: 'error', default: 'default' }

// The shadow the card that follows the pointer carries while it is dragged.
const OVERLAY_SHADOW = '0 3px 5px -1px rgba(0,0,0,0.2), 0 6px 10px 0 rgba(0,0,0,0.14), 0 1px 18px 0 rgba(0,0,0,0.12)'

// What a card shows of a candidate: the name and the AI score, the vacancy, base and team, the phone, the expected
// salary and how many interview rounds are recorded.
const CardBody = forwardRef<HTMLElement, CardBodyProps>(function CardBody({ candidate: c, dragging, overlay, draggable = true, ...rest }, ref) {
  const { t } = useTranslation()
  return (
    <Box
      ref={ref}
      data-testid="kanban-card"
      {...rest}
      sx={{ p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: '10px', bgcolor: 'background.paper', cursor: overlay ? 'grabbing' : draggable ? 'grab' : 'pointer', opacity: dragging ? 0.35 : 1, boxShadow: overlay ? OVERLAY_SHADOW : 'none', touchAction: 'none', '&:hover': { borderColor: 'primary.main' } }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, mb: 1 }}>
        <Text variant="body2" sx={{ fontWeight: 600 }} noWrap>{c.name}</Text>
        <Tag color={SCORE_TAG_COLORS[scoreTone(c.ai_match_score)]} icon={<SparkleIcon aria-hidden />}>{c.ai_match_score}</Tag>
      </Box>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, color: 'text.secondary', fontSize: 12, lineHeight: 1.4 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, minWidth: 0 }}>
          <JobIcon style={{ fontSize: ICON_SIZE.md }} aria-hidden /> <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{c.job_title || t('recruit.label.noJob')}</span>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, minWidth: 0 }}>
          <PlaceIcon style={{ fontSize: ICON_SIZE.md }} aria-hidden /> <CityName name={c.district_name} nameEn={c.district_name_en} text={c.base_city} /> <span>·</span> <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{c.project_team_name || '-'}</span>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
          <PhoneIcon style={{ fontSize: ICON_SIZE.md }} aria-hidden /> <span>{c.phone}</span>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
          <SalaryIcon style={{ fontSize: ICON_SIZE.md }} aria-hidden />
          <Box component="span" sx={c.expected_salary ? { color: 'warning.dark', fontWeight: 600 } : { color: 'text.disabled' }}>{c.expected_salary || t('recruit.label.salaryUnset')}</Box>
        </Box>
      </Box>
      {c.interview_count > 0 && (
        <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 1, pt: 1, borderTop: 1, borderColor: 'divider' }}>
          {t('recruit.label.interviewRecorded', { count: c.interview_count })}
        </Text>
      )}
    </Box>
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

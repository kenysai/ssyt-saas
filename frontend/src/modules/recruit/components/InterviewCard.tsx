import { Box, Button, Chip, IconButton, Link, Paper, Tooltip, Typography, type ChipProps } from '@mui/material'
import {
  WarningAmber as NoShowIcon, CalendarMonth as CalendarIcon, CheckCircleOutlined as PassIcon, AssignmentTurnedIn as RecordIcon, Delete as DeleteIcon,
  Help as HoldIcon, HighlightOff as FailIcon, Link as LinkIcon, OpenInNew as OpenIcon, Person as PersonIcon, Schedule as PendingIcon,
} from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import type { Interview } from '../api'
import { isHttpUrl, resultLabel, resultTone } from '../interviewUtils'
import { formatDateTime } from '../utils'
import { FeedbackLinkSection } from './FeedbackLinkSection'

const RESULT_ICONS = { 待面试: PendingIcon, 通过: PassIcon, 未通过: FailIcon, 爽约: NoShowIcon, 待定: HoldIcon } as const

interface InterviewCardProps {
  interview: Interview
  candidate: { id: number; name: string; job_title: string | null }
  canEdit: boolean
  onEdit: () => void
  onRecord: () => void
  onDelete: () => void
}

// One interview: round, result, time, interviewer, meeting, the comment and the feedback link. A waiting interview has
// a dashed border, one on hold an orange one.
export function InterviewCard({ interview: i, candidate, canEdit, onEdit, onRecord, onDelete }: InterviewCardProps) {
  const { t } = useTranslation()
  const tone = resultTone(i.result)
  const Icon = RESULT_ICONS[i.result as keyof typeof RESULT_ICONS]
  const waiting = i.result === '待面试'
  const hold = i.result === '待定'
  // Only an interview with no passed / failed result can be deleted.
  const deletable = waiting || i.result === '爽约' || hold
  const chipColor: ChipProps['color'] = tone === 'orange' ? 'default' : tone
  const recorder = i.recorded_by_name || `#${i.recorded_by_user_id}`

  return (
    <Paper
      variant="outlined"
      data-testid="interview-card"
      sx={{ p: 2, ...(waiting ? { borderStyle: 'dashed' } : {}), ...(hold ? { borderColor: '#fb923c', bgcolor: 'rgba(251,146,60,0.06)' } : {}) }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, mb: 1, flexWrap: 'wrap' }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
          <Chip size="small" variant="outlined" label={t('recruit.label.roundN', { n: i.round_number })} />
          <Chip
            size="small"
            color={chipColor}
            variant={tone === 'default' ? 'outlined' : 'filled'}
            icon={Icon ? <Icon /> : undefined}
            label={resultLabel(t, i.result)}
            sx={tone === 'orange' ? { bgcolor: '#fb923c', color: '#fff', '& .MuiChip-icon': { color: '#fff' } } : undefined}
          />
          <Typography variant="caption" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <CalendarIcon sx={{ fontSize: 14 }} /> {formatDateTime(i.appointment_time)}
          </Typography>
          <Typography variant="caption" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <PersonIcon sx={{ fontSize: 14 }} /> {i.interviewer_name}
          </Typography>
          {i.meeting_platform && <Chip size="small" color="info" variant="outlined" label={i.meeting_platform} />}
        </Box>
        {canEdit && (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, flexShrink: 0 }}>
            {(waiting || hold) && (
              <Button size="small" variant="contained" startIcon={<RecordIcon />} onClick={onRecord}>
                {t(hold ? 'recruit.action.decideResult' : 'recruit.action.recordResult')}
              </Button>
            )}
            <Button size="small" onClick={onEdit}>{t('common.action.edit')}</Button>
            {deletable && (
              <Tooltip title={t(waiting ? 'recruit.action.cancelInterview' : 'recruit.action.deleteRecord')}>
                <IconButton size="small" color="error" aria-label={t(waiting ? 'recruit.action.cancelInterview' : 'recruit.action.deleteRecord')} onClick={onDelete}>
                  <DeleteIcon fontSize="small" />
                </IconButton>
              </Tooltip>
            )}
          </Box>
        )}
      </Box>

      {i.meeting_link && (
        <Typography variant="caption" sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mb: 1, minWidth: 0 }}>
          <LinkIcon sx={{ fontSize: 14 }} />
          {isHttpUrl(i.meeting_link) ? (
            <Link href={i.meeting_link} target="_blank" rel="noopener noreferrer" noWrap title={i.meeting_link} sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.5, minWidth: 0 }}>
              <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{i.meeting_link}</span> <OpenIcon sx={{ fontSize: 12, flexShrink: 0 }} />
            </Link>
          ) : (
            <span>{i.meeting_link}</span>
          )}
        </Typography>
      )}

      {i.technical_feedback && (
        <Box sx={{ mt: 1 }}>
          <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600 }}>{t('recruit.label.technicalFeedback')}</Typography>
          <Typography variant="body2" sx={{ mt: 0.5, whiteSpace: 'pre-wrap', wordBreak: 'break-word', bgcolor: 'action.hover', borderRadius: 1, p: 1.5 }}>
            {i.technical_feedback}
          </Typography>
        </Box>
      )}

      <FeedbackLinkSection candidateId={candidate.id} candidateName={candidate.name} jobTitle={i.job_title || candidate.job_title} interview={i} canEdit={canEdit} />

      <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 1 }}>
        {t(waiting ? 'recruit.label.scheduledBy' : 'recruit.label.recordedBy', { name: recorder })}
      </Typography>
    </Paper>
  )
}

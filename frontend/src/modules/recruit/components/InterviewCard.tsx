import { Button, Tag, Tooltip, Typography } from 'antd'
import {
  ClockCircleOutlined as PendingIcon,
  CheckCircleOutlined as PassIcon,
  CloseCircleOutlined as FailIcon,
  ExclamationCircleOutlined as NoShowIcon,
  QuestionCircleOutlined as HoldIcon,
  CalendarOutlined as CalendarIcon,
  CheckSquareOutlined as RecordIcon,
  DeleteOutlined as DeleteIcon,
  LinkOutlined as LinkIcon,
  ExportOutlined as OpenIcon,
  UserOutlined as PersonIcon,
} from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import type { Interview } from '../api'
import { isHttpUrl, resultChipColor, resultLabel, resultTone } from '../interviewUtils'
import { formatDateTime } from '../utils'
import { FeedbackLinkSection } from './FeedbackLinkSection'
import { Box, Text } from '@/ui'

const RESULT_ICONS = { 待面试: PendingIcon, 通过: PassIcon, 未通过: FailIcon, 爽约: NoShowIcon, 待定: HoldIcon } as const

interface InterviewCardProps {
  interview: Interview
  candidate: { id: number; name: string; job_title: string | null }
  canEdit: boolean
  onEdit: () => void
  onRecord: () => void
  onDelete: () => void
}

// `待定` has no antd colour of its own, so its tag takes the orange the card is drawn in.
const RESULT_TAG_COLORS: Record<string, string> = { default: 'default', success: 'success', error: 'error', warning: 'warning' }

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
  const recorder = i.recorded_by_name || `#${i.recorded_by_user_id}`

  return (
    <Box
      data-testid="interview-card"
      sx={{
        p: 2,
        border: '1px solid',
        borderColor: hold ? '#fb923c' : 'divider',
        borderRadius: 1,
        bgcolor: hold ? 'rgba(251,146,60,0.06)' : 'background.paper',
        ...(waiting ? { borderStyle: 'dashed' } : {}),
      }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, mb: 1, flexWrap: 'wrap' }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
          <Tag>{t('recruit.label.roundN', { n: i.round_number })}</Tag>
          <Tag
            color={tone === 'orange' ? 'orange' : RESULT_TAG_COLORS[resultChipColor(i.result)]}
            icon={Icon ? <Icon /> : undefined}
          >
            {resultLabel(t, i.result)}
          </Tag>
          <Text variant="caption" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <CalendarIcon style={{ fontSize: 14 }} aria-hidden /> {formatDateTime(i.appointment_time)}
          </Text>
          <Text variant="caption" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <PersonIcon style={{ fontSize: 14 }} aria-hidden /> {i.interviewer_name}
          </Text>
          {i.meeting_platform && <Tag color="processing">{i.meeting_platform}</Tag>}
        </Box>
        {canEdit && (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, flexShrink: 0 }}>
            {(waiting || hold) && (
              <Button size="small" type="primary" icon={<RecordIcon aria-hidden />} onClick={onRecord}>
                {t(hold ? 'recruit.action.decideResult' : 'recruit.action.recordResult')}
              </Button>
            )}
            <Button size="small" onClick={onEdit}>{t('common.action.edit')}</Button>
            {deletable && (
              <Tooltip title={t(waiting ? 'recruit.action.cancelInterview' : 'recruit.action.deleteRecord')}>
                <Button
                  type="text"
                  size="small"
                  danger
                  aria-label={t(waiting ? 'recruit.action.cancelInterview' : 'recruit.action.deleteRecord')}
                  icon={<DeleteIcon aria-hidden />}
                  onClick={onDelete}
                />
              </Tooltip>
            )}
          </Box>
        )}
      </Box>

      {i.meeting_link && (
        <Text variant="caption" sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mb: 1, minWidth: 0 }}>
          <LinkIcon style={{ fontSize: 14 }} aria-hidden />
          {isHttpUrl(i.meeting_link) ? (
            <Typography.Link
              href={i.meeting_link}
              target="_blank"
              rel="noopener noreferrer"
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: 4,
                minWidth: 0,
                overflow: 'hidden',
                whiteSpace: 'nowrap',
              }}
              title={i.meeting_link}
            >
              <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{i.meeting_link}</span>{' '}
              <OpenIcon style={{ fontSize: 12, flexShrink: 0 }} aria-hidden />
            </Typography.Link>
          ) : (
            <span>{i.meeting_link}</span>
          )}
        </Text>
      )}

      {i.technical_feedback && (
        <Box sx={{ mt: 1 }}>
          <Text variant="caption" color="text.secondary" sx={{ fontWeight: 600 }}>{t('recruit.label.technicalFeedback')}</Text>
          <Text variant="body2" sx={{ mt: 0.5, whiteSpace: 'pre-wrap', wordBreak: 'break-word', bgcolor: 'grey.100', borderRadius: 1, p: 1.5 }}>
            {i.technical_feedback}
          </Text>
        </Box>
      )}

      <FeedbackLinkSection candidateId={candidate.id} candidateName={candidate.name} jobTitle={i.job_title || candidate.job_title} interview={i} canEdit={canEdit} />

      <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 1 }}>
        {t(waiting ? 'recruit.label.scheduledBy' : 'recruit.label.recordedBy', { name: recorder })}
      </Text>
    </Box>
  )
}

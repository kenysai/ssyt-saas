import { useState, type ElementType } from 'react'
import { Button, Input, Tag, Tooltip } from 'antd'
import {
  ArrowRightOutlined as ArrowForwardIcon,
  AuditOutlined as ExamGradedIcon,
  CalendarOutlined as EventIcon,
  CheckSquareOutlined as ExamSubmittedIcon,
  CommentOutlined as FeedbackIcon,
  DeleteOutlined as DeleteIcon,
  DeleteOutlined as TrashIcon,
  EditOutlined as EditIcon,
  FileTextOutlined as ExamSentIcon,
  IdcardOutlined as BadgeIcon,
  MessageOutlined as NoteIcon,
  ProjectOutlined as WorkIcon,
  ReloadOutlined as RefreshIcon,
  SafetyOutlined as ShieldIcon,
  SendOutlined as SendIcon,
  StarOutlined as StarIcon,
  SyncOutlined as RecycleIcon,
  UndoOutlined as RestoreIcon,
  UserAddOutlined as PersonAddIcon,
} from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, useToast } from '@/components'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { useAuthStore } from '@/store/authStore'
import { NOTE_EVENT, STATUS_EVENT, candidateApi, type EventType, type TimelineItem } from '../api'
import { errorMessage, formatDateTime, listOf, relativeTime, statusLabel } from '../utils'

type Tone = 'success' | 'info' | 'secondary' | 'warning' | 'error' | 'default'

// antd's Tag knows the statuses by name; the two the app adds are drawn by the presets around them.
const TAG_COLORS: Record<Tone, string | undefined> = {
  success: 'success', info: 'blue', secondary: 'purple', warning: 'warning', error: 'error', default: undefined,
}

// How each kind of event looks. Event types the table does not know (added by a later milestone) fall back to the note.
const EVENT_META: Partial<Record<EventType, { key: string; Icon: ElementType; tone: Tone }>> = {
  候选人入库: { key: 'created', Icon: PersonAddIcon, tone: 'success' },
  沟通备注: { key: 'note', Icon: NoteIcon, tone: 'info' },
  状态变更: { key: 'statusChange', Icon: ArrowForwardIcon, tone: 'secondary' },
  基础信息修改: { key: 'infoUpdated', Icon: EditIcon, tone: 'default' },
  稳定性评估更新: { key: 'stabilityUpdate', Icon: ShieldIcon, tone: 'error' },
  目标职位变更: { key: 'jobChanged', Icon: WorkIcon, tone: 'warning' },
  移入回收站: { key: 'softDeleted', Icon: TrashIcon, tone: 'error' },
  从回收站还原: { key: 'restored', Icon: RestoreIcon, tone: 'success' },
  加入储备人才库: { key: 'pooled', Icon: StarIcon, tone: 'warning' },
  从储备库激活到岗位: { key: 'poolActivated', Icon: StarIcon, tone: 'warning' },
  重新推荐到其他岗位: { key: 'recommended', Icon: RecycleIcon, tone: 'warning' },
  面试已安排: { key: 'interviewScheduled', Icon: EventIcon, tone: 'default' },
  面试结果录入: { key: 'interviewResult', Icon: EventIcon, tone: 'warning' },
  面试官反馈已提交: { key: 'interviewerFeedback', Icon: FeedbackIcon, tone: 'success' },
  笔试链接已发送: { key: 'examSent', Icon: ExamSentIcon, tone: 'info' },
  笔试已交卷: { key: 'examSubmitted', Icon: ExamSubmittedIcon, tone: 'warning' },
  笔试已判卷: { key: 'examGraded', Icon: ExamGradedIcon, tone: 'success' },
  员工档案变更: { key: 'employeeLinked', Icon: BadgeIcon, tone: 'success' },
}

interface CandidateTimelineProps {
  candidateId: number
  canEdit: boolean
}

// The follow-up history of one candidate: the system's events and the HR notes, newest first. A note can be
// added by whoever may edit, and deleted by its author (or an administrator).
export function CandidateTimeline({ candidateId, canEdit }: CandidateTimelineProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const me = useAuthStore((s) => s.user)
  const isAdmin = !!me?.roles?.includes('admin')
  const [note, setNote] = useState('')
  const [deleting, setDeleting] = useState<TimelineItem | null>(null)

  const { data, isFetching } = useQuery({
    queryKey: ['candidate-timeline', candidateId],
    queryFn: () => candidateApi.timeline(candidateId),
  })
  const events = listOf<TimelineItem>(data)
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['candidate-timeline', candidateId] })

  const addNote = useMutation({
    mutationFn: () => candidateApi.addNote(candidateId, note.trim()),
    onSuccess: () => {
      setNote('')
      refresh()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.noteFailed'))),
  })
  const removeNote = useMutation({
    mutationFn: (eventId: number) => candidateApi.removeNote(candidateId, eventId),
    onSuccess: () => {
      setDeleting(null)
      refresh()
    },
    onError: (err) => {
      setDeleting(null)
      toast.error(errorMessage(t, err, t('recruit.toast.noteDeleteFailed')))
    },
  })

  const submit = () => {
    if (note.trim() && !addNote.isPending) addNote.mutate()
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
      <Box sx={{ px: 2, py: 1.5, display: 'flex', alignItems: 'center', borderBottom: '1px solid', borderColor: 'divider' }}>
        <Text variant="subtitle2" sx={{ flex: 1 }}>{t('recruit.drawer.timeline')}</Text>
        <Tooltip title={t('common.action.refresh')}>
          <span>
            <Button
              size="small"
              type="text"
              onClick={refresh}
              disabled={isFetching}
              aria-label={t('common.action.refresh')}
              icon={<RefreshIcon aria-hidden />}
            />
          </span>
        </Tooltip>
      </Box>

      {canEdit && (
        <Box sx={{ p: 2, borderBottom: '1px solid', borderColor: 'divider' }}>
          <Input.TextArea
            autoSize={{ minRows: 3 }}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder={t('recruit.placeholder.note')}
            aria-label={t('recruit.field.note')}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
                e.preventDefault()
                submit()
              }
            }}
          />
          <Box sx={{ mt: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <Text variant="caption" color="text.secondary">
              {note.trim() ? t('recruit.label.noteChars', { count: note.trim().length }) : t('recruit.label.noteTip')}
            </Text>
            <Button size="small" type="primary" icon={<SendIcon aria-hidden />} disabled={!note.trim() || addNote.isPending} onClick={submit}>
              {t('recruit.action.saveNote')}
            </Button>
          </Box>
        </Box>
      )}

      <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto', p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
        {events.length === 0 && (
          <Text variant="body2" color="text.secondary" align="center" sx={{ py: 4 }}>{t('recruit.message.noTimeline')}</Text>
        )}
        {events.map((e) => {
          const known = EVENT_META[e.event_type]
          const meta = known ?? EVENT_META[NOTE_EVENT]!
          const canDelete = canEdit && e.event_type === NOTE_EVENT && (isAdmin || (!!me && e.operator_user_id === me.user_id))
          const rel = relativeTime(t, e.created_at)
          return (
            <Box key={e.id} data-testid="timeline-event" sx={{ display: 'flex', gap: 1.5 }}>
              <Tag
                color={TAG_COLORS[meta.tone]}
                style={{ width: 28, height: 28, display: 'inline-flex', alignItems: 'center', justifyContent: 'center', padding: 0, marginInlineEnd: 0 }}
              >
                <meta.Icon aria-hidden style={{ fontSize: 16 }} />
              </Tag>
              <Box sx={{ flex: 1, minWidth: 0, border: '1px solid', borderColor: 'divider', borderRadius: 1, px: 1.5, py: 1 }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                  <Text variant="body2" sx={{ flex: 1, fontWeight: 600 }}>
                    {known ? t(`recruit.audit.${meta.key}`) : e.event_type}
                  </Text>
                  <Tooltip title={formatDateTime(e.created_at)}>
                    <Text variant="caption" color="text.secondary">{rel || formatDateTime(e.created_at)}</Text>
                  </Tooltip>
                  {canDelete && (
                    <Button
                      size="small"
                      type="text"
                      danger
                      aria-label={t('common.action.delete')}
                      onClick={() => setDeleting(e)}
                      icon={<DeleteIcon aria-hidden style={{ fontSize: 14 }} />}
                    />
                  )}
                </Box>
                {e.event_type === STATUS_EVENT && (
                  <Box sx={{ mt: 0.5, display: 'flex', alignItems: 'center', gap: 0.5 }}>
                    <Tag>{e.from_value ? statusLabel(t, e.from_value) : '?'}</Tag>
                    <ArrowForwardIcon aria-hidden style={{ fontSize: 14, color: palette.text.disabled }} />
                    <Tag color="processing">{e.to_value ? statusLabel(t, e.to_value) : '?'}</Tag>
                  </Box>
                )}
                {e.content && (
                  <Text variant="body2" sx={{ mt: 0.5, whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>{e.content}</Text>
                )}
                <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>
                  {formatDateTime(e.created_at)} · {e.operator_name || t('recruit.label.system')}
                </Text>
              </Box>
            </Box>
          )
        })}
      </Box>

      <ConfirmDialog
        open={!!deleting}
        title={t('recruit.dialog.deleteNote')}
        message={t('recruit.dialog.deleteNoteConfirm')}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={removeNote.isPending}
        onConfirm={() => deleting && removeNote.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
      />
    </Box>
  )
}
